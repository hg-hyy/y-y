// The file links in a reply: resting on one shows the file's full path, and
// its context menu opens the file or its folder, saves a copy, copies its
// path, or adds it to the chat.
package app

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// linkedPath is the file a reply link points at, and whether the link is a
// file link at all: an artifact mention (a yyfile: destination, carrying the
// absolute path) or a relative or absolute path written as a Markdown link.
// Web links, mail addresses and in-page anchors are not file links.
func linkedPath(dest string) (string, bool) {
	dest = strings.TrimSpace(dest)
	if dest == "" || strings.HasPrefix(dest, "#") {
		return "", false
	}
	raw := dest
	if strings.HasPrefix(dest, "yyfile:") {
		raw = strings.TrimPrefix(dest, "yyfile:")
	} else if strings.Contains(dest, "://") || strings.HasPrefix(dest, "mailto:") {
		return "", false
	}
	if unescaped, err := url.PathUnescape(raw); err == nil {
		raw = unescaped
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	return raw, true
}

// linkPreview is the tip of a file link in a reply: the file's full path, so
// the reader can see where a short name points before opening it. A link
// that is not a file link keeps the theme's own tip.
func (a *app) linkPreview(dest string) func(tip ui.Element) {
	path, ok := linkedPath(dest)
	if !ok {
		return nil
	}
	abs := filepath.ToSlash(a.linkedAbsPath(path))
	return func(tip ui.Element) {
		tip.Style(s.Padding(8, 10), s.MaxWidth(520))
		ui.Text(abs).Style(s.FontSize(12), s.TextColor(fgText))
	}
}

// linkMenu is the context menu of a link in a reply. A file link opens the
// file or its folder, saves a copy where the person picks, copies the path
// to hand over, and adds the file to the chat as an @ reference; a web link
// opens in the panel's browser and copies its address.
func (a *app) linkMenu(m *ui.Menu, dest string) {
	dest = strings.TrimSpace(dest)
	if path, ok := linkedPath(dest); ok {
		m.Item(tr("Open", "打开")).OnClick(func() { a.openReplyLink(dest) })
		m.Item(tr("Open folder", "打开文件夹")).OnClick(func() { a.openLinkedFolder(path) })
		m.Item(tr("Save as…", "另存为…")).OnClick(func() { a.saveLinkedPath(path) })
		m.Item(tr("Share", "分享给好友")).OnClick(func() { a.shareLinkedPath(path) })
		m.Item(tr("Add to chat", "添加到对话")).OnClick(func() { a.addLinkedPathToChat(path) })
		return
	}
	if strings.HasPrefix(dest, "http://") || strings.HasPrefix(dest, "https://") {
		m.Item(tr("Open in browser", "在浏览器中打开")).OnClick(func() { a.openReplyLink(dest) })
		m.Item(tr("Copy link", "复制链接")).OnClick(func() {
			if a.c != nil {
				a.c.WriteClipboard(dest)
				a.c.Toast(tr("Copied", "已复制"))
			}
		})
	}
}

// linkedAbsPath resolves a linked path against the chat's folder, the way
// opening it does, and returns the path on this system's separators.
func (a *app) linkedAbsPath(path string) string {
	p := filepath.FromSlash(path)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	root := defaultWorkspace()
	if a.cur != nil {
		root = a.chatRoot(a.cur)
	}
	if root == "" {
		return p
	}
	return filepath.Clean(filepath.Join(root, p))
}

// openLinkedFolder shows the folder holding a linked file in the panel's
// Files tab.
func (a *app) openLinkedFolder(path string) {
	abs := a.linkedAbsPath(path)
	dir := filepath.Dir(abs)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		if a.c != nil {
			a.c.Toast(tr("Could not open the folder: ", "无法打开文件夹：") + dir)
		}
		return
	}
	a.panel.Set(true)
	a.loadDir(dir)
	a.panelTab.Set(tabFiles)
}

// saveLinkedPath asks where to save a copy of a linked file, then copies it
// there. The save dialog runs on its own goroutine and the copy reports back
// on the window's thread.
func (a *app) saveLinkedPath(path string) {
	src := a.linkedAbsPath(path)
	if _, err := os.Stat(src); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save a copy: ", "无法另存为：") + err.Error())
		}
		return
	}
	win := a.win
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       tr("Save a copy", "另存为"),
			Parent:      win,
			DefaultPath: filepath.Join(homeDir(), filepath.Base(src)),
		})
		if err != nil || dst == "" {
			return
		}
		if err := copyLinkedFile(src, dst); err != nil {
			msg := err.Error()
			a.post(func() {
				if a.c != nil {
					a.c.Toast(tr("Could not save a copy: ", "无法另存为：") + msg)
				}
			})
			return
		}
		a.post(func() {
			if a.c != nil {
				a.c.Toast(tr("Saved a copy to ", "已另存为 ") + dst)
			}
		})
	}()
}

// copyLinkedFile copies the bytes of src to dst, creating dst when needed.
func copyLinkedFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// shareLinkedPath copies a linked file's path to the clipboard, so it can be
// pasted to someone else.
func (a *app) shareLinkedPath(path string) {
	if a.c == nil {
		return
	}
	abs := a.linkedAbsPath(path)
	a.c.WriteClipboard(abs)
	a.c.Toast(tr("Copied the path: ", "已复制路径：") + abs)
}

// addLinkedPathToChat puts a linked file into the composer: an @ reference
// when the file sits in the chat's folder (the @ mention expands to the file
// when the message is sent), otherwise its path in code.
func (a *app) addLinkedPathToChat(path string) {
	abs := a.linkedAbsPath(path)
	root := defaultWorkspace()
	if a.cur != nil {
		root = a.chatRoot(a.cur)
	}
	text := ""
	if root != "" {
		if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !strings.ContainsAny(rel, " \t") {
			text = "@" + filepath.ToSlash(rel)
		}
	}
	if text == "" {
		text = "`" + filepath.ToSlash(abs) + "`"
	}
	draft := appendSelection(a.draft.Peek(), text)
	a.draft.Set(draft)
	if a.field != nil {
		a.field.Focus()
		n := len([]rune(draft))
		a.field.SetTextSelection(n, n)
	}
}
