// Same-model retry: when no retry_model is configured, a model request that
// fails transiently (a transport error, a 5xx answer, a rate-limit 429 or a
// gateway answer that is not the API's error object) is sent again on the
// same model, up to modelRetryAttempts retries, with the same bounded wait
// the retry model uses (Retry-After capped at 30s, or a jittered backoff
// that doubles per attempt from 800ms–2s up to 20s). Quota or billing 429s,
// 401/403 and other well-formed 4xx answers are never retried, and a
// request without a model field passes through.
package app

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"yy/internal/applog"
)

// modelRetryAttempts is how many times a transient failure is retried on the
// same model after the first attempt: five requests in all.
const modelRetryAttempts = 4

// sameModelRetryTransport wraps a RoundTripper and resends a failed model
// request on the same model while the failure stays transient.
type sameModelRetryTransport struct {
	base http.RoundTripper
	// attempts overrides modelRetryAttempts when positive (tests).
	attempts int
	// sleep waits before a retry; nil uses retryModelSleep.
	sleep func(context.Context, time.Duration) error
	// rand picks the jitter of a wait with no Retry-After; nil means
	// rand.Float64.
	rand func() float64
}

// RoundTrip sends the request through the wrapped transport and retries it
// on the same model after each transient failure.
func (t *sameModelRetryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	body, err := readRequestBody(req)
	if err != nil {
		return base.RoundTrip(req)
	}
	if modelInBody(body) == "" {
		return base.RoundTrip(restoreBody(req, body))
	}
	attempts := t.attempts
	if attempts <= 0 {
		attempts = modelRetryAttempts
	}
	resp, rerr := base.RoundTrip(restoreBody(req, body))
	failed := retryableModelFailure(resp, rerr)
	retried := false
	for i := 1; i <= attempts && failed; i++ {
		if req.Context().Err() != nil {
			break
		}
		delay := retryWaitFor(resp, i, t.randFloat())
		reason := retryFailure(rerr, resp)
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		retried = true
		applog.Printf("model request failed (%s); retrying on the same model in %s (attempt %d/%d)",
			reason, delay, i, attempts)
		noteRetry(req.Context(), RetryNotice{Attempt: i, Attempts: attempts, Wait: delay, Reason: reason})
		if serr := t.wait(req.Context(), delay); serr != nil {
			applog.Printf("model retry cancelled while waiting: %v", serr)
			return nil, serr
		}
		next := req.Clone(req.Context())
		next.Body = io.NopCloser(bytes.NewReader(body))
		next.ContentLength = int64(len(body))
		next.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
		resp, rerr = base.RoundTrip(next)
		failed = retryableModelFailure(resp, rerr)
	}
	if retried && !failed {
		noteRetry(req.Context(), RetryNotice{})
	}
	return resp, rerr
}

// randFloat returns a value in [0, 1) for the jitter of a wait.
func (t *sameModelRetryTransport) randFloat() float64 {
	if t.rand != nil {
		return t.rand()
	}
	return rand.Float64()
}

// wait pauses before a retry, honouring the request context.
func (t *sameModelRetryTransport) wait(ctx context.Context, d time.Duration) error {
	if t.sleep != nil {
		return t.sleep(ctx, d)
	}
	return retryModelSleep(ctx, d)
}

// modelHTTPClient is the HTTP client every model request goes through: a
// transient failure is retried (on retry_model when configured, otherwise on
// the same model), and a failed answer that is not the API's error object is
// rewritten so the SDK can decode it.
func modelHTTPClient(cfg config) *http.Client {
	// The trace transport is a pass-through unless the request context
	// names a chat folder (opt-in recording, modeltrace.go), so with the
	// setting off requests and responses are exactly as before.
	trace := &modelTraceTransport{base: http.DefaultTransport}
	var transport http.RoundTripper = &sameModelRetryTransport{base: trace}
	if rm := strings.TrimSpace(cfg.RetryModel); rm != "" && rm != cfg.Model {
		transport = &retryModelTransport{base: trace, mainModel: cfg.Model, retryModel: rm}
	}
	return &http.Client{Transport: &errorBodyTransport{base: transport}}
}
