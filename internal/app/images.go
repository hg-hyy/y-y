package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"yy/internal/ui/kit"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"
)

// attachment is something waiting in the composer: a pasted or captured
// image (the PNG bytes sent to the model, and the bitmap the composer and
// the chat show), or a file attached by path (shown as a pill with its name
// and read into the prompt when the message is sent).
type attachment struct {
	id        int
	name      string
	mediaType string
	data      []byte
	bmp       *ui.Bitmap
	w, h      int
	// path is the absolute path of an attached file; empty for an image.
	path string
	// text is a long paste kept folded out of the composer until the
	// message is sent; empty for images and files.
	text string
}

// isFile reports whether the attachment is a file attached by path rather
// than an image.
func (at *attachment) isFile() bool { return at != nil && at.path != "" && at.bmp == nil }

// isText reports whether the attachment is a long paste folded out of the
// composer rather than an image or a file.
func (at *attachment) isText() bool { return at != nil && at.text != "" }

// dirLabel is the folder holding path, in slash form with a trailing slash,
// as the file pill's tip shows it.
func dirLabel(path string) string {
	dir := filepath.ToSlash(filepath.Dir(path))
	if !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	return dir
}

// maxPastedImage bounds a pasted image's bytes, so a huge screenshot does not
// fill the transcript.
const maxPastedImage = 12 << 20

// pasteFoldChars is the pasted length past which the text is folded into a
// pill above the composer instead of filling the field: the pill names the
// character count, puts the text back into the field when expanded, and
// sends it with the message either way.
const pasteFoldChars = 1500

// pasteIntoComposer sees a paste into the composer before its text is
// inserted. A long text paste is folded into a pill that shows its length,
// an image on the clipboard with no text becomes an attachment and the paste
// is taken; anything else is an ordinary text paste.
func (a *app) pasteIntoComposer(text string) bool {
	if strings.TrimSpace(text) != "" {
		return a.foldPaste(text)
	}
	if a.c == nil {
		return false
	}
	raw, err := a.c.Clipboard().Data(transfer.PNG).Read(transfer.PNG)
	if err != nil || len(raw) == 0 {
		return false
	}
	if len(raw) > maxPastedImage {
		a.c.Toast(tr("The pasted image is too large (over 12 MB).", "粘贴的图片太大（超过 12 MB）。"))
		return true
	}
	bmp, err := ui.DecodeBitmap(raw)
	if err != nil {
		a.c.Toast(tr("Could not read the pasted image: ", "无法读取粘贴的图片：") + err.Error())
		return true
	}
	a.ids++
	at := &attachment{id: a.ids, name: fmt.Sprintf("pasted-%d.png", a.ids), mediaType: "image/png", data: raw, bmp: bmp}
	at.w, at.h = bmp.Size()
	a.atts.Update(func(list []*attachment) []*attachment { return append(list, at) })
	return true
}

// foldPaste keeps a long paste out of the composer as a pill: pastes up to
// pasteFoldChars runes go into the field as usual.
func (a *app) foldPaste(text string) bool {
	if utf8.RuneCountInString(text) <= pasteFoldChars {
		return false
	}
	a.ids++
	at := &attachment{id: a.ids, text: text}
	a.atts.Update(func(list []*attachment) []*attachment { return append(list, at) })
	return true
}

// expandPastedText puts a folded paste back into the composer to edit and
// drops its pill.
func (a *app) expandPastedText(at *attachment) {
	if !at.isText() {
		return
	}
	a.removeAttachment(at.id)
	d := strings.TrimRight(a.draft.Peek(), "\n")
	if strings.TrimSpace(d) == "" {
		a.replaceDraft(at.text)
		return
	}
	a.replaceDraft(d + "\n\n" + at.text)
}

// takeFolded removes the folded long pastes from the composer and returns
// their text in order, joined by a blank line; "" when none are folded.
func (a *app) takeFolded() string {
	list := a.atts.Peek()
	folded := false
	for _, at := range list {
		if at.isText() {
			folded = true
			break
		}
	}
	if !folded {
		return ""
	}
	var texts []string
	kept := make([]*attachment, 0, len(list))
	for _, at := range list {
		if at.isText() {
			texts = append(texts, at.text)
			continue
		}
		kept = append(kept, at)
	}
	if len(kept) == 0 {
		kept = nil
	}
	a.atts.Set(kept)
	return strings.Join(texts, "\n\n")
}

// removeAttachment drops one image from the composer's attachments.
func (a *app) removeAttachment(id int) {
	a.atts.Update(func(list []*attachment) []*attachment {
		out := make([]*attachment, 0, len(list))
		for _, at := range list {
			if at.id != id {
				out = append(out, at)
			}
		}
		return out
	})
}

// takeAtts hands the composer's attachments to the message being sent and
// empties the composer's list.
func (a *app) takeAtts() []*attachment {
	list := a.atts.Peek()
	if len(list) == 0 {
		return nil
	}
	out := append([]*attachment(nil), list...)
	a.atts.Set(nil)
	return out
}

// addFileAttachment puts a file into the composer as a pill. A file already
// in the composer is not added twice; a path that is not a readable file is
// reported and left out.
func (a *app) addFileAttachment(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		if a.c != nil {
			if err == nil {
				a.c.Toast(filepath.Base(abs) + tr(" is a folder, not a file", " 是文件夹，不是文件"))
			} else {
				a.c.Toast(tr("Could not attach ", "无法附加 ") + filepath.Base(abs) + tr(": ", "：") + err.Error())
			}
		}
		return false
	}
	for _, at := range a.atts.Peek() {
		if at.isFile() && sameDocPath(at.path, abs) {
			return true
		}
	}
	a.ids++
	at := &attachment{id: a.ids, name: filepath.Base(abs), path: abs}
	a.atts.Update(func(list []*attachment) []*attachment { return append(list, at) })
	return true
}

// openAttachment opens an attached file in the side panel, the way its pill
// does when clicked.
func (a *app) openAttachment(at *attachment) {
	if at == nil {
		return
	}
	if at.isFile() {
		if _, err := os.Stat(at.path); err != nil {
			if a.c != nil {
				a.c.Toast(tr("Could not open ", "无法打开 ") + at.name + tr(": ", "：") + err.Error())
			}
			return
		}
		a.showInPanel(at.path)
		return
	}
	a.previewAttachment(at)
}

// previewAttachment shows a pasted image in a preview tab of the right panel,
// whether it is still in the composer or already in a message.
func (a *app) previewAttachment(at *attachment) {
	if at == nil || at.bmp == nil {
		return
	}
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	a.loadImageTab("", at.name, at.bmp, at.w, at.h)
}

// attachmentBar lists what waits in the composer: each pasted image with a
// thumbnail that opens its preview and a button that drops it, and each
// attached file as a pill with a remove button on the left and its name that
// opens the file in the panel.
func (a *app) attachmentBar() {
	ui.Show(func() bool { return len(a.atts.Get()) > 0 }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Padding(0, 2, 4, 2)).Children(func() {
			ui.For(a.atts, func(at *attachment) int { return at.id }, func(at *attachment) {
				if at.isText() {
					a.textAttachmentPill(at)
					return
				}
				if at.isFile() {
					a.fileAttachmentPill(at)
					return
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(3, 5, 3, 3), s.Radius(10),
					s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder)).Children(func() {
					ui.ButtonBase().Label(at.name).Tooltip(tr("Preview ", "预览 ")+at.name).
						OnClick(func() { a.previewAttachment(at) }).
						Style(s.Align(s.Center), s.Gap(6), s.Radius(7), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Image(at.bmp).Fit(ui.Cover).Style(s.Width(36), s.Height(36), s.Radius(7))
							ui.Text(at.name).Style(s.FontSize(11.5), s.TextColor(fgText), s.MaxLines(1))
						})
					ui.ButtonBase().Label(tr("Remove image", "移除图片")).Tooltip(tr("Remove", "移除")).
						OnClick(func() { a.removeAttachment(at.id) }).
						Style(s.Width(18), s.Height(18), s.Radius(5), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(bgFieldHover))).
						Children(func() { ui.Icon(kit.CloseIcon).Style(s.FontSize(9), s.TextColor(fgMuted)) })
				})
			})
		})
	}, nil)
}

// textAttachmentPill is a long paste folded in the composer: its length,
// a button that expands it back into the field to edit, and one that drops
// it.
func (a *app) textAttachmentPill(at *attachment) {
	n := utf8.RuneCountInString(at.text)
	label := tr(fmt.Sprintf("Pasted text · %d characters", n), fmt.Sprintf("已粘贴长文本 · %d 字", n))
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2, 8, 4, 3), s.Radius(999),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder), s.MaxWidth(320)).Children(func() {
		ui.ButtonBase().Label(tr("Remove pasted text", "移除粘贴的长文本")).Tooltip(tr("Remove", "移除")).
			OnClick(func() { a.removeAttachment(at.id) }).
			Style(s.Width(18), s.Height(18), s.Radius(9), s.NoShrink(true),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() { ui.Icon(kit.CloseIcon).Style(s.FontSize(9), s.TextColor(fgMuted)) })
		ui.ButtonBase().Label(tr("Expand pasted text", "展开粘贴的长文本")).Tooltip(label).
			OnClick(func() { a.expandPastedText(at) }).
			Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 4), s.Radius(8), s.MinWidth(0),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Icon(kit.FileIcon).Style(s.FontSize(12), s.TextColor(fgMuted))
				ui.Text(label).Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0))
			})
	})
}

// fileAttachmentPill is one attached file in the composer: a rounded pill
// with a remove button on the left and the file's name, which opens the
// file; resting on it shows the folder it sits in.
func (a *app) fileAttachmentPill(at *attachment) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2, 8, 4, 3), s.Radius(999),
		s.Background(s.RGBA(38, 108, 246, 0.16)), s.MaxWidth(280)).Children(func() {
		ui.ButtonBase().Label(tr("Remove ", "移除 ")+at.name).Tooltip(tr("Remove", "移除")).
			OnClick(func() { a.removeAttachment(at.id) }).
			Style(s.Width(18), s.Height(18), s.Radius(9), s.NoShrink(true),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() { ui.Icon(kit.CloseIcon).Style(s.FontSize(9), s.TextColor(fgMuted)) })
		ui.ButtonBase().Label(at.name).Tooltip(dirLabel(at.path)).
			OnClick(func() { a.openAttachment(at) }).
			Style(s.Align(s.Center), s.Padding(2, 4), s.Radius(8), s.MinWidth(0),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Text(at.name).Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1),
					s.Ellipsis("…"), s.MinWidth(0))
			})
	})
}

// userMessage is the user's message as the model receives it: the prompt
// text and any pasted images, as data the OpenAI provider sends as image_url
// parts.
func userMessage(prompt string, atts []*attachment) *message.Message {
	contents := make([]message.Content, 0, 1+len(atts))
	if prompt != "" || len(atts) == 0 {
		contents = append(contents, &message.TextContent{Text: prompt})
	}
	for _, at := range atts {
		if at == nil || len(at.data) == 0 {
			continue
		}
		contents = append(contents, &message.DataContent{
			Name:      at.name,
			Data:      base64.StdEncoding.EncodeToString(at.data),
			MediaType: at.mediaType,
		})
	}
	return message.New(contents...)
}

// attach asks for a file and adds it to the composer as a pill; the file is
// read when the message is sent.
func (a *app) attach() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: tr("Attach a file", "附加文件"),
			Filters: []mygo.FileFilter{{
				Name:       tr("Text", "文本"),
				Extensions: []string{"txt", "md", "json", "go", "py", "js", "ts", "csv", "log", "yaml", "yml", "toml", "html"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		a.post(func() { a.addFileAttachment(path) })
	}()
}

// expandFileAtts appends the contents of attached files to the prompt as
// fenced blocks, the way @ mentions expand. A file that cannot be read, is
// binary or is huge is left out.
func expandFileAtts(prompt string, atts []*attachment) string {
	var blocks []string
	for _, at := range atts {
		if !at.isFile() {
			continue
		}
		full := filepath.Clean(at.path)
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		if len(data) > 48<<10 {
			data = data[:48<<10]
		}
		if bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		ext := strings.TrimPrefix(filepath.Ext(full), ".")
		blocks = append(blocks, fmt.Sprintf("File `%s`:\n```%s\n%s\n```",
			filepath.ToSlash(full), ext, strings.TrimRight(string(data), "\n")))
	}
	if len(blocks) == 0 {
		return prompt
	}
	joined := strings.Join(blocks, "\n\n")
	if strings.TrimSpace(prompt) == "" {
		return joined
	}
	return prompt + "\n\n" + joined
}

// attsTitle names a chat whose first message carried attachments and no
// text: the first attached file's name, or "Image" for pictures alone.
func attsTitle(atts []*attachment) string {
	for _, at := range atts {
		if at.isFile() {
			return at.name
		}
	}
	return tr("Image", "图片")
}
