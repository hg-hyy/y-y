// Artifact preview: an untrusted page of its own that shows a file the agent
// wrote, served from the yyart scheme so a page the model wrote can never
// reach the app's Go methods or the browser's trusted origin. A page can
// send a message back to its chat (artifactaction.go) and nothing else.
package app

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

const (
	// artifactScheme serves artifact pages. Pages must be registered with
	// mygo before the window is made.
	artifactScheme = "yyart"
	// maxArtifactBytes bounds one page the preview serves.
	maxArtifactBytes = 2 << 20
)

var (
	artifactOnce sync.Once
	artifactReg  = struct {
		sync.Mutex
		byID   map[string]string
		byPath map[string]string
		// targets says which chat opened each preview and through which app:
		// a message the page sends goes there, and nowhere else.
		targets map[string]artifactTarget
		// lastAct is when each artifact last sent a message, for the gap
		// between two (artifactActionGap).
		lastAct map[string]time.Time
		seq     int
	}{
		// Ready before any scheme is registered, so a preview opened from a
		// test or a restored chat never writes a nil map.
		byID:    map[string]string{},
		byPath:  map[string]string{},
		targets: map[string]artifactTarget{},
		lastAct: map[string]time.Time{},
	}
)

// registerArtifactScheme serves yyart://localhost/a/<id> from the files the
// artifacts registered. It runs once, before the window exists.
func registerArtifactScheme() {
	artifactOnce.Do(func() {
		_ = mygo.Protocol.HandleFunc(artifactScheme, serveArtifact)
	})
}

// artifactID registers path for the preview and returns its id. A file keeps
// one id, so opening it again reuses the same URL.
func artifactID(path string) string {
	key := artifactKey(path)
	artifactReg.Lock()
	defer artifactReg.Unlock()
	if id, ok := artifactReg.byPath[key]; ok {
		return id
	}
	artifactReg.seq++
	id := fmt.Sprintf("a%d", artifactReg.seq)
	artifactReg.byID[id] = path
	artifactReg.byPath[key] = id
	return id
}

// artifactKey is the key a file is registered under: its clean path, folded
// to lower case on Windows, where one file has one name whatever its case.
func artifactKey(path string) string {
	key := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

// artifactPath returns the file registered under id, or "".
func artifactPath(id string) string {
	artifactReg.Lock()
	defer artifactReg.Unlock()
	return artifactReg.byID[id]
}

// artifactPathOf splits a preview URL path: /a/<id> is the page and
// /a/<id>/<action> the endpoint a page sends to.
func artifactPathOf(p string) (id, action string, ok bool) {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) < 2 || len(parts) > 3 || parts[0] != "a" || parts[1] == "" {
		return "", "", false
	}
	if len(parts) == 3 {
		if parts[2] == "" {
			return "", "", false
		}
		return parts[1], parts[2], true
	}
	return parts[1], "", true
}

// serveArtifact answers one preview request: the registered file, with a
// content type by extension and a policy that lets it draw and post back to
// its own origin; a POST to /a/<id>/act takes a message the page sends to
// its chat (serveArtifactAction).
func serveArtifact(w http.ResponseWriter, r *http.Request) {
	id, action, ok := artifactPathOf(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if action != "" {
		if action != artifactActionSegment {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		serveArtifactAction(w, r, id)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	file := artifactPath(id)
	if file == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() > maxArtifactBytes {
		http.NotFound(w, r)
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, maxArtifactBytes+1))
	if err != nil || len(data) > maxArtifactBytes {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", artifactContentType(file))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

// artifactContentType is the type the preview serves a file as.
func artifactContentType(file string) string {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".html", ".htm", ".xhtml":
		return "text/html; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".md", ".markdown":
		return "text/markdown; charset=utf-8"
	}
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(file))); t != "" {
		return t
	}
	return "text/plain; charset=utf-8"
}

// previewPage shows path in the untrusted preview, making the page the first
// time. It is the only way an artifact page is loaded: never the browser's
// trusted view.
func (a *app) previewPage(path string) {
	a.previewPageFor(path, 0)
}

// previewPageFor is previewPage for the chat convID (0: the chat on show):
// the preview remembers the chat that opened it, so a message the page
// sends goes there, and only while that chat is on show.
func (a *app) previewPageFor(path string, convID int) {
	if path == "" {
		return
	}
	id := artifactID(path)
	if convID == 0 && a.cur != nil {
		convID = a.cur.id
	}
	artifactClaim(id, a, convID)
	a.previewMu.Lock()
	a.previewID = id
	a.previewMu.Unlock()
	a.panel.Set(true)
	a.panelTab.Set(tabPreview)
	a.previewAddr.Set(path)
	a.previewNote.Set("")
	url := artifactScheme + "://localhost/a/" + id
	a.loadInPreview(url)
}

// loadInPreview loads target in the preview page, making it the first time.
func (a *app) loadInPreview(target string) {
	if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
		go func() {
			if err := v.Page().LoadURL(target); err != nil {
				msg := err.Error()
				a.post(func() { a.previewNote.Set(tr("Could not preview: ", "无法预览：") + msg) })
			}
		}()
		return
	}
	a.previewMu.Lock()
	if a.previewMaking {
		// A view is being made: keep the latest target, so a second preview
		// asked for meanwhile is not lost and the last one wins.
		a.previewPending = target
		a.previewMu.Unlock()
		return
	}
	if a.win == nil {
		a.previewMu.Unlock()
		a.previewNote.Set(tr("The window is not ready for a preview yet.", "窗口尚未就绪，暂时无法预览。"))
		return
	}
	a.previewMaking = true
	a.previewMu.Unlock()
	go func() {
		made, err := a.newPreviewView()
		if err != nil {
			msg := err.Error()
			a.post(func() {
				a.previewMu.Lock()
				a.previewMaking = false
				a.previewPending = ""
				a.previewMu.Unlock()
				a.previewNote.Set(tr("Could not make the preview: ", "无法创建预览视图：") + msg)
			})
			return
		}
		load := target
		for {
			a.previewMu.Lock()
			if a.previewPending != "" {
				load = a.previewPending
				a.previewPending = ""
			}
			a.previewMu.Unlock()
			if err := made.Page().LoadURL(load); err != nil {
				msg := err.Error()
				a.post(func() { a.previewNote.Set(tr("Could not preview: ", "无法预览：") + msg) })
			}
			a.previewMu.Lock()
			if a.previewPending == "" {
				a.previewMaking = false
				a.previewMu.Unlock()
				return
			}
			a.previewMu.Unlock()
		}
	}()
}

// previewViewOptions is the page options of the preview web view: untrusted,
// with DevTools off and window.yy.send for sending a message back to the
// chat, so a page the model wrote can only draw in its own view and send
// text.
func previewViewOptions() mygo.PageOptions {
	return mygo.PageOptions{Untrusted: true, DevTools: mygo.DevToolsDisabled, PreloadScript: artifactPreloadScript}
}

// newPreviewView makes the untrusted web view the preview shows.
func (a *app) newPreviewView() (*mygo.WebView, error) {
	if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
		return v, nil
	}
	if a.win == nil {
		return nil, fmt.Errorf("the window is not ready")
	}
	a.previewMakeMu.Lock()
	defer a.previewMakeMu.Unlock()
	if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
		return v, nil
	}
	made, err := a.win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: a.backgroundHex(),
		Page:            previewViewOptions(),
	})
	if err != nil {
		return nil, err
	}
	a.setPreview(made)
	a.post(func() { a.previewOn.Set(true) })
	return made, nil
}

// currentPreview returns the preview page, nil before it is made.
func (a *app) currentPreview() *mygo.WebView {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	return a.preview
}

// setPreview records the preview page.
func (a *app) setPreview(v *mygo.WebView) {
	a.previewMu.Lock()
	a.preview = v
	if v != nil && !v.IsDestroyed() {
		a.previewPg = v.Page()
	} else {
		a.previewPg = nil
	}
	a.previewMu.Unlock()
}

// previewCallerPage is the page of the preview web view, nil before it is
// made or once it is gone: only it may send a message back to the chat.
func (a *app) previewCallerPage() *mygo.Page {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	if a.preview != nil && a.preview.IsDestroyed() {
		return nil
	}
	return a.previewPg
}

// previewShowing reports whether the preview is showing artifact id.
func (a *app) previewShowing(id string) bool {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	return a.previewID == id
}

// previewPanel is the panel's artifact tool: what it shows and the untrusted
// page.
func (a *app) previewPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(8),
			s.Padding(0, 12)).Children(func() {
			ui.Icon(kit.FileIcon).Style(s.FontSize(15), s.TextColor(fgAccent))
			ui.Text(func() string {
				addr := a.previewAddr.Get()
				if addr == "" {
					return tr("No artifact", "没有成品")
				}
				return filepath.Base(addr)
			}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.Grow(1), s.MinWidth(0))
			ui.Text(tr("untrusted", "不受信任")).Style(s.FontSize(10), s.TextColor(fgMuted),
				s.Padding(2, 7), s.Radius(999), s.Background(bgField))
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.previewOn.Get() }, func() {
			if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
				ui.WebView(v).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
		}, func() {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center),
				s.Gap(9), s.Padding(24)).Children(func() {
				ui.Icon(kit.FileIcon).Style(s.FontSize(24), s.TextColor(fgFaint))
				ui.Text(tr("Open an artifact to preview it here", "打开一个成品在这里预览")).
					Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(fgText))
				ui.Text(func() string { return a.previewNote.Get() }).
					Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(3))
			})
		})
	})
}
