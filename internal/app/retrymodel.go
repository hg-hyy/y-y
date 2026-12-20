// Retry model: a single HTTP-level fallback. When config.json sets
// retry_model and a main-model request fails in transport or answers 5xx, the
// transport resends that one request with the retry model. Every other request
// and the next turns keep the main model, so the model is pinned except for
// the retry.
package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"yy/internal/applog"
)

// retryModelTransport wraps a RoundTripper and switches the request's model
// to retryModel for one retry after a transport error or a 5xx answer, only
// for requests whose body names mainModel. Other models (the summarizer, the
// approval classifier) pass through untouched.
type retryModelTransport struct {
	base       http.RoundTripper
	mainModel  string
	retryModel string
}

// RoundTrip sends the request through the wrapped transport and retries once
// with the retry model when the main model fails in transport or answers 5xx.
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
	if rerr == nil && (resp == nil || resp.StatusCode < 500) {
		return resp, rerr
	}
	swapped, ok := replaceModelInBody(body, t.retryModel)
	if !ok {
		return resp, rerr
	}
	if resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	applog.Printf("model request failed (%s); retrying once with retry_model %s", retryFailure(rerr, resp), t.retryModel)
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
	return retryResp, retryErr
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
