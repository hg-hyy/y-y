package app

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// artifactTestPage registers a page file and claims it for chat convID of a,
// with pg as the preview page that may send to it. It returns the id.
func artifactTestPage(t *testing.T, dir, name string, a *app, convID int, pg *mygo.Page) string {
	t.Helper()
	page := filepath.Join(dir, name)
	writeTestFile(t, page, "<button onclick=\"yy.send('hi')\">Go</button>")
	id := artifactID(page)
	artifactClaim(id, a, convID)
	a.previewMu.Lock()
	a.previewID = id
	a.previewPg = pg
	a.previewMu.Unlock()
	return id
}

// TestArtifactActionOnlyFromPreviewPage checks who may post to /a/<id>/act:
// only the preview page showing the artifact, only for a known artifact, and
// only once per gap, so another page or a tight loop cannot reach the chat.
func TestArtifactActionOnlyFromPreviewPage(t *testing.T) {
	dir := t.TempDir()
	a := &app{}
	pg := new(mygo.Page)
	id := artifactTestPage(t, dir, "a.html", a, 1, pg)
	now := time.Now()

	if got := artifactAction("missing", pg, []byte(`{"text":"hi"}`), now); got != http.StatusNotFound {
		t.Fatalf("unknown artifact = %d, want 404", got)
	}
	if got := artifactAction(id, nil, []byte(`{"text":"hi"}`), now); got != http.StatusForbidden {
		t.Fatalf("no caller page = %d, want 403", got)
	}
	if got := artifactAction(id, new(mygo.Page), []byte(`{"text":"hi"}`), now); got != http.StatusForbidden {
		t.Fatalf("another page = %d, want 403", got)
	}
	if got := artifactAction(id, pg, []byte(`{"text":"hi"}`), now); got != http.StatusNoContent {
		t.Fatalf("the preview page = %d, want 204", got)
	}
	if got := artifactAction(id, pg, []byte(`{"text":"again"}`), now.Add(artifactActionGap/2)); got != http.StatusTooManyRequests {
		t.Fatalf("a second message within the gap = %d, want 429", got)
	}
	if got := artifactAction(id, pg, []byte(`{"text":"again"}`), now.Add(artifactActionGap)); got != http.StatusNoContent {
		t.Fatalf("a message after the gap = %d, want 204", got)
	}
	a.previewMu.Lock()
	a.previewID = "other"
	a.previewMu.Unlock()
	if got := artifactAction(id, pg, []byte(`{"text":"hi"}`), now.Add(2*artifactActionGap)); got != http.StatusForbidden {
		t.Fatalf("an artifact the preview is not showing = %d, want 403", got)
	}
}

// TestArtifactActionBodyLimits checks the body a page may send: one JSON
// object with a text and nothing else, within size and length limits.
func TestArtifactActionBodyLimits(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		body string
		want int
	}{
		{"not json", "not json", http.StatusBadRequest},
		{"array", `[]`, http.StatusBadRequest},
		{"empty text", `{"text":""}`, http.StatusBadRequest},
		{"blank text", `{"text":"   "}`, http.StatusBadRequest},
		{"unknown field", `{"text":"hi","tool":"bash"}`, http.StatusBadRequest},
		{"trailing body", `{"text":"hi"}{"text":"x"}`, http.StatusBadRequest},
		{"too long", `{"text":"` + strings.Repeat("a", maxArtifactActionText+1) + `"}`, http.StatusBadRequest},
		{"oversized", `{"text":"` + strings.Repeat("a", maxArtifactActionBytes) + `"}`, http.StatusRequestEntityTooLarge},
		{"ok", `{"text":"hello"}`, http.StatusNoContent},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &app{}
			pg := new(mygo.Page)
			id := artifactTestPage(t, dir, fmt.Sprintf("p%d.html", i), a, 1, pg)
			if got := artifactAction(id, pg, []byte(tc.body), time.Now()); got != tc.want {
				t.Fatalf("artifactAction = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestArtifactActionDeliversToItsChat sends messages from a preview page to
// the chat that opened it: they show as the user's messages and reach the
// model, and a line starting with "/" is text, not a command for yy.
func TestArtifactActionDeliversToItsChat(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "sorted by price"},
		modelTurn{text: "still here"},
	)
	a, tt := projectApp(t, dir, baseURL)
	a.previewPage(filepath.Join(dir, "chart.html"))
	pg := new(mygo.Page)
	a.previewMu.Lock()
	a.previewPg = pg
	a.previewMu.Unlock()
	id := artifactID(filepath.Join(dir, "chart.html"))
	now := time.Now()

	if got := artifactAction(id, pg, []byte(`{"text":"sort by price"}`), now); got != http.StatusNoContent {
		t.Fatalf("artifactAction = %d, want 204", got)
	}
	waitTurnDone(t, tt, a, 2)
	if users := userTextsOf(fm.bodyAt(0)); len(users) == 0 || !strings.HasSuffix(strings.TrimSpace(users[len(users)-1]), "sort by price") {
		t.Fatalf("model user texts = %v, want the page's message", users)
	}
	if got := lastReplyText(a); !strings.Contains(got, "sorted by price") {
		t.Fatalf("reply = %q, want the answer to the page's message", got)
	}

	deadline := time.Now().Add(5 * time.Second)
	for a.busy.Peek() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if got := artifactAction(id, pg, []byte(`{"text":"/new"}`), now.Add(2*artifactActionGap)); got != http.StatusNoContent {
		t.Fatalf("second artifactAction = %d, want 204", got)
	}
	waitTurnDone(t, tt, a, 4)
	if users := userTextsOf(fm.bodyAt(1)); len(users) == 0 || users[len(users)-1] != "/new" {
		t.Fatalf("model user texts = %v, want /new sent as text", users)
	}
	if n := len(a.turns.Peek()); n != 4 {
		t.Fatalf("turns = %d, want /new to stay in this chat", n)
	}
}

// TestArtifactActionQueuesWhileRunIsGoing sends from a preview page while a
// run is in flight: the message waits in the queue card and becomes the
// next turn once the run ends, like one typed into the composer.
func TestArtifactActionQueuesWhileRunIsGoing(t *testing.T) {
	isolateHome(t)
	gate := make(chan struct{})
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", gate: gate},
		modelTurn{text: "second answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	if !a.busy.Peek() {
		t.Fatal("the run finished before the page sent")
	}
	pg := new(mygo.Page)
	id := artifactTestPage(t, t.TempDir(), "p.html", a, a.cur.id, pg)
	if got := artifactAction(id, pg, []byte(`{"text":"steer from page"}`), time.Now()); got != http.StatusNoContent {
		t.Fatalf("artifactAction = %d, want 204", got)
	}
	for i := 0; i < 5; i++ {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got := queuedTexts(a); len(got) != 1 || got[0] != "steer from page" {
		t.Fatalf("queued = %v, want the page's message waiting", got)
	}
	close(gate)
	waitRequests(t, tt, fm, 2)
	if users := userTextsOf(fm.bodyAt(1)); len(users) == 0 || users[len(users)-1] != "steer from page" {
		t.Fatalf("second request user texts = %v, want the page's message last", users)
	}
}

// TestArtifactActionDroppedAfterChatSwitch checks a preview page cannot put
// words in a chat that did not open it: switching chats clears the claim, and
// a message already queued for the chat left behind is dropped.
func TestArtifactActionDroppedAfterChatSwitch(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	first := a.cur.id
	pg := new(mygo.Page)
	id := artifactTestPage(t, dir, "p.html", a, first, pg)

	other := a.newConversation()
	a.openConversationNow(other)
	if a.previewShowing(id) {
		t.Fatal("switching chats kept the old preview claim")
	}
	if got := artifactAction(id, pg, []byte(`{"text":"hi"}`), time.Now()); got != http.StatusForbidden {
		t.Fatalf("action after switching chats = %d, want 403", got)
	}
	a.artifactSend(first, "hello")
	tt.Frame()
	if n := fm.requests(); n != 0 {
		t.Fatalf("the model was called %d times, want the old chat's message dropped", n)
	}
}
