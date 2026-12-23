package webclient

import (
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeTransport struct {
	err   error
	resp  *http.Response
	calls int
}

func (f *fakeTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.resp, nil
}

func okResponse() *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}}
}

// TestFallbackRetriesOnceOnTLSHandshakeTimeout pins the retry: a primary
// handshake timeout is tried again on the classical-curve transport, and a
// response from it is returned.
func TestFallbackRetriesOnceOnTLSHandshakeTimeout(t *testing.T) {
	primary := &fakeTransport{err: errors.New(`Get "https://host/a": net/http: TLS handshake timeout`)}
	second := &fakeTransport{resp: okResponse()}
	c := newClient(primary, second)
	resp, err := c.Do(newGet(t))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp.Body.Close()
	if primary.calls != 1 || second.calls != 1 {
		t.Errorf("primary calls = %d, fallback calls = %d; want 1 and 1", primary.calls, second.calls)
	}
}

// TestNoFallbackOnOtherErrors keeps every other failure as is: no second
// request, the error is returned unchanged.
func TestNoFallbackOnOtherErrors(t *testing.T) {
	primary := &fakeTransport{err: errors.New(`Get "https://host/a": dial tcp: connection refused`)}
	second := &fakeTransport{resp: okResponse()}
	c := newClient(primary, second)
	if _, err := c.Do(newGet(t)); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("err = %v, want the connection refused error", err)
	}
	if second.calls != 0 {
		t.Errorf("fallback called %d times after a non-handshake error", second.calls)
	}
}

// TestClassicalTransportOffersNoMLKEM checks the fallback transport keeps
// classic curves and leaves the post-quantum hybrid key share out.
func TestClassicalTransportOffersNoMLKEM(t *testing.T) {
	tr := classicalTransport()
	if tr.TLSClientConfig == nil || len(tr.TLSClientConfig.CurvePreferences) == 0 {
		t.Fatal("classical transport has no curve preferences")
	}
	got := tr.TLSClientConfig.CurvePreferences
	want := []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384}
	if len(got) != len(want) {
		t.Fatalf("curves = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("curve %d = %v, want %v", i, got[i], want[i])
		}
		if got[i] == tls.X25519MLKEM768 {
			t.Errorf("classical transport still offers ML-KEM: %v", got)
		}
	}
}

func newGet(t *testing.T) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "https://host/a", nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// TestFallbackRemembersHost checks the per-host memory: once a host timed out
// it goes straight to the classical transport on later requests, from this
// client or another one sharing the process's host set, while other hosts
// still try the primary first.
func TestFallbackRemembersHost(t *testing.T) {
	hosts := newHostSet()
	timeoutErr := errors.New(`Get "https://remember.example/a": net/http: TLS handshake timeout`)
	primary, second := &fakeTransport{err: timeoutErr}, &fakeTransport{resp: okResponse()}
	c := newClientWithHosts(primary, second, hosts)
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodGet, "https://remember.example/a", nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
		resp.Body.Close()
	}
	if primary.calls != 1 || second.calls != 2 {
		t.Errorf("same client: primary=%d fallback=%d, want 1 and 2", primary.calls, second.calls)
	}

	p2, s2 := &fakeTransport{err: timeoutErr}, &fakeTransport{resp: okResponse()}
	c2 := newClientWithHosts(p2, s2, hosts)
	req, _ := http.NewRequest(http.MethodGet, "https://remember.example/b", nil)
	resp, err := c2.Do(req)
	if err != nil {
		t.Fatalf("second client: %v", err)
	}
	resp.Body.Close()
	if p2.calls != 0 || s2.calls != 1 {
		t.Errorf("remembered host: primary=%d fallback=%d, want 0 and 1", p2.calls, s2.calls)
	}

	p3, s3 := &fakeTransport{err: timeoutErr}, &fakeTransport{resp: okResponse()}
	c3 := newClientWithHosts(p3, s3, hosts)
	req, _ = http.NewRequest(http.MethodGet, "https://other.example/a", nil)
	resp, err = c3.Do(req)
	if err != nil {
		t.Fatalf("other host: %v", err)
	}
	resp.Body.Close()
	if p3.calls != 1 || s3.calls != 1 {
		t.Errorf("other host: primary=%d fallback=%d, want 1 and 1", p3.calls, s3.calls)
	}
}
