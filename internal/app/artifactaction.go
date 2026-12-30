// Artifact actions: the one thing a page in the untrusted preview may do
// besides draw. window.yy.send(text) posts {text} to /a/<id>/act on the
// page's own origin; the handler takes it only from the preview page that
// is showing this artifact and only for the chat that opened it, and hands
// the text to that chat as a message from the user. The page cannot name a
// tool, call a Go method, or read any answer: the reply has no body.
package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

const (
	// artifactActionSegment is the URL segment a page posts to: /a/<id>/act.
	artifactActionSegment = "act"
	// maxArtifactActionBytes bounds the body of one message a page sends.
	maxArtifactActionBytes = 4 << 10
	// maxArtifactActionText bounds the message itself, in characters.
	maxArtifactActionText = 2000
	// artifactActionGap is the least time between two messages from one
	// artifact, so a loop in a page cannot flood the chat.
	artifactActionGap = time.Second
)

// artifactPreloadScript defines window.yy.send(text), the only way a page
// in the preview reaches out. It posts {text} to the page's own origin
// (/a/<id>/act) and resolves once the chat has taken the message; it never
// returns anything the page renders, and it is not a tool call.
const artifactPreloadScript = `(function () {
  if (window.yy && typeof window.yy.send === "function") return;
  var endpoint = location.pathname.replace(/\/+$/, "") + "/act";
  window.yy = Object.freeze({
    send: function (text) {
      var body = JSON.stringify({ text: String(text == null ? "" : text) });
      return fetch(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: body,
        credentials: "omit",
        cache: "no-store"
      }).then(function (res) {
        if (!res.ok) {
          throw new Error("yy: the chat did not take the message (" + res.status + ")");
        }
        return true;
      });
    }
  });
})();`

// artifactTarget is the chat that opened a preview and the app it runs in.
type artifactTarget struct {
	app    *app
	convID int
}

// artifactClaim records that chat convID of a opened artifact id, so a
// message the page sends goes to that chat and no other.
func artifactClaim(id string, a *app, convID int) {
	if id == "" {
		return
	}
	artifactReg.Lock()
	defer artifactReg.Unlock()
	artifactReg.targets[id] = artifactTarget{app: a, convID: convID}
	delete(artifactReg.lastAct, id)
}

// serveArtifactAction answers POST /a/<id>/act: the message a preview page
// sends to its chat. The body is at most one JSON object {text}; who may
// send it and what happens next is artifactAction's business.
func serveArtifactAction(w http.ResponseWriter, r *http.Request, id string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxArtifactActionBytes+1))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.WriteHeader(artifactAction(id, mygo.CallerPage(r.Context()), body, time.Now()))
}

// artifactAction checks one message from a preview page and, if it is
// allowed, hands it to its chat. It returns the status for the page: 204
// when the chat took it, 403 when the caller is not the preview page
// showing this artifact, 404 when the artifact is unknown, 413 when the
// body is too large, 429 when the page sends too fast, and 400 for
// anything else.
func artifactAction(id string, caller *mygo.Page, body []byte, now time.Time) int {
	artifactReg.Lock()
	target, ok := artifactReg.targets[id]
	artifactReg.Unlock()
	if !ok || target.app == nil || artifactPath(id) == "" {
		return http.StatusNotFound
	}
	if caller == nil || caller != target.app.previewCallerPage() {
		return http.StatusForbidden
	}
	if !target.app.previewShowing(id) {
		return http.StatusForbidden
	}
	if len(body) > maxArtifactActionBytes {
		return http.StatusRequestEntityTooLarge
	}
	text, ok := artifactActionText(body)
	if !ok {
		return http.StatusBadRequest
	}
	artifactReg.Lock()
	if now.Sub(artifactReg.lastAct[id]) < artifactActionGap {
		artifactReg.Unlock()
		return http.StatusTooManyRequests
	}
	artifactReg.lastAct[id] = now
	artifactReg.Unlock()
	convID := target.convID
	target.app.post(func() { target.app.artifactSend(convID, text) })
	return http.StatusNoContent
}

// artifactActionText decodes the one field a page may send: {"text": "..."}.
// Any other field, a non-object body, or an empty or too long text is
// refused, so the page cannot reach anything but words in the chat.
func artifactActionText(body []byte) (string, bool) {
	var in struct {
		Text string `json:"text"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return "", false
	}
	// Nothing after the object: one request, one message.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return "", false
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > maxArtifactActionText {
		return "", false
	}
	return text, true
}

// artifactSend hands text a preview page sent to the chat convID, on the
// main thread. It goes only to the chat that opened the page and only
// while that chat is on show, and it is the user's message: it takes the
// same path as one typed into the composer (queued while a run is going,
// the folder trust question first), except that a line starting with "/"
// is text for the model, never a command for yy.
func (a *app) artifactSend(convID int, text string) {
	c := a.conversationByID(convID)
	if c == nil || a.cur == nil || a.cur.id != convID {
		return
	}
	if a.busy.Peek() {
		a.enqueueNext(a.cur, text, nil)
		return
	}
	if c.pendingWorktree != nil && c.worktree == "" {
		if c.wtBusy {
			return
		}
		a.createPendingWorktree(c, func(errText string) {
			if errText != "" {
				a.toast(errText)
				return
			}
			if p := a.projectByID(c.proj); p != nil && !p.trustAsked {
				a.askTrust(p, text)
				return
			}
			a.beginSendIn(c, text)
		})
		return
	}
	if p := a.projectByID(c.proj); p != nil && !p.trustAsked {
		a.askTrust(p, text)
		return
	}
	a.beginSendIn(c, text)
}
