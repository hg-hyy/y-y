// Retry model: a single HTTP-level fallback. When config.json sets
// retry_model and a main-model request fails transiently (a transport error,
// a 5xx answer, or a rate-limit 429), the transport waits and resends that
// one request with the retry model. Quota or billing 429s and other 4xx
// answers (400, 401, 403, ...) are not retried: another model cannot fix
// them. Every other request and the next turns keep the main model, so the
// model is pinned except for the retry.
package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yy/internal/applog"
)

// retryModelTransport wraps a RoundTripper and switches the request's model
// to retryModel for one retry after a transient failure of the main model,
// only for requests whose body names mainModel. Other models (the
// summarizer, the approval classifier) pass through untouched.
type retryModelTransport struct {
	base       http.RoundTripper
	mainModel  string
	retryModel string
	// sleep waits before the retry; nil uses retryModelSleep.
	sleep func(context.Context, time.Duration) error
	// rand picks the jitter of a wait that has no Retry-After; nil means
	// rand.Float64.
	rand func() float64
}

// RoundTrip sends the request through the wrapped transport and retries once
// with the retry model when the main model fails transiently.
func (t *retryModelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	body, err := readRequestBody(req)
	if err != nil {
		return base.RoundTrip(req)
	}
	if modelInBody(body) != t.mainModel {
		return base.RoundTrip(restoreBody(req, body))
	}
	resp, rerr := base.RoundTrip(restoreBody(req, body))
	if !retryableModelFailure(resp, rerr) {
		return resp, rerr
	}
	swapped, ok := replaceModelInBody(body, t.retryModel)
	if !ok {
		return resp, rerr
	}
	delay := retryWait(resp, t.randFloat())
	reason := retryFailure(rerr, resp)
	if resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	applog.Printf("model request failed (%s); retrying once with retry_model %s in %s", reason, t.retryModel, delay)
	noteRetry(req.Context(), RetryNotice{Attempt: 1, Attempts: 1, Wait: delay, Reason: reason})
	if serr := t.wait(req.Context(), delay); serr != nil {
		applog.Printf("retry_model %s retry cancelled while waiting: %v", t.retryModel, serr)
		return nil, serr
	}
	retryReq := req.Clone(req.Context())
	retryReq.Body = io.NopCloser(bytes.NewReader(swapped))
	retryReq.ContentLength = int64(len(swapped))
	retryReq.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(swapped)), nil
	}
	retryResp, retryErr := base.RoundTrip(retryReq)
	if retryErr != nil {
		applog.Printf("retry_model %s failed too: %v", t.retryModel, retryErr)
	}
	if !retryableModelFailure(retryResp, retryErr) {
		noteRetry(req.Context(), RetryNotice{})
	}
	return retryResp, retryErr
}

// retryableModelFailure reports whether a failed main-model attempt is
// transient and worth one retry on the fallback model: a transport error, a
// 5xx answer, a rate-limit 429, or an answer whose body is not the API's
// error object (a gateway or proxy answered instead, which is no real
// refusal). A 429 that names a quota or billing problem is not transient,
// and neither are 401/403 or other well-formed 4xx answers: another model
// cannot fix them.
func retryableModelFailure(resp *http.Response, rerr error) bool {
	if rerr != nil {
		return true
	}
	if resp == nil {
		return false
	}
	if resp.StatusCode >= 500 {
		return true
	}
	if resp.StatusCode < 400 {
		return false
	}
	body := peekErrorBody(resp)
	if resp.StatusCode == http.StatusTooManyRequests {
		return !isQuotaError(body)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return false
	}
	return !hasErrorObject(body)
}

// maxErrorBody caps how much of a failed answer is read to classify it.
const maxErrorBody = 16 << 10

// peekErrorBody reads up to maxErrorBody of the response body and puts it
// back, so the caller still sees the whole body when the answer is returned.
func peekErrorBody(resp *http.Response) []byte {
	if resp == nil || resp.Body == nil {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	resp.Body = &rejoinedBody{Reader: io.MultiReader(bytes.NewReader(data), resp.Body), Closer: resp.Body}
	return data
}

// rejoinedBody is a peeked body put back together for the caller to read.
type rejoinedBody struct {
	io.Reader
	io.Closer
}

// quotaNeedles name quota or billing errors: another model cannot fix an
// empty balance, so a 429 carrying one of these is not retried.
var quotaNeedles = []string{
	"insufficient_quota", "insufficient quota", "quota_exceeded",
	"exceeded your current quota", "insufficient_balance", "insufficient balance",
	"insufficient account balance", "billing", "credit balance", "out of credits",
	"payment required", "account balance",
}

// isQuotaError reports whether a 429 body describes a quota or billing
// problem rather than a rate limit.
func isQuotaError(body []byte) bool {
	t := strings.ToLower(string(body))
	for _, n := range quotaNeedles {
		if strings.Contains(t, n) {
			return true
		}
	}
	return false
}

// maxRetryAfter caps how long one retry waits: a longer server hint would
// stall the turn, so the wait stops at the cap.
const maxRetryAfter = 30 * time.Second

// Wait bounds when a failed answer carries no usable Retry-After: the first
// retry waits 800ms–2s and each later one doubles, up to retryBackoffCap.
const (
	retryBackoffMin = 800 * time.Millisecond
	retryBackoffMax = 2 * time.Second
	retryBackoffCap = 20 * time.Second
)

// retryAfterDelay reads a Retry-After header in seconds, clamped to
// [0, maxRetryAfter]. ok is false when the header is missing or not a
// non-negative integer.
func retryAfterDelay(h http.Header) (time.Duration, bool) {
	if h == nil {
		return 0, false
	}
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0, false
	}
	secs, err := strconv.Atoi(v)
	if err != nil || secs < 0 {
		return 0, false
	}
	d := time.Duration(secs) * time.Second
	if d > maxRetryAfter {
		d = maxRetryAfter
	}
	return d, true
}

// retryBackoffFor is the wait range before retry attempt n (1-based): the
// short backoff doubled for each earlier retry, capped at retryBackoffCap.
func retryBackoffFor(attempt int) (lo, hi time.Duration) {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 5 {
		attempt = 5
	}
	shift := time.Duration(1) << (attempt - 1)
	lo, hi = retryBackoffMin*shift, retryBackoffMax*shift
	if hi > retryBackoffCap {
		hi = retryBackoffCap
	}
	if lo > hi {
		lo = hi
	}
	return lo, hi
}

// retryWaitFor is the wait before retry attempt n (1-based): the answer's
// Retry-After when it has one, otherwise the attempt's jittered backoff
// scaled by r in [0, 1).
func retryWaitFor(resp *http.Response, attempt int, r float64) time.Duration {
	if resp != nil {
		if d, ok := retryAfterDelay(resp.Header); ok {
			return d
		}
	}
	if r < 0 {
		r = 0
	}
	if r > 1 {
		r = 1
	}
	lo, hi := retryBackoffFor(attempt)
	return lo + time.Duration(r*float64(hi-lo))
}

// retryWait is the wait before the first retry.
func retryWait(resp *http.Response, r float64) time.Duration {
	return retryWaitFor(resp, 1, r)
}

// randFloat returns a value in [0, 1) for the jitter of a wait.
func (t *retryModelTransport) randFloat() float64 {
	if t.rand != nil {
		return t.rand()
	}
	return rand.Float64()
}

// retryModelSleep waits before the fallback retry; tests replace it so no
// test waits for real.
var retryModelSleep = sleepRetryCtx

// sleepRetryCtx waits d, returning early when ctx ends.
func sleepRetryCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// wait pauses before the fallback retry, honouring the request context.
func (t *retryModelTransport) wait(ctx context.Context, d time.Duration) error {
	if t.sleep != nil {
		return t.sleep(ctx, d)
	}
	return retryModelSleep(ctx, d)
}

// retryFailure names why the first attempt is being retried, for the log.
func retryFailure(err error, resp *http.Response) string {
	if err != nil {
		return err.Error()
	}
	if resp != nil {
		return fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return "no response"
}

// readRequestBody reads a request body without consuming it: the request is
// left with a fresh body for the wrapped transport.
func readRequestBody(req *http.Request) ([]byte, error) {
	if req == nil || req.Body == nil {
		return nil, fmt.Errorf("request has no body")
	}
	if req.GetBody != nil {
		rc, err := req.GetBody()
		if err == nil {
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	data, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	restoreBody(req, data)
	return data, nil
}

// restoreBody puts body back on the request so it can be sent.
func restoreBody(req *http.Request, body []byte) *http.Request {
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = int64(len(body))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	return req
}

// modelInBody reads the model name of a JSON request body, or "" when the
// body is not JSON or names no model.
func modelInBody(body []byte) string {
	var v struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	return v.Model
}

// replaceModelInBody rewrites the model field of a JSON request body. It
// reports false when the body is not a JSON object with a model field.
func replaceModelInBody(body []byte, model string) ([]byte, bool) {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, false
	}
	if _, ok := v["model"]; !ok {
		return nil, false
	}
	v["model"] = model
	out, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	return out, true
}
