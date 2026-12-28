// Links in an agent's reply: a file it mentions — as inline code, a Markdown
// link or the name of an artifact card — opens in the side panel, a folder
// named as inline code pops the system's file manager window at that folder,
// and a web link opens in the panel's browser.
package app

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// artifactLink is one file name or path of a turn's artifacts to linkify.
type artifactLink struct {
	text string
	dest string
}

// mdLinkPattern matches an existing Markdown link or image, whose text is
// left alone so a mention inside it is not linked twice.
var mdLinkPattern = regexp.MustCompile(`!?\[[^\]\n]*\]\([^)\n]*\)`)

// replyMarkdown is the Markdown shown for a turn: the text as streamed, with
// the names and paths of the files the turn produced turned into links that
// open them in the side panel.
func (a *app) replyMarkdown(t *turn) string {
	text := a.replyPlain(t)
	if t == nil || t.artifacts == nil {
		return text
	}
	arts := t.artifacts.Get()
	if len(arts) == 0 {
		return text
	}
	root := a.stepRoot(t)
	seen := map[string]bool{}
	var links []artifactLink
	for _, art := range arts {
		if art == nil || art.path == "" {
			continue
		}
		abs := filepath.Clean(art.path)
		dest := "yyfile:" + url.PathEscape(filepath.ToSlash(abs))
		add := func(s string) {
			s = strings.TrimSpace(s)
			if s == "" || seen[s] {
				return
			}
			seen[s] = true
			links = append(links, artifactLink{text: s, dest: dest})
		}
		add(art.name)
		if root != "" {
			if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				add(filepath.ToSlash(rel))
			}
		}
		add(filepath.ToSlash(abs))
	}
	if len(links) == 0 {
		return text
	}
	sort.Slice(links, func(i, j int) bool { return len(links[i].text) > len(links[j].text) })
	return linkifyMarkdown(text, links)
}

// linkifyMarkdown replaces artifact mentions outside code blocks, inline code
// and existing links with Markdown links to their files.
func linkifyMarkdown(text string, links []artifactLink) string {
	lines := strings.Split(text, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lines[i] = linkifyLine(line, links)
	}
	return strings.Join(lines, "\n")
}

// linkifyLine replaces mentions in one line of Markdown, skipping inline
// code spans and links already written in the line.
func linkifyLine(line string, links []artifactLink) string {
	if line == "" {
		return line
	}
	protected := mdLinkPattern.FindAllStringIndex(line, -1)
	pi := 0
	inCode := false
	var b strings.Builder
	for i := 0; i < len(line); {
		if pi < len(protected) && i == protected[pi][0] {
			b.WriteString(line[protected[pi][0]:protected[pi][1]])
			i = protected[pi][1]
			pi++
			continue
		}
		if line[i] == '`' {
			inCode = !inCode
			b.WriteByte(line[i])
			i++
			continue
		}
		if !inCode {
			matched := false
			for _, l := range links {
				if strings.HasPrefix(line[i:], l.text) && mentionBoundary(line, i, len(l.text)) {
					b.WriteString("[" + l.text + "](<" + l.dest + ">)")
					i += len(l.text)
					matched = true
					break
				}
			}
			if matched {
				continue
			}
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

// mentionBoundary reports whether a match at line[at:at+n] stands on its own:
// the bytes around it are not part of a longer word or path.
func mentionBoundary(line string, at, n int) bool {
	isPart := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '_' || c == '-' || c == '.' || c == '/' || c == '\\'
	}
	if at > 0 && isPart(line[at-1]) {
		return false
	}
	if end := at + n; end < len(line) && isPart(line[end]) {
		return false
	}
	return true
}

// openReplyLink follows a link clicked in an agent's reply: a file link opens
// in the side panel, a folder link in the system's file manager, a web link
// in the panel's browser.
func (a *app) openReplyLink(dest string) {
	dest = strings.TrimSpace(dest)
	if dest == "" {
		return
	}
	if strings.HasPrefix(dest, "yyfile:") {
		raw := strings.TrimPrefix(dest, "yyfile:")
		if unescaped, err := url.PathUnescape(raw); err == nil {
			raw = unescaped
		}
		a.openLinkedPath(filepath.FromSlash(raw))
		return
	}
	if strings.HasPrefix(dest, "yyfolder:") {
		raw := strings.TrimPrefix(dest, "yyfolder:")
		if unescaped, err := url.PathUnescape(raw); err == nil {
			raw = unescaped
		}
		a.openLinkedFolderPath(filepath.FromSlash(raw))
		return
	}
	if strings.HasPrefix(dest, "http://") || strings.HasPrefix(dest, "https://") {
		a.panel.Set(true)
		a.panelTab.Set(tabWeb)
		a.openPage(dest)
		return
	}
	if !strings.Contains(dest, "://") && !strings.HasPrefix(dest, "mailto:") {
		a.openLinkedPath(dest)
	}
}

// openLinkedPath shows a workspace file named by a reply link in the side
// panel, or says why it cannot.
func (a *app) openLinkedPath(path string) {
	root := defaultWorkspace()
	if a.cur != nil {
		root = a.chatRoot(a.cur)
	}
	abs, err := artifactPanelPath(root, path)
	if err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not open ", "无法打开 ") + path + tr(": ", "：") + err.Error())
		}
		return
	}
	a.showInPanel(abs)
}

// openLinkedFolderPath pops the system's file manager window at the folder a
// reply link names, or says why it cannot: only a folder inside the chat's
// workspace opens.
func (a *app) openLinkedFolderPath(path string) {
	root := ""
	if a.cur != nil {
		root = a.chatRoot(a.cur)
	} else {
		root = a.defaultWorkspace()
	}
	abs, err := artifactDirPath(root, path)
	if err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not open ", "无法打开 ") + path + tr(": ", "：") + err.Error())
		}
		return
	}
	a.openFolderExternally(abs)
}

// codeFileLink turns inline code naming a file or folder in the chat's
// workspace into a link, so a reply that writes `snowy.html` or a path can
// be clicked open. A folder link carries the yyfolder: scheme: a press pops
// the system's file manager at it.
func (a *app) codeFileLink(code string) (string, bool) {
	c := strings.TrimSpace(code)
	if c == "" || strings.ContainsAny(c, "\n\r`") {
		return "", false
	}
	c = trimLineSuffix(c)
	root := ""
	if a.cur != nil {
		root = a.chatRoot(a.cur)
	} else {
		root = a.defaultWorkspace()
	}
	key := root + "\x00" + c
	if dest, ok, hit := lookupCodeLink(key); hit {
		return dest, ok
	}
	dest, ok := codeLinkTarget(root, c)
	storeCodeLink(key, dest, ok)
	return dest, ok
}

// codeLinks remembers what each piece of inline code resolved to for a
// short while. Every time a reply's row mounts its code spans are resolved
// again, and resolving stats the path (and reads a small file to see the
// panel can show it): a switch into a long chat would otherwise walk the
// disk once more for every path its visible replies mention. A file the
// agent writes clears the cache, so a new file is a link at once.
var (
	codeLinksMu sync.Mutex
	codeLinks   = map[string]codeLink{}
)

type codeLink struct {
	dest string
	ok   bool
	at   time.Time
}

// codeLinkTTL is how long a resolution is trusted without asking the disk
// again: long enough to cover a switch and its layout passes, short enough
// that a file made or removed outside the agent shows up on its own.
const codeLinkTTL = 2 * time.Second

// maxCodeLinks caps the cache; clearing it only costs a few stats.
const maxCodeLinks = 4096

// lookupCodeLink returns the remembered resolution of key, if still fresh.
func lookupCodeLink(key string) (dest string, ok, hit bool) {
	codeLinksMu.Lock()
	e, found := codeLinks[key]
	codeLinksMu.Unlock()
	if !found || time.Since(e.at) > codeLinkTTL {
		return "", false, false
	}
	return e.dest, e.ok, true
}

// storeCodeLink remembers what key resolved to.
func storeCodeLink(key, dest string, ok bool) {
	codeLinksMu.Lock()
	if len(codeLinks) >= maxCodeLinks {
		clear(codeLinks)
	}
	codeLinks[key] = codeLink{dest: dest, ok: ok, at: time.Now()}
	codeLinksMu.Unlock()
}

// forgetCodeLinks drops every remembered resolution, as after the agent
// wrote a file a reply may name.
func forgetCodeLinks() {
	codeLinksMu.Lock()
	clear(codeLinks)
	codeLinksMu.Unlock()
}

// codeLinkTarget resolves one piece of inline code to its link, with one
// stat of the path: a file the panel can show is a yyfile: link, a folder a
// yyfolder: link, anything else none.
func codeLinkTarget(root, path string) (string, bool) {
	abs, err := workspaceAbs(root, path, "files")
	if err != nil {
		return "", false
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", false
	}
	if info.IsDir() {
		return "yyfolder:" + url.PathEscape(filepath.ToSlash(abs)), true
	}
	if err := panelFileCheck(abs, path, info); err != nil {
		return "", false
	}
	return "yyfile:" + url.PathEscape(filepath.ToSlash(abs)), true
}

// trimLineSuffix drops a trailing :line, :line:col or #Lline reference from
// a code span naming a file.
func trimLineSuffix(s string) string {
	if i := strings.Index(s, "#L"); i > 0 && digitsOnly(s[i+2:]) {
		s = s[:i]
	}
	if i := strings.LastIndexByte(s, ':'); i > 0 && digitsOnly(s[i+1:]) {
		s = s[:i]
		if j := strings.LastIndexByte(s, ':'); j > 0 && digitsOnly(s[j+1:]) {
			s = s[:j]
		}
	}
	return s
}

// digitsOnly reports whether s is a non-empty run of digits.
func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
