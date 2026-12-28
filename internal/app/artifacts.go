// Artifacts: the files the agent wrote or edited, shown in the chat as cards
// that open in the panel beside it.
package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// artifact is a file the agent made or changed in a turn.
type artifact struct {
	id      int
	path    string     // absolute path on disk
	name    string     // the file's name
	action  string     // "Created", "Updated" or "Edited"
	size    int64      // bytes
	preview string     // the first lines of the file, for the card
	img     *ui.Bitmap // the decoded picture of an image file
	// versions are the turn snapshots that kept this file, oldest first.
	versions []artifactVersion
	// lazy is set on a card rebuilt from a transcript: its size, preview
	// and picture wait until the card is drawn, so restoring a chat does
	// not read and decode every file a history of turns touched.
	lazy *artifactLazy
}

// artifactLazy holds the call a card rebuilt from a transcript was made
// from, and what drawing the card works out from it: the file's size, the
// preview of its first lines, or its decoded picture.
type artifactLazy struct {
	tool, args, root string
	filled           bool
	size             int64
	preview          string
	img              *ui.Bitmap
}

// load fills the card's size, preview and picture from its call the first
// time the card is drawn, or does nothing for a card made live.
func (art *artifact) load() {
	if art == nil || art.lazy == nil {
		return
	}
	lz := art.lazy
	if !lz.filled {
		lz.fill(art.path)
		lz.filled = true
	}
	art.size, art.preview, art.img = lz.size, lz.preview, lz.img
}

// fill reads the file the call named, as buildArtifact does for a live
// call: an image is read and decoded, an edit reads only the head of the
// file for its preview and its size from the file itself, and a write
// previews the content its arguments carried.
func (lz *artifactLazy) fill(path string) {
	content := ""
	if lz.tool == "write_file" {
		content, _ = jsonStringField(lz.args, "content")
	}
	if isImagePath(path) {
		if data, err := os.ReadFile(path); err == nil {
			lz.size = int64(len(data))
			lz.img, _ = decodeImageFile(data)
		}
		if lz.size == 0 {
			lz.size = int64(len(content))
		}
		return
	}
	if lz.tool == "edit_file" {
		content = readHead(path, previewReadBytes)
		lz.size = int64(len(content))
		if info, err := os.Stat(path); err == nil {
			lz.size = info.Size()
		}
	} else {
		lz.size = int64(len(content))
	}
	lz.preview = previewOf(content)
}

// artifactCall remembers a write_file or edit_file call until its result
// says whether it worked.
type artifactCall struct {
	tool string
	args string
}

// isArtifactTool reports whether a tool call makes a file worth showing.
func isArtifactTool(name string) bool {
	return name == "write_file" || name == "edit_file"
}

// artifactFromCall builds the artifact of a tool call recorded in a
// transcript: the arguments name the file, and the result says whether the
// call worked. Only the path is read now; the content, size and preview wait
// until the card is drawn (load).
func artifactFromCall(tool, args, result, root string) *artifact {
	action, ok := artifactCallAction(tool, strings.TrimSpace(result))
	if !ok {
		return nil
	}
	path, ok := jsonStringField(args, "path")
	if !ok {
		return nil
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)
	return &artifact{
		path:   path,
		name:   filepath.Base(path),
		action: action,
		lazy:   &artifactLazy{tool: tool, args: args, root: root},
	}
}

// artifactAction says what a successful write_file or edit_file call did to
// its file, from the result text; false when the call failed or is another
// tool.
func artifactCallAction(tool, result string) (string, bool) {
	switch tool {
	case "write_file":
		if !strings.HasPrefix(result, "Wrote ") {
			return "", false
		}
		if strings.Contains(result, "It is a new file.") {
			return "Created", true
		}
		return "Updated", true
	case "edit_file":
		if !strings.HasPrefix(result, "Edited ") {
			return "", false
		}
		return "Edited", true
	}
	return "", false
}

// buildArtifact builds the card of a file the agent wrote or edited. A call
// that failed makes no artifact: only a successful write has a product.
func buildArtifact(tool, path, content, result, root string) *artifact {
	action, ok := artifactCallAction(tool, strings.TrimSpace(result))
	if !ok {
		return nil
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)
	// An image is previewed as a picture, not as the first lines of its
	// bytes: the card shows the image itself and a press opens it in the
	// panel's image tab.
	if isImagePath(path) {
		art := &artifact{path: path, name: filepath.Base(path), action: action}
		if data, err := os.ReadFile(path); err == nil {
			art.size = int64(len(data))
			art.img, _ = decodeImageFile(data)
		}
		if art.size == 0 {
			art.size = int64(len(content))
		}
		return art
	}
	// An edit carries only the changed text: the card previews the file as
	// it stands now. Only its first lines are read, and the size comes from
	// the file itself, so restoring a chat does not read every edited file
	// whole just to draw a card.
	if tool == "edit_file" && content == "" {
		content = readHead(path, previewReadBytes)
	}
	size := int64(len(content))
	if tool == "edit_file" {
		if info, err := os.Stat(path); err == nil {
			size = info.Size()
		}
	}
	return &artifact{
		path:    path,
		name:    filepath.Base(path),
		action:  action,
		size:    size,
		preview: previewOf(content),
	}
}

// previewOf is the first few lines of an artifact, cut short to fit the card.
func previewOf(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var lines []string
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimRight(ln, " \t")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		if r := []rune(ln); len(r) > 80 {
			ln = string(r[:80]) + "…"
		}
		lines = append(lines, ln)
		if len(lines) == 4 {
			break
		}
	}
	return strings.Join(lines, "\n")
}

// resultText reads a tool result as the text the tools write.
func resultText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(b)
	}
}

// addArtifact puts a file the agent just wrote or changed on its turn, as a
// card under the answer. A file touched twice in one turn keeps one card,
// still saying it was created when the turn made it.
func (a *app) addArtifact(t *turn, art *artifact) {
	if t == nil || art == nil {
		return
	}
	// The file a reply named may be this one: resolve links anew.
	forgetCodeLinks()
	if t.artifacts == nil {
		t.artifacts = ui.NewSignalFunc[[]*artifact](nil, nil)
	}
	art.versions = a.artifactVersions(t, art.path)
	t.artifacts.Update(func(list []*artifact) []*artifact {
		for i, old := range list {
			if old.path == art.path {
				art.id = old.id
				if old.action == "Created" {
					art.action = "Created"
				}
				list[i] = art
				return list
			}
		}
		return append(list, art)
	})
	// The cards of the chat already on screen show the new version too.
	a.refreshArtifactVersions(t.conv)
	a.pinToEndFor(t)
	a.reloadArtifact(art.path)
}

// artifactCards shows the files a turn made or changed, under its answer,
// and above them the plan card of a plan-mode reply.
func (a *app) artifactCards(t *turn) {
	if t == nil {
		return
	}
	// A plan-mode reply gets its plan card when the turn finishes, which is
	// also when done flips true: the card is built from that signal so it
	// appears under the answer without rebuilding the turn.
	// done is read first so the condition always subscribes to it: while the
	// turn runs, plan is still nil and a short-circuit would leave the card
	// with nothing to rebuild on.
	ui.Show(func() bool { return t.done.Get() && t.plan != nil }, func() {
		if t.plan != nil {
			a.planCard(t, t.plan)
		}
	}, nil)
	if t.artifacts == nil {
		return
	}
	ui.Show(func() bool { return len(t.artifacts.Get()) > 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.For(t.artifacts, func(art *artifact) int { return art.id }, func(art *artifact) {
				a.artifactCard(art)
			})
		})
	}, nil)
}

// artifactCard is one artifact: its name, how the turn changed it, and the
// first lines of what it holds. A press opens it in the panel. The version
// buttons sit under it, apart from the press that opens the file, so a
// press near one never opens the wrong thing.
func (a *app) artifactCard(art *artifact) {
	art.load()
	ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.Background(bgCard), s.BorderWidth(1),
		s.BorderColor(fgBorder), s.Overflow(s.Clip)).
		ContextMenu(a.artifactMenu(art)).Children(func() {
		ui.ButtonBase().Label(tr("Open ", "打开 ")+art.name).Tooltip(tr("Open ", "打开 ")+art.path+tr(" in the panel", "（在面板中打开）")).
			OnClick(func() { a.openArtifact(art) }).
			Style(s.Width(s.Fill), s.Padding(11, 12), s.Gap(8), s.Background(bgCard),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(kit.FileIcon).Style(s.FontSize(15), s.TextColor(fgAccent))
						ui.Text(art.name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText),
							s.MaxLines(1), s.Shrink(1))
						ui.Text(artifactActionName(art.action)).Style(s.FontSize(10), s.TextColor(fgMuted), s.Padding(2, 7),
							s.Radius(999), s.Background(bgField))
						if kind := artifactKind(art.path); kind != "" {
							ui.Text(kind).Style(s.FontSize(10), s.TextColor(fgAccent), s.Padding(2, 7),
								s.Radius(999), s.Background(bgField))
						}
						ui.Spacer()
						ui.Text(humanSize(art.size)).Style(s.FontSize(10.5), s.TextColor(fgFaint))
					})
					ui.Show(func() bool { return art.img != nil }, func() {
						ui.Image(art.img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(160), s.Radius(8),
							s.Background(bgField))
					}, func() {
						ui.Show(func() bool { return art.preview != "" }, func() {
							ui.Text(art.preview).Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8),
								s.Background(bgField), s.Font("monospace"), s.FontSize(11),
								s.TextColor(fgMuted), s.MaxLines(4))
						}, nil)
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(shortPath(art.path)).Style(s.FontSize(10.5), s.TextColor(fgMuted),
							s.Background(bgField), s.Padding(2, 6), s.Radius(5), s.MaxLines(1),
							s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
						ui.Text(tr("Open in panel", "在面板中打开")).Style(s.FontSize(10.5), s.TextColor(fgMuted), s.NoShrink(true))
					})
				})
			})
		ui.Show(func() bool { return len(art.versions) > 1 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.PaddingLeft(12),
				s.PaddingRight(12), s.PaddingBottom(11)).Children(func() {
				ui.Text(tr("Versions", "版本")).Style(s.FontSize(11), s.TextColor(fgMuted), s.PaddingRight(2))
				vers := art.versions
				if len(vers) > maxArtifactVersions {
					vers = vers[len(vers)-maxArtifactVersions:]
					ui.Text("…").Style(s.FontSize(11), s.TextColor(fgFaint))
				}
				for _, v := range vers {
					ver := v
					tip := tr("Current version", "当前版本")
					if !ver.Current {
						tip = tr(fmt.Sprintf("Before turn %d", ver.Turn), fmt.Sprintf("第 %d 轮之前", ver.Turn))
					}
					name := fmt.Sprintf("v%d", ver.Index)
					// The button is marked while the panel shows that very
					// version, so the mark moves with the person's press
					// instead of staying on one button.
					shown := func() bool {
						return a.panel.Get() && a.panelTab.Get() == tabPreview && a.previewAddr.Get() == ver.Path
					}
					ui.ButtonBase().Label(name).
						Tooltip(tip+" · "+ver.Path).
						AccessSelected(shown).
						OnClick(func() { a.previewPage(ver.Path) }).
						Style(s.Padding(4, 10), s.Radius(8), s.Cursor(s.CursorPointer),
							s.Background(func() s.Color {
								if shown() {
									return bgFieldHover
								}
								return bgField
							}),
							s.BorderWidth(1),
							s.BorderColor(func() s.Color {
								if shown() {
									return fgAccent
								}
								return fgBorder
							}),
							s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Text(name).Style(s.FontSize(11.5), s.FontWeight(s.Medium),
								s.TextColor(func() s.Color {
									if shown() {
										return fgAccent
									}
									return fgText
								}))
						})
				}
			})
		}, nil)
	})
}

// artifactActionName is how a card names what the turn did to the file.
func artifactActionName(action string) string {
	switch action {
	case "Created":
		return tr("Created", "已创建")
	case "Updated":
		return tr("Updated", "已更新")
	case "Edited":
		return tr("Edited", "已编辑")
	case "Deleted":
		return tr("Deleted", "已删除")
	case "Renamed":
		return tr("Renamed", "已重命名")
	}
	return action
}

// shortPath is a path with the home folder shown as "~", with forward
// slashes so both native and slash-written paths shorten the same way.
func shortPath(path string) string {
	home := homeDir()
	if home == "" {
		return path
	}
	p := filepath.ToSlash(path)
	h := filepath.ToSlash(home)
	if len(p) > len(h) && strings.EqualFold(p[:len(h)], h) && p[len(h)] == '/' {
		return "~" + p[len(h):]
	}
	return path
}

// openArtifact opens an artifact in the panel beside the chat: a web page or
// an SVG in the untrusted preview, anything else in the editor, previewing
// Markdown.
func (a *app) openArtifact(art *artifact) {
	if art == nil || art.path == "" {
		return
	}
	a.showInPanel(art.path)
}

// isPreviewPage reports whether a file is a page the untrusted preview shows:
// an HTML or SVG file the model wrote. It is separate from isHTMLPage, which
// the trusted browser uses for files typed into the address bar, so an SVG
// never reaches the browser's trusted view by either path.
func isPreviewPage(path string) bool {
	if isHTMLPage(path) {
		return true
	}
	return strings.ToLower(filepath.Ext(path)) == ".svg"
}

// artifactKind names the kind of an artifact for its card, and is empty for
// a file with no special way to show it.
func artifactKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm", ".xhtml":
		return tr("Web page", "网页")
	case ".svg":
		return "SVG"
	case ".md", ".markdown":
		return "Markdown"
	}
	return ""
}

// artifactOpenInPreview reports whether the panel is showing path right now in
// the untrusted preview, so a later edit can reload it in place.
func (a *app) artifactOpenInPreview(path string) bool {
	return path != "" && isPreviewPage(path) && a.panel.Get() &&
		a.panelTab.Peek() == tabPreview && a.previewAddr.Peek() == path
}

// reloadArtifact reloads the preview when the turn just changed the file it is
// showing, so the page matches the file without pressing the card again.
func (a *app) reloadArtifact(path string) {
	if !a.artifactOpenInPreview(path) {
		return
	}
	a.previewPage(path)
}
