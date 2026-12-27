package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestArtifactPreviewPathBypassCorpus covers the untrusted preview boundary:
// traversal and encoded spellings, backslashes, NUL bytes, absolute paths and
// action-endpoint methods must never serve a file outside the artifact's
// folder, and every served file carries the preview policy headers.
func TestArtifactPreviewPathBypassCorpus(t *testing.T) {
	registerArtifactScheme()
	base := t.TempDir()
	web := filepath.Join(base, "web")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(web, 0o700); err != nil || os.MkdirAll(outside, 0o700) != nil {
		t.Fatal("mkdir failed")
	}
	page := filepath.Join(web, "index.html")
	if err := os.WriteFile(page, []byte("<html>ok</html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("OUTSIDE_CORPUS_SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(web, "ok.txt"), []byte("BESIDE_OK"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := artifactID(page)
	absOutside := filepath.ToSlash(filepath.Join(outside, "secret.txt"))
	paths := []string{
		"/a/" + id + "/../outside/secret.txt",
		"/a/" + id + "/%2e%2e/outside/secret.txt",
		"/a/" + id + "/%2e%2e%2foutside%2fsecret.txt",
		"/a/" + id + "/..%2foutside%2fsecret.txt",
		"/a/" + id + "/%2e%2e%5coutside%5csecret.txt",
		"/a/" + id + "/..%5coutside%5csecret.txt",
		"/a/" + id + "/%00",
		"/a/" + id + "/%252e%252e%252foutside%252fsecret.txt",
		"/a/" + id + "//../outside/secret.txt",
		"/a/" + id + "/" + absOutside,
		"/a/" + id + "/.. ",
		"/a/" + id + "/....//outside/secret.txt",
		"/a/../" + id,
		"/a/" + id + "/act/../ok.txt",
		"/a/" + id + "/sub/",
	}
	for _, p := range paths {
		u, err := url.Parse("http://yyart" + p)
		if err != nil {
			t.Logf("skip unparsable URL %q: %v", p, err)
			continue
		}
		w := httptest.NewRecorder()
		serveArtifact(w, &http.Request{Method: http.MethodGet, URL: u, Host: "yyart"})
		body := w.Body.String()
		if strings.Contains(body, "OUTSIDE_CORPUS_SECRET") {
			t.Errorf("GET %s leaked the outside file", p)
		}
		if w.Code == http.StatusOK && strings.Contains(p, "secret") {
			t.Errorf("GET %s = 200, want not found", p)
		}
	}

	// A sibling in the artifact folder still works, with the preview policy.
	w := httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest(http.MethodGet, "http://yyart/a/"+id+"/ok.txt", nil))
	if w.Code != http.StatusOK || w.Body.String() != "BESIDE_OK" {
		t.Fatalf("GET sibling = %d %q, want 200 BESIDE_OK", w.Code, w.Body.String())
	}
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/a/" + id + "/", "<html>ok</html>"},
		{"/a/" + id, "<html>ok</html>"},
	} {
		w = httptest.NewRecorder()
		serveArtifact(w, httptest.NewRequest(http.MethodGet, "http://yyart"+tc.path, nil))
		if w.Code != http.StatusOK || w.Body.String() != tc.want {
			t.Fatalf("GET %s = %d %q, want 200", tc.path, w.Code, w.Body.String())
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("GET %s lacks nosniff", tc.path)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s lacks no-store", tc.path)
		}
		csp := w.Header().Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'none'", "base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'", "connect-src 'self'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("GET %s CSP %q lacks %q", tc.path, csp, want)
			}
		}
	}
	// A POST to a sibling file is refused; only /act takes POST.
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest(http.MethodPost, "http://yyart/a/"+id+"/ok.txt", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("POST sibling = %d, want 404", w.Code)
	}
}
