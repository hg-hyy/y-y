// Handover: /handover writes handover.md into the chat's working folder in
// five sections, so another session or a person can take over the work
// without this chat's transcript.
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/message"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/applog"
	"yy/internal/audit"
	"yy/internal/runtime"
	"yy/internal/transcript"
)

// handoverName is the file /handover writes in the working folder.
const handoverName = "handover.md"

// handoverSourceMark names the chat that wrote a handover document in its
// header, as an HTML comment so Markdown readers hide it:
// "<!-- yy-handover-chat: <sid> -->".
const handoverSourceMark = "<!-- yy-handover-chat: "

// handoverWorkingMark and handoverProjectMark label the header lines yy
// writes from the session facts, so the document always carries the real
// folders of the chat that wrote it, whatever path the model repeated.
const (
	handoverWorkingMark = "> Working folder: "
	handoverProjectMark = "> Project folder: "
)

// handoverMaxRunes bounds the transcript sent to the model; older messages
// are dropped from the middle when a chat is longer than this.
const handoverMaxRunes = 100000

// handoverSections are the level-2 headings a handover document must carry.
var handoverSections = []string{"Objective", "Important Details", "Work State", "Next Move", "Relevant Files"}

// handoverPrompt asks the model for the five-section handover document. It
// keeps Important Details to what a new session cannot get from its own
// environment (constraints still holding, decisions still binding) and makes
// the model name memories instead of repeating them, so the document carries
// the work state and not a stale copy of yy's session facts.
const handoverPrompt = `You write a handover document so another session of the coding agent, or a person, can take over the current work without the original conversation.

Use only facts from the conversation and the session facts below; do not invent files, commands or results. Write in the language of the conversation. Be concise and concrete: paths, commands, decisions and limits.

A new session gets its own current environment and tool list from yy, so do not restate what it will see for itself: working folder, project folder or trust, model, approval mode, session modes, mounted tools, OS or shell. A copy of those goes stale and crowds out what only this conversation knows. Write each fact once, in the one section where a reader looks for it first: a refused command or blocked host goes under 关键约束, and Blocked only says what is still blocked now. For anything already saved to long-term memory, name the memory entry and what it records instead of repeating its content. Paths must come from the session facts or a tool result in the conversation, never from memory.

Reply with Markdown that has exactly these five level-2 sections, in this order. Keep the five ## headings exactly as written below, in English, with no numbering, colons or translated headings, even when the body is in another language; write the bodies in the language of the conversation:

## Objective
What the work is trying to achieve and what done means.

## Important Details
Only what a new session cannot learn from its own environment or the files: constraints that still hold, decisions that still bind and pitfalls already hit. Write None under a subsection when nothing belongs there.

### 关键约束
Limits that still hold and were not obvious from the code or the files: commands or operations the approver refused (say they must not be retried), blocked hosts or tools, sandbox limits, agreements with the user.

### 关键决策
Decisions made and why, approaches ruled out, and gotchas already hit, so the next session does not repeat them.

## Work State
### Completed
What is done and verified.

### Active
What is in progress right now. A background task or service belongs to this app run only and does not carry over to a new session: never write that one is still running unless the session facts list it as running, and then say it is not inherited and how to check or restart it.

### Blocked
What is blocked or unverified right now, and why; write None when nothing is. Do not repeat a limit already written under 关键约束.

## Next Move
The next concrete steps in order, each with how to verify it.

## Relevant Files
Files read, written or changed, with one short note on each. Paths must match the session facts or a tool result.

Never include secrets, API keys, tokens or passwords.`

// handoverRequest closes the handover input after the transcript. Without
// it a model that sees a long conversation ending in a question keeps
// answering that conversation instead of writing the document: the system
// prompt alone did not stop the model from replying with a diagnostic answer.
const handoverRequest = "\n\n---\nNow write the handover document for the conversation above. Follow the system instructions: reply with only the Markdown document, starting directly with ## Objective and containing the five level-2 sections in order. Do not continue the conversation or answer its questions."

// handoverTimeout bounds the one model call /handover makes, so a stalled
// endpoint gives the pending guard back instead of holding it forever. It is
// a variable so a test can shorten it.
var handoverTimeout = 2 * time.Minute

// handoverCommand answers /handover: one model call over the chat turns the
// work into handover.md in the chat's working folder. An answer that lacks
// the five sections, or a failed call, leaves any existing file untouched.
//
// The call runs in the background: it can stream for a long time, and doing
// it on the window's thread froze yy until the model answered. The exchange
// starts with a "writing" notice whose text becomes the result when the call
// returns.
func (a *app) handoverCommand(cmd string) {
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before writing a handover.", "有任务正在进行：请等待完成或先停止，再生成交接文档。"))
		return
	}
	c := a.cur
	if c == nil || c.side {
		a.notice(cmd, tr("Open a main chat first: /handover writes its handover.md.", "请先打开一个主聊天：/handover 会为它写入 handover.md。"))
		return
	}
	if c.handoverPending.Load() {
		a.notice(cmd, tr("A handover is being written already: wait for it to finish.", "已在生成交接文档：请等待完成。"))
		return
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		a.notice(cmd, tr("Writing a handover asks the model, but no API key is set.", "生成交接文档需要调用模型，但尚未设置 API 密钥。"))
		return
	}
	store := a.ensureStore(c)
	if store == nil {
		a.notice(cmd, tr("Could not open this chat: ", "无法打开此聊天：")+storeErrorText(c, tr("its transcript folder could not be opened.", "无法打开聊天记录文件夹。")))
		return
	}
	if store.Empty() {
		a.notice(cmd, tr("Nothing to hand over yet: this chat has no messages.", "暂无可交接的内容：当前聊天还没有消息。"))
		return
	}
	root := a.chatRoot(c)
	if root == "" {
		a.notice(cmd, tr("This chat has no working folder to write handover.md in.", "当前聊天没有可写入 handover.md 的工作文件夹。"))
		return
	}
	input := a.handoverFacts(c) + "\nConversation:\n\n" + trimHandoverInput(handoverTranscript(store.ItemsCopy())) + handoverRequest
	if !c.handoverPending.CompareAndSwap(false, true) {
		a.notice(cmd, tr("A handover is being written already: wait for it to finish.", "已在生成交接文档：请等待完成。"))
		return
	}
	cfg := a.cfg
	client := openai.NewClient(
		option.WithAPIKey(cfg.APIKey),
		option.WithBaseURL(cfg.BaseURL),
	)
	pending := a.notice(cmd, tr("Writing the handover document…", "正在生成交接文档…"))
	origin := a.handoverOrigin(c)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), handoverTimeout)
		defer cancel()
		reply, err := chatText(ctx, client, cfg.Model, []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(handoverPrompt),
			openai.UserMessage(input),
		})
		notice, wrote, reason := handoverResult(root, reply, err, ctx.Err() == context.DeadlineExceeded, origin)
		a.post(func() {
			c.handoverPending.Store(false)
			pending.text.Set(notice)
			if wrote {
				a.refreshHandoverCard()
			}
			a.auditHandover(origin.sid, wrote, reason, root)
		})
	}()
}

// auditHandover records one /handover run in the audit trail: the file it
// wrote, or why it wrote none. /handover adds no transcript turn, so this
// entry is the chat's own record that it ran the command.
func (a *app) auditHandover(sid string, wrote bool, reason, root string) {
	if wrote {
		a.auditWithSession(sid, audit.TypeFile, "/handover", "write", filepath.Join(root, handoverName))
		return
	}
	a.auditWithSession(sid, audit.TypeFile, "/handover", "refused", audit.RedactSecrets(reason))
}

// handoverOrigin is what yy knows for certain about the chat that wrote a
// handover: its session id and the folders it worked in. yy writes these
// header lines itself, so a path the model misremembers cannot become the
// document's provenance.
type handoverOrigin struct {
	sid            string
	workingFolder  string
	projectFolder  string
	projectTrusted bool
}

// handoverOrigin collects the provenance of c for the handover header.
func (a *app) handoverOrigin(c *conversation) handoverOrigin {
	o := handoverOrigin{sid: c.sid, workingFolder: a.chatRoot(c)}
	if p := a.projectByID(c.proj); p != nil && p.path != "" {
		o.projectFolder, o.projectTrusted = p.path, p.trusted
	}
	return o
}

// handoverHeader is the document header yy writes itself: when the handover
// was generated, the real folders of the chat that wrote it, and the source
// chat's session id as an HTML comment the handover card reads.
func handoverHeader(at time.Time, o handoverOrigin) string {
	var b strings.Builder
	b.WriteString("# Handover\n\n")
	fmt.Fprintf(&b, "> Generated by yy /handover on %s.\n", at.Format("2006-01-02 15:04"))
	if o.workingFolder != "" {
		fmt.Fprintf(&b, "%s%s\n", handoverWorkingMark, o.workingFolder)
	}
	if o.projectFolder != "" {
		fmt.Fprintf(&b, "%s%s (trusted: %t)\n", handoverProjectMark, o.projectFolder, o.projectTrusted)
	}
	if o.sid != "" {
		b.WriteString(handoverSourceMark + o.sid + " -->\n")
	}
	return b.String()
}

// handoverResult validates the model's answer and writes handover.md in root
// (and its shared-workspace copy), returning the notice to show, whether a
// file was written, and why none was written when it wrote none (the audit
// entry's detail). origin is the chat that wrote it and its real folders,
// recorded in the header so the handover card can say which chat it came
// from and a reader sees where it was written. It touches no window state,
// so it runs in the background call's goroutine.
func handoverResult(root, reply string, callErr error, timedOut bool, origin handoverOrigin) (string, bool, string) {
	if callErr != nil {
		if timedOut {
			return tr("Could not write the handover: the model call timed out and was stopped, so handover.md was not written.",
				"无法生成交接文档：模型调用超时已停止，未写入 handover.md。"), false, "model call timed out"
		}
		return tr("Could not write the handover: ", "无法生成交接文档：") + callErr.Error(), false, "model call failed: " + callErr.Error()
	}
	body := stripHandoverFence(reply)
	if strings.TrimSpace(body) == "" {
		applog.Printf("handover answer was empty")
		return tr("Could not write the handover: the model returned an empty answer, so handover.md was not written.",
			"无法生成交接文档：模型返回了空回答，未写入 handover.md。"), false, "model returned an empty answer"
	}
	if missing := missingHandoverSections(body); len(missing) > 0 {
		applog.Printf("handover answer lacked sections %v; answer head: %q", missing, oneLineText(body, 200))
		return fmt.Sprintf(tr("The model's answer lacked the handover sections (%s), so handover.md was not written.", "模型的回答缺少交接文档小节（%s），未写入 handover.md。"), strings.Join(missing, ", ")), false, "model answer lacked sections: " + strings.Join(missing, ", ")
	}
	path := filepath.Join(root, handoverName)
	doc := handoverHeader(time.Now(), origin) + "\n" + audit.RedactSecrets(body) + "\n"
	if err := writeHandover(path, []byte(doc)); err != nil {
		return tr("Could not write ", "无法写入 ") + path + tr(": ", "：") + err.Error(), false, "write failed: " + err.Error()
	}
	// A chat working in its own folder also leaves a copy in the shared
	// workspace root: a new chat has no folder of its own yet, so its
	// handover card looks there for the last handover to pick up.
	if shared := defaultWorkspace(); shared != "" && !sameDir(root, shared) {
		if err := writeHandover(filepath.Join(shared, handoverName), []byte(doc)); err != nil {
			applog.Printf("handover copy in the shared workspace not written: %v", err)
		}
	}
	return tr("Wrote the handover to ", "已生成交接文档：") + path, true, ""
}

// handoverFacts is the deterministic part of the handover input: the facts
// yy knows about this session, so the model does not have to guess them.
func (a *app) handoverFacts(c *conversation) string {
	var b strings.Builder
	b.WriteString("Session facts (from yy, not written by the user):\n")
	if c.title != nil {
		if title := strings.TrimSpace(c.title.Peek()); title != "" {
			fmt.Fprintf(&b, "- Chat title: %s\n", title)
		}
	}
	o := a.handoverOrigin(c)
	fmt.Fprintf(&b, "- Working folder: %s\n", o.workingFolder)
	if o.projectFolder != "" {
		fmt.Fprintf(&b, "- Project folder: %s (trusted: %t)\n", o.projectFolder, o.projectTrusted)
	}
	if c.worktree != "" {
		fmt.Fprintf(&b, "- Worktree: %s (branch %s)\n", c.worktree, c.worktreeBranch)
	}
	fmt.Fprintf(&b, "- Model: %s\n", a.cfg.Model)
	fmt.Fprintf(&b, "- Approval mode: %s\n", a.mode().String())
	basic := a.toolsOnly != nil && a.toolsOnly.Peek()
	fmt.Fprintf(&b, "- Session modes: plan=%t grill=%t unsafe=%t basic_tools_only=%t\n", a.planOn(), a.grillOn(), a.unsafeOn(), basic)
	fmt.Fprintf(&b, "- Tools mounted: %s\n", strings.Join(a.toolNames(), ", "))
	if tasks := a.handoverBackgroundTasks(c.id); len(tasks) == 0 {
		b.WriteString("- Background tasks of this chat: none in this app run\n")
	} else {
		b.WriteString("- Background tasks of this chat (this app run only, not carried over to a new session):\n")
		for _, t := range tasks {
			fmt.Fprintf(&b, "  - %s\n", t)
		}
	}
	fmt.Fprintf(&b, "- Date: %s\n", time.Now().Format("2006-01-02"))
	return b.String()
}

// handoverBackgroundTasks lists this chat's background tasks as yy knows them
// right now: a task still marked running lives only in this app run, and a
// task cut off by a restart is already marked interrupted. Finished tasks are
// left out: the transcript carries their outcome.
func (a *app) handoverBackgroundTasks(convID int) []string {
	now := time.Now()
	a.taskMu.Lock()
	defer a.taskMu.Unlock()
	var out []string
	for _, t := range a.taskList {
		if t.convID != convID || (t.done && !t.interrupted) {
			continue
		}
		state := taskState(*t, now)
		if !t.done {
			state += " (this app run only, not carried over to a new session)"
		}
		out = append(out, fmt.Sprintf("%d: %s — %s", t.id, state, oneLineText(t.command, 80)))
	}
	return out
}

// handoverTranscript flattens the chat's messages into one text for the
// handover prompt, without the <context> block that opens the first message.
func handoverTranscript(items []*message.Message) string {
	var b strings.Builder
	for _, m := range items {
		if m == nil {
			continue
		}
		text := strings.TrimSpace(transcript.StripContextBlock(runtime.MessageText(m)))
		if text == "" {
			continue
		}
		role := string(m.Role)
		if role == "" {
			role = "user"
		}
		fmt.Fprintf(&b, "[%s]\n%s\n\n", role, text)
	}
	return b.String()
}

// trimHandoverInput keeps the head (the first ask) and the newest tail of a
// long transcript within handoverMaxRunes, marking what was left out.
func trimHandoverInput(text string) string {
	r := []rune(text)
	if len(r) <= handoverMaxRunes {
		return text
	}
	note := []rune("\n[... older messages omitted ...]\n")
	head := handoverMaxRunes / 5
	tail := handoverMaxRunes - head - len(note)
	return string(r[:head]) + string(note) + string(r[len(r)-tail:])
}

// stripHandoverFence removes one Markdown code fence around the whole
// answer, which models sometimes add.
func stripHandoverFence(text string) string {
	t := strings.TrimSpace(text)
	if len(t) < 6 || !strings.HasPrefix(t, "```") || !strings.HasSuffix(t, "```") {
		return t
	}
	if i := strings.Index(t, "\n"); i >= 0 {
		t = t[i+1:]
	}
	if j := strings.LastIndex(t, "```"); j >= 0 {
		t = t[:j]
	}
	return strings.TrimSpace(t)
}

// handoverSectionAliases maps the localized headings a model may write when
// the conversation is in Chinese to the English section they stand for, so a
// translated heading still counts as the section it covers.
var handoverSectionAliases = map[string]string{
	"目标":   "Objective",
	"重要细节": "Important Details",
	"重要信息": "Important Details",
	"工作状态": "Work State",
	"当前状态": "Work State",
	"下一步":  "Next Move",
	"后续步骤": "Next Move",
	"相关文件": "Relevant Files",
}

// handoverHeadingKey normalizes a heading the way models actually write it:
// any heading depth, emphasis, a leading list number, a trailing colon, a
// parenthetical translation, or a localized heading. The prompt pins the
// English headings, but a model that translates or numbers them still wrote
// the section, and rejecting the whole document for punctuation loses the work.
func handoverHeadingKey(heading string) string {
	h := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(heading), "#"))
	h = strings.Trim(h, "*_ ")
	h = trimHandoverHeadingNumber(h)
	h = strings.TrimRight(h, ":：.。 ")
	if i := strings.IndexAny(h, "(（"); i > 0 {
		h = strings.TrimSpace(h[:i])
	}
	if alias, ok := handoverSectionAliases[h]; ok {
		return alias
	}
	return h
}

// trimHandoverHeadingNumber drops a leading list number such as "1. ", "1) "
// or "1、" from a heading.
func trimHandoverHeadingNumber(h string) string {
	i := 0
	for i < len(h) && h[i] >= '0' && h[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(h) {
		return h
	}
	for _, sep := range []string{".", ")", "、", ":", "："} {
		if strings.HasPrefix(h[i:], sep) {
			if rest := strings.TrimSpace(h[i+len(sep):]); rest != "" {
				return rest
			}
		}
	}
	return h
}

// missingHandoverSections lists the required headings the answer lacks;
// matching ignores heading depth, case, list numbers, trailing punctuation,
// parenthetical translations and localized headings.
func missingHandoverSections(text string) []string {
	found := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if !strings.HasPrefix(l, "#") {
			continue
		}
		found[strings.ToLower(handoverHeadingKey(l))] = true
	}
	var missing []string
	for _, s := range handoverSections {
		if !found[strings.ToLower(s)] {
			missing = append(missing, "## "+s)
		}
	}
	return missing
}

// writeHandover replaces path atomically: a temp file in the same folder is
// written and renamed over it, so a failed write never leaves half a file.
func writeHandover(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".handover-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
