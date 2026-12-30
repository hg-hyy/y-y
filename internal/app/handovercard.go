// Handover card: a new chat whose working folder holds a handover.md (written
// by /handover) offers it in the empty state as a foldable card with the
// sections the document carries. Its buttons open the document in the panel,
// put @handover.md into the composer (nothing is sent or injected behind the
// person's back), or ignore this version of the file until a newer one is
// written.
package app

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/ui/kit"
)

const (
	// handoverCardReadMax bounds how much of handover.md the card reads.
	handoverCardReadMax = 64 << 10
	// handoverCardPreviewRunes bounds the body text the expanded card shows.
	handoverCardPreviewRunes = 1500
	// handoverCardHeight bounds the expanded preview's height, in pixels.
	handoverCardHeight = 220
)

// handoverCard is the handover.md of a chat's working folder: where it is,
// when it was written, the chat that wrote it, the level-2 sections it
// carries and the start of its body.
type handoverCard struct {
	dir       string
	path      string
	generated string
	// source is the session id of the chat that wrote the document, empty
	// for a document without the header's comment or written by hand.
	source   string
	sections []string
	preview  string
	mtime    time.Time
}

// ok reports whether there is a card to show: the zero card is none.
func (c handoverCard) ok() bool { return c.path != "" }

// handoverKey is what the card remakes on: the file, its version and whether
// it is folded.
type handoverKey struct {
	path   string
	mtime  int64
	folded bool
}

// handoverState is the app's handover card state: the card of the chat on
// show, whether it is folded, and the versions the person ignored, keyed by
// the working folder. A newer handover.md in the same folder shows again.
type handoverState struct {
	once      sync.Once
	card      *ui.Signal[handoverCard]
	folded    *ui.Signal[bool]
	dismissed map[string]time.Time
}

// signals makes the card's signals on first use and returns them.
func (h *handoverState) signals() (*ui.Signal[handoverCard], *ui.Signal[bool]) {
	h.once.Do(func() {
		h.card = ui.NewSignalFunc(handoverCard{}, sameHandoverCard)
		h.folded = ui.NewSignal(false)
		h.dismissed = map[string]time.Time{}
	})
	return h.card, h.folded
}

// sameHandoverCard reports whether two cards show the same version of the
// same file: the card wakes its view only when that changes.
func sameHandoverCard(a, b handoverCard) bool {
	return a.dir == b.dir && a.path == b.path && a.mtime.Equal(b.mtime)
}

// refreshHandoverCard reads the handover.md of the chat on show again. It is
// called when the chat, its project or its worktree changes, after /handover
// writes a file, and when the card is ignored.
func (a *app) refreshHandoverCard() {
	card, _ := a.handover.signals()
	card.Set(a.handoverCardNow())
}

// requestHandoverCard reads the handover.md of the chat on show in the
// background and sets the card when it lands, unless a newer request came
// in between. The chat opens at once; the card follows a moment later.
func (a *app) requestHandoverCard() {
	card, _ := a.handover.signals()
	a.handoverSeq++
	seq := a.handoverSeq
	c := a.cur
	if c == nil || c.side {
		card.Set(handoverCard{})
		return
	}
	dir := a.chatDir(c)
	if dir == "" {
		card.Set(handoverCard{})
		return
	}
	go func() {
		hc, ok := readHandoverCard(dir)
		a.post(func() {
			if seq != a.handoverSeq {
				return
			}
			if !ok {
				card.Set(handoverCard{})
				return
			}
			if at, ignored := a.handover.dismissed[hc.dir]; ignored && at.Equal(hc.mtime) {
				card.Set(handoverCard{})
				return
			}
			card.Set(hc)
		})
	}()
}

// handoverCardNow is the card the chat on show would show: none for a side
// chat, a chat without a working folder, a folder without handover.md, or a
// version the person ignored.
func (a *app) handoverCardNow() handoverCard {
	c := a.cur
	if c == nil || c.side {
		return handoverCard{}
	}
	dir := a.chatDir(c)
	if dir == "" {
		return handoverCard{}
	}
	hc, ok := readHandoverCard(dir)
	if !ok {
		return handoverCard{}
	}
	if at, ignored := a.handover.dismissed[hc.dir]; ignored && at.Equal(hc.mtime) {
		return handoverCard{}
	}
	return hc
}

// readHandoverCard reads handover.md in dir: its header time, its level-2
// sections and the start of its body. It reports false when the file is
// missing, not a regular file or unreadable.
func readHandoverCard(dir string) (handoverCard, bool) {
	path := filepath.Join(dir, handoverName)
	f, err := os.Open(path)
	if err != nil {
		return handoverCard{}, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return handoverCard{}, false
	}
	data, err := io.ReadAll(io.LimitReader(f, handoverCardReadMax))
	if err != nil {
		return handoverCard{}, false
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	hc := handoverCard{
		dir:   filepath.Clean(dir),
		path:  path,
		mtime: info.ModTime(),
	}
	hc.generated = handoverGeneratedAt(text)
	if hc.generated == "" {
		hc.generated = info.ModTime().Format("2006-01-02 15:04")
	}
	hc.source = handoverSourceSID(text)
	hc.sections, hc.preview = handoverOutline(text)
	return hc, true
}

// handoverGeneratedAt reads the time from the header line /handover writes:
// "> Generated by yy /handover on 2006-01-02 15:04."
func handoverGeneratedAt(text string) string {
	const mark = "> Generated by yy /handover on "
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, mark) {
			return strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(l, mark)), ".")
		}
		if strings.HasPrefix(l, "## ") {
			break
		}
	}
	return ""
}

// handoverSourceSID reads the session id of the chat that wrote the document
// from the comment /handover puts in its header; empty when there is none or
// it is malformed.
func handoverSourceSID(text string) string {
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		if strings.HasPrefix(l, handoverSourceMark) {
			sid := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(l, handoverSourceMark), "-->"))
			if sid != "" && !strings.ContainsAny(sid, " \t<>") {
				return sid
			}
			return ""
		}
		if strings.HasPrefix(l, "## ") {
			break
		}
	}
	return ""
}

// handoverOutline lists the level-2 headings of a handover document and the
// Markdown below its header, cut to what the card previews. Headings inside
// code fences are ignored, and a file without level-2 headings previews its
// Markdown. The preview keeps its Markdown marks, so the card renders it as
// a document rather than showing the source.
func handoverOutline(text string) (sections []string, preview string) {
	inFence, started := false, false
	var body []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		fence := strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
		if fence {
			inFence = !inFence
		}
		if !fence && !inFence {
			if strings.HasPrefix(line, "## ") {
				started = true
				if s := strings.TrimSpace(strings.TrimPrefix(line, "## ")); s != "" && len(sections) < 12 {
					sections = append(sections, s)
				}
			}
			if !started {
				continue
			}
		} else if !started {
			continue
		}
		body = append(body, line)
	}
	if len(body) == 0 {
		// A handover.md without level-2 sections still previews its text.
		for _, raw := range strings.Split(text, "\n") {
			l := strings.TrimSpace(raw)
			if strings.HasPrefix(l, "# ") || strings.HasPrefix(l, "> ") {
				continue
			}
			body = append(body, raw)
		}
	}
	preview = strings.TrimSpace(strings.Join(body, "\n"))
	if r := []rune(preview); len(r) > handoverCardPreviewRunes {
		preview = strings.TrimSpace(string(r[:handoverCardPreviewRunes])) + "…"
	}
	return sections, preview
}

// handoverCardMeta is the line beside the card's title: the file and when it
// was written.
func handoverCardMeta(c handoverCard) string {
	if c.generated == "" {
		return filepath.Base(c.path)
	}
	return filepath.Base(c.path) + tr(" · written ", " · 生成于 ") + c.generated
}

// handoverView is the handover card of the empty chat. It builds nothing when
// there is no card to show.
func (a *app) handoverView() {
	card, fold := a.handover.signals()
	ui.DynamicOn(func() handoverKey {
		c := card.Get()
		return handoverKey{path: c.path, mtime: c.mtime.UnixNano(), folded: fold.Get()}
	}, func(k handoverKey) {
		c := card.Peek()
		if !c.ok() {
			return
		}
		a.handoverCardView(c, k.folded)
	})
}

// handoverCardView is the card: the file and when it was written, a fold
// button, the sections and a bounded preview while unfolded, and the buttons
// to use it in this chat, open it in the panel, or ignore it.
func (a *app) handoverCardView(c handoverCard, folded bool) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Gap(8), s.Padding(10, 12), s.Radius(12),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(kit.FileIcon).Style(s.FontSize(14), s.TextColor(fgAccent))
			ui.Text(tr("Handover document", "交接文档")).
				Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText), s.NoShrink(true))
			ui.Text(handoverCardMeta(c)).
				Style(s.FontSize(11), s.TextColor(fgMuted), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
			if src := a.handoverSourceChat(c); src != nil {
				a.handoverSourceChip(src)
			}
			a.handoverFoldButton(folded)
		})
		if !folded {
			if len(c.sections) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Justify(s.Start)).Children(func() {
					for _, sec := range c.sections {
						ui.Text(sec).Style(s.FontSize(10.5), s.Padding(2, 7), s.Radius(999),
							s.Background(bgField), s.TextColor(fgMuted), s.MaxLines(1))
					}
				})
			}
			if c.preview != "" {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(handoverCardHeight)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8), s.Background(bgField)).Children(func() {
						markdown.View(c.preview, a.handoverMarkdown())
					})
				})
			}
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.PrimaryButton(tr("Use in this chat", "带入本次对话")).OnClick(a.useHandoverInDraft)
			ui.Button(tr("Open", "打开")).OnClick(func() { a.showInPanel(c.path) })
			ui.Button(tr("Ignore", "忽略")).OnClick(a.ignoreHandover)
		})
	})
}

// conversationBySID finds a main chat by its session id: nil when no chat
// in the list has it (deleted, or from another profile).
func (a *app) conversationBySID(sid string) *conversation {
	if sid == "" {
		return nil
	}
	for _, conv := range a.convs.Peek() {
		if conv.sid == sid && !conv.side {
			return conv
		}
	}
	return nil
}

// handoverSourceChat finds the chat that wrote c, by its session id: nil
// when the document names none or the chat is gone.
func (a *app) handoverSourceChat(c handoverCard) *conversation {
	return a.conversationBySID(c.source)
}

// handoverSourceChip is the header's link to the chat that wrote the
// handover: its title, and a click opens that chat (looked up again then,
// so a chat deleted while the card shows is not opened).
func (a *app) handoverSourceChip(src *conversation) {
	title := ""
	if src.title != nil {
		title = strings.TrimSpace(src.title.Peek())
	}
	if title == "" {
		title = tr("New chat", "新聊天")
	}
	sid := src.sid
	ui.ButtonBase().Label(tr("From ", "来自 ")+title).
		Tooltip(tr("Open the chat that wrote this handover", "打开生成这份交接文档的聊天")).
		OnClick(func() {
			if c := a.conversationBySID(sid); c != nil {
				a.openConversation(c)
			}
		}).
		Style(s.Padding(2, 7), s.Radius(999), s.Background(bgField), s.Cursor(s.CursorPointer),
			s.NoShrink(true), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text(tr("From ", "来自 ")).Style(s.FontSize(10.5), s.TextColor(fgMuted), s.NoShrink(true))
				ui.Text(title).Style(s.FontSize(10.5), s.TextColor(fgAccent), s.MaxLines(1), s.Ellipsis("…"), s.MaxWidth(140))
			})
		})
}

// handoverMarkdown is how the card shows the handover document's Markdown:
// smaller and more muted than a reply, with headings in the text color,
// kept on the app so the card's views read one set of options.
func (a *app) handoverMarkdown() *markdown.Options {
	if a.handoverMD == nil {
		th := &markdown.Theme{
			FontSize:       12,
			LineHeight:     1.5,
			BlockSpacing:   0.6,
			Text:           fgMuted,
			Muted:          fgMuted,
			Link:           fgAccent,
			Strong:         fgText,
			StrongWeight:   s.Bold,
			Code:           fgText,
			CodeBackground: bgFieldHover,
		}
		for i := range th.Headings {
			th.Headings[i].Color = fgText
			th.Headings[i].Top = 1.0
			th.Headings[i].Bottom = 0.4
		}
		th.Headings[5].Color = fgMuted
		a.handoverMD = &markdown.Options{Theme: th, WrapCode: true}
	}
	return a.handoverMD
}

// handoverFoldButton folds and unfolds the handover preview.
func (a *app) handoverFoldButton(folded bool) {
	_, fold := a.handover.signals()
	label, icon := tr("Collapse the handover document", "折叠交接文档"), kit.ChevronDownIcon
	if folded {
		label, icon = tr("Expand the handover document", "展开交接文档"), kit.ChevronRightIcon
	}
	ui.ButtonBase().Label(label).Tooltip(tr("Show or hide the handover preview", "展开或收起交接文档预览")).
		OnClick(func() { fold.Set(!fold.Peek()) }).
		Style(s.Width(24), s.Height(24), s.Radius(8), s.NoShrink(true), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(icon).Style(s.FontSize(12), s.TextColor(fgMuted))
		})
}

// useHandoverInDraft puts @handover.md into the composer: the person decides
// whether to send it, and nothing is added to the conversation quietly.
func (a *app) useHandoverInDraft() {
	ref := "@" + handoverName
	d := strings.TrimSpace(a.draft.Peek())
	switch {
	case d == "":
		a.draft.Set(ref)
	case !strings.Contains(d, ref):
		a.draft.Set(d + " " + ref)
	}
	if a.field != nil {
		a.field.Focus()
	}
}

// ignoreHandover hides the card for this version of handover.md: a newer
// file written in the same folder shows again.
func (a *app) ignoreHandover() {
	card, _ := a.handover.signals()
	c := card.Peek()
	if !c.ok() {
		return
	}
	a.handover.dismissed[c.dir] = c.mtime
	a.refreshHandoverCard()
}
