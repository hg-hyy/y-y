package relayproto

import (
	"errors"
	"net/url"
	"strings"
)

// ErrBadURL is returned for a relay address that is not host[:port] with an
// http(s) or ws(s) scheme.
var ErrBadURL = errors.New("the relay address must be host:port or http(s)://host[:port] (ws(s) is accepted too)")

// NormalizeURL turns what a person typed into the relay's base URL: https
// is assumed when no scheme is given, ws and wss are mapped to http and
// https, and any path or trailing slash is dropped.
func NormalizeURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrBadURL
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", ErrBadURL
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "ws":
		scheme = "http"
	case "wss":
		scheme = "https"
	case "http", "https":
	default:
		return "", ErrBadURL
	}
	return scheme + "://" + u.Host, nil
}

// WSURL builds the WebSocket URL for a relay endpoint path (such as
// "/v1/dial") and its query from the relay base URL.
func WSURL(base, path string, query url.Values) (string, error) {
	norm, err := NormalizeURL(base)
	if err != nil {
		return "", err
	}
	ws := "ws" + strings.TrimPrefix(norm, "http")
	out := ws + path
	if len(query) > 0 {
		out += "?" + query.Encode()
	}
	return out, nil
}
