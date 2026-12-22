package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenArtifactShowsPageInPreview checks the model's open_artifact shows a
// workspace HTML page in the untrusted preview tab and refuses a file outside
// the workspace.
func TestOpenArtifactShowsPageInPreview(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	page := filepath.Join(dir, "snowy.html")
	if err := os.WriteFile(page, []byte("<h1>snow</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	outside := filepath.Join(other, "outside.html")
	if err := os.WriteFile(outside, []byte("<h1>outside</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	argsOut, err := json.Marshal(map[string]string{"path": outside})
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "open_artifact", args: `{"path":"snowy.html"}`}},
		modelTurn{call: &modelCall{id: "c2", name: "open_artifact", args: string(argsOut)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "open it")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	if !a.panel.Get() || a.panelTab.Peek() != tabPreview || a.previewAddr.Peek() != page {
		t.Fatalf("panel=%v tab=%v preview=%q, want the page in the untrusted preview",
			a.panel.Get(), a.panelTab.Peek(), a.previewAddr.Peek())
	}
	if a.panelTab.Peek() == tabWeb {
		t.Fatal("open_artifact put the page in the trusted browser tab")
	}
	id := artifactID(page)
	artifactReg.Lock()
	target := artifactReg.targets[id]
	artifactReg.Unlock()
	if target.app != a || target.convID != a.cur.id {
		t.Fatalf("preview claimed for conv %d of app %p, want the chat on show %d", target.convID, target.app, a.cur.id)
	}
	results := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(results, "outside the workspace") {
		t.Fatalf("a file outside the workspace was not refused: %q", results)
	}
}
