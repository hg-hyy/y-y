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
	// maxArtifactBytes bounds one file the preview serves.
	maxArtifactBytes = 2 << 20
	// artifactCSP is the policy of a preview page: it draws its own inline
	// styles and scripts and the files in its own folder (a picture, style
	// sheet, script or font next to the page, reached by a relative path),
	// posts to its own origin, and reaches nothing else: no network, no
	// frames, no forms, no base URL.
	artifactCSP = "default-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
		"font-src 'self' data:; script-src 'self' 'unsafe-inline'; connect-src 'self'; " +
		"media-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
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

// artifactRequest splits a preview URL path: /a/<id> or /a/<id>/ is the page,
// /a/<id>/act is the endpoint a page sends to, and /a/<id>/<rel...> is a file
// in the artifact's own folder, which the page reaches by a relative path.
func artifactRequest(p string) (id, rest string, ok bool) {
	parts := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 3)
	if len(parts) < 2 || parts[0] != "a" || parts[1] == "" {
		return "", "", false
	}
	if len(parts) == 3 {
		rest = parts[2]
	}
	return parts[1], rest, true
}

// artifactSibling returns the file rel in the folder that holds the artifact
// file, or "" when rel is empty, names a folder, or tries to leave that
// folder. A page loads the pictures, style sheets and scripts beside it by
// relative path (/a/<id>/logo.png); nothing outside its own folder is
// reachable, whichever way the path is spelled.
func artifactSibling(file, rel string) string {
	if file == "" || rel == "" || strings.ContainsRune(rel, 0) || strings.ContainsRune(rel, '\\') {
		return ""
	}
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return ""
		}
	}
	dir := filepath.Dir(file)
	target := filepath.Join(append([]string{dir}, parts...)...)
	inside, err := filepath.Rel(dir, target)
	if err != nil || inside == "." || inside == ".." ||
		strings.HasPrefix(inside, ".."+string(filepath.Separator)) || filepath.IsAbs(inside) {
		return ""
	}
	// Refuse links in every segment, then confirm the resolved path is still
	// inside the artifact folder (catches directory junctions on Windows too).
	cur := dir
	for _, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return ""
		}
	}
	realDir, err1 := filepath.EvalSymlinks(dir)
	realTarget, err2 := filepath.EvalSymlinks(target)
	if err1 != nil || err2 != nil || !pathInside(realDir, realTarget) {
		return ""
	}
	return target
}

func pathInside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// serveArtifact answers one preview request: the registered page or a file in
// its folder, with a content type by extension and the preview policy; a POST
// to /a/<id>/act takes a message the page sends to its chat
// (serveArtifactAction).
func serveArtifact(w http.ResponseWriter, r *http.Request) {
	id, rest, ok := artifactRequest(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if rest == artifactActionSegment {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		serveArtifactAction(w, r, id)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if rest != "" {
			// Only the action endpoint takes POST; a file is fetched with
			// GET or HEAD.
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	file := artifactPath(id)
	if file == "" {
		http.NotFound(w, r)
		return
	}
	if rest != "" {
		file = artifactSibling(file, rest)
		if file == "" {
			http.NotFound(w, r)
			return
		}
	}
	serveArtifactFile(w, r, file)
}

// serveArtifactFile writes one file the preview serves, the page or a file
// beside it: at most maxArtifactBytes, the type by extension, nosniff,
// no-store and the preview policy.
func serveArtifactFile(w http.ResponseWriter, r *http.Request, file string) {
	info, err := os.Lstat(file)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() || info.Size() > maxArtifactBytes {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxArtifactBytes+1))
	if err != nil || len(data) > maxArtifactBytes {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", artifactContentType(file))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", artifactCSP)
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
// sends goes there, and only while that chat is on show. The page URL ends
// with a slash, so a picture or style sheet the page names by a relative
// path resolves inside the artifact's own folder (/a/<id>/<name>).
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
	same := a.previewAddr.Peek() == path
	a.previewAddr.Set(path)
	a.previewNote.Set("")
	if same && a.reloadPreviewView() {
		return
	}
	url := artifactScheme + "://localhost/a/" + id + "/"
	a.loadInPreview(url)
}

// reloadPreviewView loads the preview page again when it is already made,
// and reports whether it did. A page on show again (the same version pressed
// twice, the preview refreshed) is read from disk again instead of being
// left as it was.
func (a *app) reloadPreviewView() bool {
	v := a.currentPreview()
	if v == nil || v.IsDestroyed() {
		return false
	}
	go func() {
		v.Page().Reload()
	}()
	return true
}

// reloadPreview shows the previewed file as it stands on disk now, whether
// the turn changed it through a tool or a shell command, or another program
// changed it.
func (a *app) reloadPreview() {
	path := a.previewAddr.Peek()
	if path == "" {
		return
	}
	if a.reloadPreviewView() {
		return
	}
	a.previewPage(path)
}

// reloadOpenPreview reloads the page the preview panel is showing, if it is
// on show, so a change a turn made without write_file or edit_file (a shell
// command, a build) reaches the page when the turn ends.
func (a *app) reloadOpenPreview() {
	if a.previewAddr.Peek() == "" || !a.panel.Get() || a.panelTab.Peek() != tabPreview {
		return
	}
	a.reloadPreview()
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
			ui.Show(func() bool { return a.previewAddr.Get() != "" }, func() {
				a.iconButton(tr("Reload", "刷新"), kit.RefreshIcon, a.reloadPreview)
			}, nil)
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
