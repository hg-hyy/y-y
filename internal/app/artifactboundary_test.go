package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// checkArtifactOutsideLink is shared with the artifact-untrusted-preview
// commitment so a junction or symlink cannot expose files outside the
// previewed page's folder.
func checkArtifactOutsideLink(t *testing.T) {
	t.Helper()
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
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("OUTSIDE_LINK_SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(web, "ok.txt"), []byte("BESIDE_OK"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(web, "linked")
	if err := os.Symlink(outside, link); err != nil {
		if out, jerr := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); jerr != nil {
			t.Skipf("directory symlink and junction unavailable: %v / %v (%s)", err, jerr, string(out))
		}
		t.Cleanup(func() { _ = os.Remove(link) })
	} else {
		t.Cleanup(func() { _ = os.Remove(link) })
	}
	id := artifactID(page)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/a/" + id + "/linked/secret.txt", http.StatusNotFound},
		{"/a/" + id + "/ok.txt", http.StatusOK},
	} {
		w := httptest.NewRecorder()
		serveArtifact(w, httptest.NewRequest(http.MethodGet, "http://yyart"+tc.path, nil))
		if w.Code != tc.want {
			t.Fatalf("GET %s = %d (body %q), want %d", tc.path, w.Code, w.Body.String(), tc.want)
		}
		if strings.Contains(w.Body.String(), "OUTSIDE_LINK_SECRET") {
			t.Fatalf("GET %s leaked the outside file content", tc.path)
		}
	}
}

func TestArtifactPreviewRejectsLinkedDirectories(t *testing.T) {
	registerArtifactScheme()
	checkArtifactOutsideLink(t)
}
