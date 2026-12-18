package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"yy/internal/ui/kit"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"
)

// attachment is an image pasted into the composer: the PNG bytes sent to the
// model, and the bitmap the composer and the chat show.
type attachment struct {
	id        int
	name      string
	mediaType string
	data      []byte
	bmp       *ui.Bitmap
	w, h      int
}

// maxPastedImage bounds a pasted image's bytes, so a huge screenshot does not
// fill the transcript.
const maxPastedImage = 12 << 20

// pasteIntoComposer sees a paste into the composer before its text is
// inserted. An image on the clipboard with no text becomes an attachment and
// the paste is taken; anything else is an ordinary text paste.
func (a *app) pasteIntoComposer(text string) bool {
	if strings.TrimSpace(text) != "" || a.c == nil {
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

// attachmentBar lists the images waiting in the composer, each with a
// thumbnail that opens its preview and a button that drops it.
func (a *app) attachmentBar() {
	ui.Show(func() bool { return len(a.atts.Get()) > 0 }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Padding(0, 2, 4, 2)).Children(func() {
			ui.For(a.atts, func(at *attachment) int { return at.id }, func(at *attachment) {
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

// attach reads a text file the user picks into the composer.
func (a *app) attach() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: tr("Attach a text file", "附加文本文件"),
			Filters: []mygo.FileFilter{{
				Name:       tr("Text", "文本"),
				Extensions: []string{"txt", "md", "json", "go", "py", "js", "ts", "csv", "log", "yaml", "yml", "toml", "html"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		if err != nil {
			a.post(func() { a.c.Toast(tr("Could not read the file: ", "无法读取文件：") + err.Error()) })
			return
		}
		const limit = 48 << 10
		if len(data) > limit {
			data = data[:limit]
		}
		ext := strings.TrimPrefix(filepath.Ext(paths[0]), ".")
		snippet := fmt.Sprintf("\n\n```%s\n%s\n```", ext, strings.TrimRight(string(data), "\n"))
		name := filepath.Base(paths[0])
		a.post(func() {
			a.draft.Set(a.draft.Peek() + snippet)
			a.c.Toast(tr("Attached ", "已附加 ") + name)
		})
	}()
}
