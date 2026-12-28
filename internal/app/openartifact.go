package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// openArtifactPath shows a workspace file in the side panel for the model:
// HTML and SVG open in the untrusted preview, everything the editor can show
// opens in the editor. Only files inside the chat's workspace are accepted.
func (a *app) openArtifactPath(ctx context.Context, path string) (string, error) {
	ws := a.workspace(ctx)
	if err := ws.Err(); err != nil {
		return toolText("", err)
	}
	abs, err := artifactPanelPath(ws.Root, path)
	if err != nil {
		return toolText("", err)
	}
	a.post(func() { a.showInPanelFor(abs, conversationOfTurn(ctx)) })
	if isPreviewPage(abs) {
		return "Opened " + filepath.Base(abs) + " in the untrusted preview panel.", nil
	}
	return "Opened " + filepath.Base(abs) + " in the side panel.", nil
}

// conversationOfTurn is the chat a tool call's turn belongs to, or 0 when
// the call is not tied to a turn.
func conversationOfTurn(ctx context.Context) int {
	if t := turnFrom(ctx); t != nil {
		return t.conv
	}
	return 0
}

// artifactPanelPath resolves path under root and checks that it is a file
// the panel can show.
func artifactPanelPath(root, path string) (string, error) {
	abs, err := workspaceAbs(root, path, "files")
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("could not find %s", path)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a folder, not a file", path)
	}
	if err := panelFileCheck(abs, path, info); err != nil {
		return "", err
	}
	return abs, nil
}

// workspaceAbs resolves path under root and checks that it stays inside
// root; kind names what the caller opens, for the error.
func workspaceAbs(root, path, kind string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("path is required")
	}
	root = filepath.Clean(root)
	if root == "" || root == "." {
		return "", errors.New("the workspace folder is unavailable")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	abs := filepath.Clean(path)
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s is outside the workspace; only %s in the chat's workspace can be opened", path, kind)
	}
	return abs, nil
}

// panelFileCheck reports whether the panel can show the file at abs (a
// preview page within its size, or a small text or image file), with the
// reason it cannot; display names the file in the error. Checking a text
// file reads it once, and the answer is remembered per size and
// modification time: resolving a reply's inline code would otherwise read
// the whole file again every time the row mounts.
func panelFileCheck(abs, display string, info os.FileInfo) error {
	if isPreviewPage(abs) {
		if info.Size() > maxArtifactBytes {
			return fmt.Errorf("%s is too large for the preview", display)
		}
		return nil
	}
	if info.Size() > 1<<20 {
		return fmt.Errorf("%s is too large to show in the editor", display)
	}
	shownMu.Lock()
	e, hit := shownCache[abs]
	shownMu.Unlock()
	if hit && e.size == info.Size() && e.mod.Equal(info.ModTime()) {
		if e.ok {
			return nil
		}
		return fmt.Errorf("%s does not look like text or an image", display)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("could not read %s", display)
	}
	_, img := decodeImageFile(data)
	ok := img || bytes.IndexByte(data, 0) < 0
	shownMu.Lock()
	if len(shownCache) >= maxShownCache {
		clear(shownCache)
	}
	shownCache[abs] = shownEntry{size: info.Size(), mod: info.ModTime(), ok: ok}
	shownMu.Unlock()
	if !ok {
		return fmt.Errorf("%s does not look like text or an image", display)
	}
	return nil
}

// shownCache remembers whether a file's bytes looked like text or an image
// the panel can show, per path and its size and modification time.
var (
	shownMu    sync.Mutex
	shownCache = map[string]shownEntry{}
)

type shownEntry struct {
	size int64
	mod  time.Time
	ok   bool
}

// maxShownCache caps the content-check cache; clearing it only costs a read
// per link on the next mount.
const maxShownCache = 2048

// artifactDirPath resolves path under root and checks that it is an existing
// folder inside the chat's workspace, the folder counterpart of
// artifactPanelPath: a folder a reply names opens in the panel's Files tab.
func artifactDirPath(root, path string) (string, error) {
	abs, err := workspaceAbs(root, path, "folders")
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("could not find %s", path)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", path)
	}
	return abs, nil
}

// showInPanel shows path in the side panel: HTML and SVG in the untrusted
// preview, other files in the editor (Markdown in its rendered view).
func (a *app) showInPanel(path string) {
	a.showInPanelFor(path, 0)
}

// showInPanelFor is showInPanel for the chat convID (0: the chat on show):
// a page opened there remembers the chat, so a message it sends goes back
// to that chat.
func (a *app) showInPanelFor(path string, convID int) {
	if path == "" {
		return
	}
	a.panel.Set(true)
	if isPreviewPage(path) {
		a.previewPageFor(path, convID)
		return
	}
	a.openFile(path)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		a.docView.Set(1)
	default:
		a.docView.Set(0)
	}
}
