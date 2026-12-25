// Same-model retry: when no retry_model is configured, a model request that
// fails transiently (a transport error, a 5xx answer or a rate-limit 429) is
// sent again on the same model, up to modelRetryAttempts retries, with the
// same bounded wait the retry model uses (Retry-After capped at 10s, or a
// jittered 800ms–2s backoff). Quota or billing 429s and other 4xx answers
// are never retried, and a request without a model field passes through.
package app

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"net/http"
	"time"

	"yy/internal/applog"
)

// modelRetryAttempts is how many times a transient failure is retried on the
// same model after the first attempt: three requests in all.
const modelRetryAttempts = 2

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
	for i := 1; i <= attempts && retryableModelFailure(resp, rerr); i++ {
		if req.Context().Err() != nil {
			break
		}
		delay := retryWait(resp, t.randFloat())
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		applog.Printf("model request failed (%s); retrying on the same model in %s (attempt %d/%d)",
			retryFailure(rerr, resp), delay, i, attempts)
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
