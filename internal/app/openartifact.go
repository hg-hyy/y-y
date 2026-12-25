package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
		return "", fmt.Errorf("%s is outside the workspace; only files in the chat's workspace can be opened", path)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("could not find %s", path)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a folder, not a file", path)
	}
	if isPreviewPage(abs) {
		if info.Size() > maxArtifactBytes {
			return "", fmt.Errorf("%s is too large for the preview", path)
		}
		return abs, nil
	}
	if info.Size() > 1<<20 {
		return "", fmt.Errorf("%s is too large to show in the editor", path)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("could not read %s", path)
	}
	if _, ok := decodeImageFile(data); !ok && strings.IndexByte(string(data), 0) >= 0 {
		return "", fmt.Errorf("%s does not look like text or an image", path)
	}
	return abs, nil
}

// artifactDirPath resolves path under root and checks that it is an existing
// folder inside the chat's workspace, the folder counterpart of
// artifactPanelPath: a folder a reply names opens in the panel's Files tab.
func artifactDirPath(root, path string) (string, error) {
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
		return "", fmt.Errorf("%s is outside the workspace; only folders in the chat's workspace can be opened", path)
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
