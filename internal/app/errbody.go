// Error bodies: some gateways answer a failed request with {"error":"text"}
// or plain text instead of the OpenAI error object. The SDK cannot decode
// that (it fails with "json: cannot unmarshal string into Go value of type
// apierror.Error"), so a transport rewrites such a body into the error
// object before the SDK reads it, and the chat shows the upstream message.
package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/openai/openai-go/v3"
)

// errorBodyTransport wraps a RoundTripper and rewrites the body of a failed
// answer that is not the API's error object, so the SDK decodes it as an API
// error instead of failing on the JSON shape.
type errorBodyTransport struct {
	base http.RoundTripper
}

// RoundTrip sends the request through the wrapped transport and normalizes
// a failed answer's body when it needs it.
func (t *errorBodyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(req)
	if err != nil || resp == nil || resp.StatusCode < 400 || resp.Body == nil {
		return resp, err
	}
	data, rerr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	_ = resp.Body.Close()
	if rerr != nil {
		return nil, rerr
	}
	norm := normalizeErrorBody(data)
	resp.Body = io.NopCloser(bytes.NewReader(norm))
	resp.ContentLength = int64(len(norm))
	return resp, nil
}

// normalizeErrorBody turns a failed answer's body into the API's error object
// shape {"error":{"message":...}} when it is not one already; a body that
// carries an error object is returned unchanged.
func normalizeErrorBody(body []byte) []byte {
	if hasErrorObject(body) {
		return body
	}
	msg := errorBodyMessage(body)
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	if msg == "" {
		msg = "the model service returned an empty error"
	}
	out, err := json.Marshal(map[string]any{
		"error": map[string]string{"message": msg, "type": "upstream_error", "code": "upstream_error"},
	})
	if err != nil {
		return body
	}
	return out
}

// hasErrorObject reports whether body is JSON whose "error" field is an
// object, the shape the SDK decodes into an API error.
func hasErrorObject(body []byte) bool {
	var v map[string]json.RawMessage
	if json.Unmarshal(body, &v) != nil {
		return false
	}
	raw, ok := v["error"]
	if !ok {
		return false
	}
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '{'
}

// errorBodyMessage reads the message out of an error body: the "error" field
// when it is a string, otherwise a top-level "message" string, or "" when
// the body names neither.
func errorBodyMessage(body []byte) string {
	var v map[string]json.RawMessage
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	for _, key := range []string{"error", "message"} {
		raw, ok := v[key]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// turnErrorText is the line a failed turn shows: an API error adds the
// service's own message when it sent one, so the user sees why it refused
// instead of only the status line.
func turnErrorText(err error) string {
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		if msg := errorBodyMessage([]byte(apiErr.RawJSON())); msg != "" {
			return apiErr.Error() + ": " + msg
		}
	}
	return err.Error()
}
