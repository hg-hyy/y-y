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

// handoverMaxRunes bounds the transcript sent to the model; older messages
// are dropped from the middle when a chat is longer than this.
const handoverMaxRunes = 100000

// handoverSections are the level-2 headings a handover document must carry.
var handoverSections = []string{"Objective", "Important Details", "Work State", "Next Move", "Relevant Files"}

// handoverPrompt asks the model for the five-section handover document.
const handoverPrompt = `You write a handover document so another session of the coding agent, or a person, can take over the current work without the original conversation.

Use only facts from the conversation and the session facts below; do not invent files, commands or results. Write in the language of the conversation. Be concise and concrete: paths, commands, decisions and limits.

Reply with Markdown that has exactly these five level-2 sections, in this order:

## Objective
What the work is trying to achieve and what done means.

## Important Details
### 角色边界
What this session may and may not do: modes, approvals, sandbox and folder trust.
### 环境约定
Working folder, project, OS/shell, model and constraints that must keep holding.
### 可用工具链
The tools this session has and the commands used to build, run or verify the work.

## Work State
### Completed
What is done and verified.
### Active
What is in progress right now.
### Blocked
What is blocked or unverified, and why; write None when nothing is.

## Next Move
The next concrete steps in order, each with how to verify it.

## Relevant Files
Files read, written or changed, with one short note on each.

Never include secrets, API keys, tokens or passwords.`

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
	input := a.handoverFacts(c) + "\nConversation:\n\n" + trimHandoverInput(handoverTranscript(store.ItemsCopy()))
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
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), handoverTimeout)
		defer cancel()
		reply, err := chatText(ctx, client, cfg.Model, []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(handoverPrompt),
			openai.UserMessage(input),
		})
		notice, wrote := handoverResult(root, reply, err, ctx.Err() == context.DeadlineExceeded)
		a.post(func() {
			c.handoverPending.Store(false)
			pending.text.Set(notice)
			if wrote {
				a.refreshHandoverCard()
			}
		})
	}()
}

// handoverResult validates the model's answer and writes handover.md in root
// (and its shared-workspace copy), returning the notice to show and whether
// a file was written. It touches no window state, so it runs in the
// background call's goroutine.
func handoverResult(root, reply string, callErr error, timedOut bool) (string, bool) {
	if callErr != nil {
		if timedOut {
			return tr("Could not write the handover: the model call timed out and was stopped, so handover.md was not written.",
				"无法生成交接文档：模型调用超时已停止，未写入 handover.md。"), false
		}
		return tr("Could not write the handover: ", "无法生成交接文档：") + callErr.Error(), false
	}
	body := stripHandoverFence(reply)
	if missing := missingHandoverSections(body); len(missing) > 0 {
		return fmt.Sprintf(tr("The model's answer lacked the handover sections (%s), so handover.md was not written.", "模型的回答缺少交接文档小节（%s），未写入 handover.md。"), strings.Join(missing, ", ")), false
	}
	path := filepath.Join(root, handoverName)
	doc := "# Handover\n\n> Generated by yy /handover on " + time.Now().Format("2006-01-02 15:04") + ".\n\n" + audit.RedactSecrets(body) + "\n"
	if err := writeHandover(path, []byte(doc)); err != nil {
		return tr("Could not write ", "无法写入 ") + path + tr(": ", "：") + err.Error(), false
	}
	// A chat working in its own folder also leaves a copy in the shared
	// workspace root: a new chat has no folder of its own yet, so its
	// handover card looks there for the last handover to pick up.
	if shared := defaultWorkspace(); shared != "" && !sameDir(root, shared) {
		if err := writeHandover(filepath.Join(shared, handoverName), []byte(doc)); err != nil {
			applog.Printf("handover copy in the shared workspace not written: %v", err)
		}
	}
	return tr("Wrote the handover to ", "已生成交接文档：") + path, true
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
	fmt.Fprintf(&b, "- Working folder: %s\n", a.chatRoot(c))
	if p := a.projectByID(c.proj); p != nil && p.path != "" {
		fmt.Fprintf(&b, "- Project folder: %s (trusted: %t)\n", p.path, p.trusted)
	}
	if c.worktree != "" {
		fmt.Fprintf(&b, "- Worktree: %s (branch %s)\n", c.worktree, c.worktreeBranch)
	}
	fmt.Fprintf(&b, "- Model: %s\n", a.cfg.Model)
	fmt.Fprintf(&b, "- Approval mode: %s\n", a.mode().String())
	basic := a.toolsOnly != nil && a.toolsOnly.Peek()
	fmt.Fprintf(&b, "- Session modes: plan=%t grill=%t unsafe=%t basic_tools_only=%t\n", a.planOn(), a.grillOn(), a.unsafeOn(), basic)
	fmt.Fprintf(&b, "- Tools mounted: %s\n", strings.Join(a.toolNames(), ", "))
	fmt.Fprintf(&b, "- Date: %s\n", time.Now().Format("2006-01-02"))
	return b.String()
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

// missingHandoverSections lists the required headings the answer lacks;
// matching ignores heading depth, case and surrounding spaces.
func missingHandoverSections(text string) []string {
	found := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if !strings.HasPrefix(l, "#") {
			continue
		}
		l = strings.TrimSpace(strings.TrimLeft(l, "#"))
		found[strings.ToLower(l)] = true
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
