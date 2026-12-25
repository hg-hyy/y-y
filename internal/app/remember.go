package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/memory"
)

// memoryRule is the standing rule appended to the system prompt when the
// memory tools are mounted. The first message's <memory> block explains the
// tools, but a chat's later turns no longer carry it; this keeps the write
// threshold in front of the model on every turn, and it only asks for a
// work-log entry when the task actually changed files or took several tool
// calls, so plain questions cost nothing.
const memoryRule = "Long-term memory: when a task changes files or takes several tool calls, finish with one short worklog_write entry (task, result, decisions, dead ends, open); when the person states a lasting preference, correction or project decision, save it with memory_write. Never store secrets. Skip both for plain questions."

// withMemoryRule adds the standing memory rule to the system prompt when the
// memory tools are mounted and writable. Plan, grill, tools-minimal and
// unsafe modes mount no write memory tools and get none, and a config with
// memory off gets none either.
func withMemoryRule(text string, a *app) string {
	if !a.cfgCopy().memoryOn() || a.toolsMinimal() || a.readOnlyOn() {
		return text
	}
	if a.approval != nil && a.mode() == approval.Unsafe {
		return text
	}
	if !a.toolsOn("memory_read") {
		return text
	}
	return text + "\n\n" + memoryRule
}

// /remember saves a note without asking the model: the person typed it, so
// the write is deterministic and skips the approval dialog the model's
// memory_write asks for on the global scope. It is the explicit entry point
// the first-message <memory> prompt cannot give: the model often forgets to
// call memory_write, the person saying "remember this" should not.
//
//	/remember <text>                project scope when the chat has one, else global
//	/remember <text> global|project an explicit scope as the last word

// rememberUsage is what /remember with no text answers.
func rememberUsage() string {
	return tr("Usage: /remember <text> [global|project] — saves a note to long-term memory without asking the model. In a reply's menu, Remember this reply saves the reply the same way.",
		"用法：/remember <内容> [global|project] — 不经过模型，直接把一段话记入长期记忆。回复菜单里的「记住这条」也会把该回复这样记下。")
}

// rememberCommand handles /remember.
func (a *app) rememberCommand(cmd string) {
	text := strings.TrimSpace(commandArg(cmd, "/remember"))
	scopeArg := ""
	if fields := strings.Fields(text); len(fields) > 0 {
		last := fields[len(fields)-1]
		if low := strings.ToLower(last); low == "global" || low == "project" {
			scopeArg = low
			text = strings.TrimSpace(strings.TrimSuffix(text, last))
		}
	}
	if text == "" {
		a.notice(cmd, rememberUsage())
		return
	}
	reply, _, ok := a.saveRemembered(text, scopeArg, a.cur)
	if ok {
		reply += tr("\nNew chats in this scope will see it in their memory index.", "\n该作用域下的新聊天会在记忆索引里看到它。")
	}
	a.notice(cmd, reply)
}

// rememberReply saves a reply from its menu item, as the reply's text, in
// the chat's default scope, and confirms it with a toast.
func (a *app) rememberReply(t *turn) {
	if t == nil {
		return
	}
	text := strings.TrimSpace(a.replyPlain(t))
	if text == "" {
		return
	}
	_, toast, ok := a.saveRemembered(text, "", a.conversationOf(t))
	if !ok {
		toast = tr("Could not remember the reply", "无法记住这条回复")
	}
	a.toastMemory(toast)
}

// saveRemembered writes text as a memory note and returns the notice text,
// a short toast and whether the note was saved. A text that looks like a
// credential is refused: memory never stores secrets, and a deterministic
// command has no model to catch it.
func (a *app) saveRemembered(text, scopeArg string, c *conversation) (string, string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return rememberUsage(), "", false
	}
	if rememberLooksSecret(text) {
		return tr("Not saved: the text looks like it holds a secret (key, token or password). Long-term memory never stores secrets.",
			"未保存：内容看起来包含密钥、令牌或密码。长期记忆不保存机密信息。"), "", false
	}
	root, err := memoryRoot()
	if err != nil {
		return tr("Long-term memory is unavailable: ", "长期记忆不可用：") + err.Error(), "", false
	}
	f := a.folderFor(c)
	if !f.trusted {
		return tr("Not saved: this folder is not trusted, so memory is unavailable here; trust the folder first.",
			"未保存：该文件夹未受信任，记忆在此不可用；请先信任该文件夹。"), "", false
	}
	scope, err := memory.ParseScope(scopeArg, f.project != "")
	if err != nil {
		return err.Error(), "", false
	}
	store := memory.New(root)
	e, err := store.Write(scope, f.project, rememberNote(text, scope == memory.Project, time.Now()))
	if err != nil {
		return tr("Could not save the memory: ", "无法保存记忆：") + err.Error(), "", false
	}
	dir, _ := store.Dir(scope, f.project)
	reply := fmt.Sprintf(tr("Remembered \"%s\" in the %s scope: %s", "已记住「%s」（%s 作用域）：%s"),
		e.Description, scope, filepath.Join(dir, e.Name+".md"))
	toast := tr("Remembered: ", "已记住：") + e.Description
	if !a.cfg.memoryOn() {
		reply += tr("\nNote: long-term memory is off in the settings, so new chats will not load it until you turn Tools › Memory on.",
			"\n注意：设置中的长期记忆处于关闭状态，开启 工具 › 记忆 后新聊天才会加载它。")
	}
	return reply, toast, true
}

// rememberNote builds the note for a remembered text: its first line as the
// description, the whole text as the body, type user in the global scope and
// project in a project scope.
func rememberNote(text string, project bool, now time.Time) memory.Entry {
	desc := oneLineText(text, 120)
	if desc == "" {
		desc = oneLineText(text, 200)
	}
	typ := "user"
	if project {
		typ = "project"
	}
	return memory.Entry{
		Name:        rememberName(text, now),
		Type:        typ,
		Description: desc,
		Content:     text,
		Source:      memory.SourceUser,
	}
}

// rememberName makes a note name from a text: the ASCII words of its start
// when there are any, else a timestamp, plus a short hash of the text so two
// different notes never overwrite each other and the same text updates its
// own note.
func rememberName(text string, now time.Time) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
		if b.Len() >= 24 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) < 3 {
		slug = ""
	}
	sum := sha256.Sum256([]byte(text))
	suffix := hex.EncodeToString(sum[:2])
	if slug == "" {
		return "remember-" + now.Format("20060102-150405") + "-" + suffix
	}
	return "remember-" + slug + "-" + suffix
}

// secretLabel matches a labelled credential value, such as "api_key: abc12345"
// or "password=...", that the token shapes of audit.HasSecret do not catch.
var secretLabel = regexp.MustCompile(`(?i)(api[_-]?key|password|passwd|secret|access[_-]?token|auth[_-]?token)\s*[:=：是为]\s*\S{6,}`)

// rememberLooksSecret reports whether text holds a credential: a token shape
// the audit package knows, or a labelled password, key or token value.
func rememberLooksSecret(text string) bool {
	return audit.HasSecret(text) || secretLabel.MatchString(text)
}

// toastMemory shows a short confirmation in the window, on the main thread,
// when the model saves or forgets a note, so the person sees what yy
// remembered without opening /memory.
func (a *app) toastMemory(msg string) {
	if a.c == nil || strings.TrimSpace(msg) == "" {
		return
	}
	a.post(func() {
		if a.c != nil {
			a.c.Toast(msg)
		}
	})
}
