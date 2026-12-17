package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/memory"
)

// memoryCommand handles /memory: show the long-term memory of this chat,
// list a scope, forget one note or tidy a scope with one model call.
//
//	/memory [show]              status, counts and the first notes
//	/memory list [global|project]
//	/memory forget <name> [global|project]
//	/memory tidy [global|project]
func (a *app) memoryCommand(cmd string) {
	args := strings.Fields(commandArg(cmd, "/memory"))
	action := ""
	if len(args) > 0 {
		action = strings.ToLower(args[0])
		args = args[1:]
	}
	f := a.folderFor(a.cur)
	root, err := memoryRoot()
	if err != nil {
		a.notice(cmd, tr("Long-term memory is unavailable: ", "长期记忆不可用：")+err.Error())
		return
	}
	store := memory.New(root)
	switch action {
	case "", "show", "status":
		a.memoryShow(cmd, store, f)
	case "list", "ls":
		a.memoryList(cmd, store, f, firstArg(args))
	case "forget", "delete", "rm":
		if len(args) == 0 {
			a.notice(cmd, tr("Usage: /memory forget <name> [global|project]", "用法：/memory forget <名称> [global|project]"))
			return
		}
		a.memoryForget(cmd, store, f, args[0], firstArg(args[1:]))
	case "tidy", "tidy-up":
		a.memoryTidy(cmd, store, f, firstArg(args))
	default:
		a.notice(cmd, tr("Usage: /memory [list|forget|tidy] [global|project]", "用法：/memory [list|forget|tidy] [global|project]"))
	}
}

// firstArg returns the first field of args or "".
func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// memoryScopeFor resolves the scope of a /memory subcommand: an explicit
// argument picks the scope, otherwise project when the chat has a project
// folder and global otherwise.
func (a *app) memoryScopeFor(store *memory.Store, f folderInfo, arg string) (memory.Scope, string, string, error) {
	scope, err := memory.ParseScope(arg, f.project != "")
	if err != nil {
		return "", "", "", err
	}
	dir, err := store.Dir(scope, f.project)
	if err != nil {
		return "", "", "", err
	}
	return scope, dir, f.project, nil
}

// memoryShow prints the status of long-term memory and a few notes of each
// scope.
func (a *app) memoryShow(cmd string, store *memory.Store, f folderInfo) {
	var b strings.Builder
	if a.cfg.Memory.enabled() {
		b.WriteString(tr("Long-term memory: on", "长期记忆：开"))
	} else {
		b.WriteString(tr("Long-term memory: off (memory.enabled in config.json)", "长期记忆：关（config.json 中的 memory.enabled）"))
	}
	writeScope := func(scope memory.Scope) {
		project := ""
		if scope == memory.Project {
			if f.project == "" {
				return
			}
			project = f.project
		}
		dir, err := store.Dir(scope, project)
		if err != nil {
			return
		}
		idx, err := store.Index(scope, project)
		if err != nil {
			return
		}
		fmt.Fprintf(&b, "\n\n%s (%s): %d", scope, dir, idx.Total)
		for _, line := range idx.Lines {
			b.WriteString("\n" + line)
		}
		if idx.Shown < idx.Total {
			fmt.Fprintf(&b, "\nshowing %d of %d entries; use memory_search to find the rest", idx.Shown, idx.Total)
		}
	}
	writeScope(memory.Global)
	writeScope(memory.Project)
	b.WriteString("\n\n" + tr("Commands: /memory list [global|project], /memory forget <name> [global|project], /memory tidy [global|project]",
		"命令：/memory list [global|project]、/memory forget <名称> [global|project]、/memory tidy [global|project]"))
	a.notice(cmd, b.String())
}

// memoryList prints every note of one scope.
func (a *app) memoryList(cmd string, store *memory.Store, f folderInfo, scopeArg string) {
	scope, dir, project, err := a.memoryScopeFor(store, f, scopeArg)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	idx, err := store.Index(scope, project)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	if idx.Total == 0 {
		a.notice(cmd, fmt.Sprintf(tr("No %s memories yet (%s).", "%s 记忆为空（%s）。"), scope, dir))
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s): %d", scope, dir, idx.Total)
	for _, line := range idx.Lines {
		b.WriteString("\n" + line)
	}
	if idx.Shown < idx.Total {
		fmt.Fprintf(&b, "\nshowing %d of %d entries; use memory_search to find the rest", idx.Shown, idx.Total)
	}
	a.notice(cmd, b.String())
}

// memoryForget deletes one note from a scope.
func (a *app) memoryForget(cmd string, store *memory.Store, f folderInfo, name, scopeArg string) {
	scope, _, project, err := a.memoryScopeFor(store, f, scopeArg)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	if err := store.Delete(scope, project, name); err != nil {
		a.notice(cmd, err.Error())
		return
	}
	a.notice(cmd, fmt.Sprintf(tr("Forgot memory %q from the %s scope.", "已删除 %q（%s 作用域）。"), memory.NormalizeName(name), scope))
}

// tidyPrompt asks the model to merge and de-duplicate a scope's notes, and
// to answer with JSON only.
const tidyPrompt = `You tidy an AI assistant's long-term memory notes. Merge duplicates, merge notes about the same fact, drop notes that are obsolete or empty, and keep every fact that still matters. Keep the existing names when a note survives; keep each note about one fact. Never keep secrets, keys or passwords. Answer with a JSON array only, no prose: [{"name":"...","type":"user|feedback|project|reference","description":"one short line","content":"markdown body"}]`

// memoryTidy runs one model call over a scope's notes and replaces the
// scope with the merged, de-duplicated result. A failed call or an answer
// that is not a valid list leaves the scope as it was.
func (a *app) memoryTidy(cmd string, store *memory.Store, f folderInfo, scopeArg string) {
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before tidying memory.", "有任务正在进行：请等待完成或先停止，再整理记忆。"))
		return
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		a.notice(cmd, tr("Tidying memory asks the model, but no API key is set.", "整理记忆需要调用模型，但尚未设置 API 密钥。"))
		return
	}
	scope, _, project, err := a.memoryScopeFor(store, f, scopeArg)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	entries, err := store.List(scope, project)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	if len(entries) < 2 {
		a.notice(cmd, tr("Nothing to tidy: a scope needs at least two notes to merge.", "无需整理：至少需要两条记忆才能合并。"))
		return
	}
	var b strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&b, "### %s\nType: %s\nDescription: %s\n\n%s\n\n", e.Name, e.Type, e.Description, e.Content)
	}
	if b.Len() > 60000 {
		a.notice(cmd, tr("This scope is too large to tidy in one call; forget or shorten some notes first.", "该作用域太大，无法一次整理；请先删除或精简一些记忆。"))
		return
	}
	client := openai.NewClient(
		option.WithAPIKey(a.cfg.APIKey),
		option.WithBaseURL(a.cfg.BaseURL),
	)
	reply, err := chatText(context.Background(), client, a.cfg.Model, []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(tidyPrompt),
		openai.UserMessage(b.String()),
	})
	if err != nil {
		a.notice(cmd, tr("Could not tidy memory: ", "无法整理记忆：")+err.Error())
		return
	}
	merged, err := parseTidyReply(reply)
	if err != nil {
		a.notice(cmd, tr("The model's answer was not a usable note list, so memory was left as it was: ", "模型的回答不是可用的记忆列表，记忆保持原样：")+err.Error())
		return
	}
	n, err := store.Replace(scope, project, merged)
	if err != nil {
		a.notice(cmd, tr("Could not save the tidied memory: ", "无法保存整理后的记忆：")+err.Error())
		return
	}
	a.notice(cmd, fmt.Sprintf(tr("Tidied the %s memory: %d notes became %d.", "已整理 %s 记忆：%d 条合并为 %d 条。"), scope, len(entries), n))
}

// parseTidyReply reads the JSON array of notes the tidy prompt asks for,
// accepting a reply wrapped in a Markdown code fence.
func parseTidyReply(reply string) ([]memory.Entry, error) {
	text := strings.TrimSpace(reply)
	if i := strings.Index(text, "```"); i >= 0 {
		text = text[i+3:]
		text = strings.TrimPrefix(text, "json")
		if j := strings.Index(text, "```"); j >= 0 {
			text = text[:j]
		}
		text = strings.TrimSpace(text)
	}
	if start, end := strings.Index(text, "["), strings.LastIndex(text, "]"); start >= 0 && end > start {
		text = text[start : end+1]
	}
	var out []memory.Entry
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the list is empty")
	}
	for i := range out {
		if memory.NormalizeName(out[i].Name) == "" {
			out[i].Name = fmt.Sprintf("note-%d", i+1)
		}
	}
	return out, nil
}

// memoryDirPath is where a scope lives, for /doctor and the settings page.
func memoryDirPath(store *memory.Store, scope memory.Scope, project string) string {
	if dir, err := store.Dir(scope, project); err == nil {
		return dir
	}
	return filepath.Join(store.Root, string(scope))
}
