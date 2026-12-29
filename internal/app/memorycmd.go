package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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
//	/memory worklog [YYYY-MM-DD]   work-log counts, recent days or one day
//	/memory retire [days] [global|project]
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
	case "worklog", "log":
		a.memoryWorklog(cmd, store, firstArg(args))
	case "retire", "archive":
		a.memoryRetire(cmd, store, f, args)
	case "versions", "history":
		if len(args) == 0 {
			a.notice(cmd, tr("Usage: /memory versions <name> [global|project]", "用法：/memory versions <名称> [global|project]"))
			return
		}
		a.memoryVersions(cmd, store, f, args[0], firstArg(args[1:]))
	default:
		a.notice(cmd, tr("Usage: /memory [list|forget|tidy|worklog|retire|versions] [global|project]", "用法：/memory [list|forget|tidy|worklog|retire|versions] [global|project]"))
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
	if a.cfg.memoryOn() {
		b.WriteString(tr("Long-term memory: on", "长期记忆：开"))
	} else {
		b.WriteString(tr("Long-term memory: off (tools.memory in config.json)", "长期记忆：关（config.json 中的 tools.memory）"))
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
		fmt.Fprintf(&b, "\n\n%s (%s): %d notes, %s", scope, dir, idx.Total, memoryIndexUsage(idx))
		for _, line := range idx.Lines {
			b.WriteString("\n" + line)
		}
		if idx.Shown < idx.Total {
			fmt.Fprintf(&b, "\nshowing %d of %d entries; use memory_search to find the rest", idx.Shown, idx.Total)
		}
	}
	writeScope(memory.Global)
	writeScope(memory.Project)
	if days, bytes := store.WorklogCounts(); days > 0 {
		fmt.Fprintf(&b, "\n\n%s: %d days, %d bytes in %s", tr("Work log", "工作日志"), days, bytes, store.WorklogDir())
	}
	if n := memory.RejectedWrites(); n > 0 {
		fmt.Fprintf(&b, "\n\n%s: %d", tr("Refused memory writes this session (a model write over a note the person stated)", "本次会话被拒绝的记忆写入（模型写入试图覆盖用户陈述的记忆）"), n)
	}
	b.WriteString("\n\n" + tr("Commands: /remember <text> [global|project], /memory list [global|project], /memory forget <name> [global|project], /memory tidy [global|project], /memory worklog [YYYY-MM-DD], /memory retire [days] [global|project], /memory versions <name> [global|project]",
		"命令：/remember <内容> [global|project]、/memory list [global|project]、/memory forget <名称> [global|project]、/memory tidy [global|project]、/memory worklog [YYYY-MM-DD]、/memory retire [天数] [global|project]、/memory versions <名称> [global|project]"))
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
	scope, dir, project, err := a.memoryScopeFor(store, f, scopeArg)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	if a.memoryTidyScopes.busy(dir) {
		a.notice(cmd, tr("A memory tidy is rewriting this scope: wait for it to finish before forgetting a note.", "正在整理该作用域的记忆：请等待完成后再删除记忆。"))
		return
	}
	if err := store.Delete(scope, project, name); err != nil {
		a.notice(cmd, err.Error())
		return
	}
	a.notice(cmd, fmt.Sprintf(tr("Forgot memory %q from the %s scope.", "已删除 %q（%s 作用域）。"), memory.NormalizeName(name), scope))
}

// tidyPrompt asks the model to merge and de-duplicate a scope's notes, and
// to answer with JSON only. Only model-written notes are sent: notes the
// person stated (source: user) and notes distilled from tool results are
// never merged.
const tidyPrompt = `You tidy an AI assistant's long-term memory notes. Merge duplicates, merge notes about the same fact, drop notes that are obsolete or empty, and keep every fact that still matters. Keep the existing names when a note survives; keep each note about one fact. Do not invent numbers, paths, ports, error codes or version numbers that the notes do not state. Never keep secrets, keys or passwords. Answer with a JSON array only, no prose: [{"name":"...","type":"user|feedback|project|reference","description":"one short line","content":"markdown body"}]`

// memoryTidyTimeout bounds the one model call /memory tidy makes, so a
// stalled endpoint gives the pending guard back instead of holding it
// forever. It is a variable so a test can shorten it.
var memoryTidyTimeout = 2 * time.Minute

// memoryTidy runs one model call over a scope's notes and replaces the
// scope with the merged, de-duplicated result. A failed call, an answer
// that is not a valid list or a merged note whose hard literals are not in
// the original notes leaves the scope as it was.
//
// The model call runs in the background: it can stream for a long time, and
// doing it on the window's thread froze yy until the model answered. The
// exchange starts with a "tidying" notice whose text becomes the result when
// the call returns.
func (a *app) memoryTidy(cmd string, store *memory.Store, f folderInfo, scopeArg string) {
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before tidying memory.", "有任务正在进行：请等待完成或先停止，再整理记忆。"))
		return
	}
	c := a.cur
	if c != nil && c.memoryTidyPending.Load() {
		a.notice(cmd, tr("A memory tidy is running already: wait for it to finish.", "已在整理记忆：请等待完成。"))
		return
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		a.notice(cmd, tr("Tidying memory asks the model, but no API key is set.", "整理记忆需要调用模型，但尚未设置 API 密钥。"))
		return
	}
	scope, dir, project, err := a.memoryScopeFor(store, f, scopeArg)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	if a.memoryTidyScopes.busy(dir) {
		a.notice(cmd, tr("A memory tidy is running already on this scope: wait for it to finish.", "该作用域已在整理记忆：请等待完成。"))
		return
	}
	entries, err := store.List(scope, project)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	// A tidy is a model write: only model-written notes take part. Notes the
	// person stated and notes distilled from tool results stay as they are.
	var candidates []memory.Entry
	for _, e := range entries {
		if e.Source == memory.SourceAssistant {
			candidates = append(candidates, e)
		}
	}
	if len(candidates) < 2 {
		a.notice(cmd, tr("Nothing to tidy: a scope needs at least two model-written notes to merge (notes the person stated are never merged).",
			"无需整理：至少需要两条模型写入的记忆才能合并（用户陈述的记忆不会被合并）。"))
		return
	}
	var b strings.Builder
	for _, e := range candidates {
		fmt.Fprintf(&b, "### %s\nType: %s\nDescription: %s\n\n%s\n\n", e.Name, e.Type, e.Description, e.Content)
	}
	if b.Len() > 60000 {
		a.notice(cmd, tr("This scope is too large to tidy in one call; forget or shorten some notes first.", "该作用域太大，无法一次整理；请先删除或精简一些记忆。"))
		return
	}
	if !a.memoryTidyScopes.tryBegin(dir) {
		a.notice(cmd, tr("A memory tidy is running already on this scope: wait for it to finish.", "该作用域已在整理记忆：请等待完成。"))
		return
	}
	if c != nil && !c.memoryTidyPending.CompareAndSwap(false, true) {
		a.memoryTidyScopes.end(dir)
		a.notice(cmd, tr("A memory tidy is running already: wait for it to finish.", "已在整理记忆：请等待完成。"))
		return
	}
	source := b.String()
	cfg := a.cfg
	client := openai.NewClient(
		option.WithAPIKey(cfg.APIKey),
		option.WithBaseURL(cfg.BaseURL),
	)
	pending := a.notice(cmd, tr("Tidying the memory…", "正在整理记忆…"))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), memoryTidyTimeout)
		defer cancel()
		reply, err := chatText(ctx, client, cfg.Model, []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(tidyPrompt),
			openai.UserMessage(source),
		})
		notice := memoryTidyResult(store, scope, project, len(entries), source, reply, err, ctx.Err() == context.DeadlineExceeded)
		a.post(func() {
			if c != nil {
				c.memoryTidyPending.Store(false)
			}
			a.memoryTidyScopes.end(dir)
			pending.text.Set(notice)
		})
	}()
}

// memoryTidyResult checks the model's answer and writes the merged notes to
// the scope, returning the notice to show. It touches no window state, so it
// runs in the background call's goroutine.
func memoryTidyResult(store *memory.Store, scope memory.Scope, project string, before int, source, reply string, callErr error, timedOut bool) string {
	if callErr != nil {
		if timedOut {
			return tr("Could not tidy memory: the model call timed out and was stopped, so memory was left as it was.",
				"无法整理记忆：模型调用超时已停止，记忆保持原样。")
		}
		return tr("Could not tidy memory: ", "无法整理记忆：") + callErr.Error()
	}
	merged, err := parseTidyReply(reply)
	if err != nil {
		return tr("The model's answer was not a usable note list, so memory was left as it was: ", "模型的回答不是可用的记忆列表，记忆保持原样：") + err.Error()
	}
	for _, m := range merged {
		if err := memory.VerifyProvenance(m.Description+"\n"+m.Content, source); err != nil {
			return tr("The merged notes did not check out, so memory was left as it was: ", "合并后的记忆未通过校验，记忆保持原样：") + err.Error()
		}
	}
	n, err := store.Replace(scope, project, merged)
	if err != nil {
		return tr("Could not save the tidied memory: ", "无法保存整理后的记忆：") + err.Error()
	}
	return fmt.Sprintf(tr("Tidied the %s memory: %d notes became %d.", "已整理 %s 记忆：%d 条合并为 %d 条。"), scope, before, n)
}

// memoryVersions lists the archived versions of a note: every overwrite and
// delete leaves the old file under _archive/versions, linked by supersedes.
func (a *app) memoryVersions(cmd string, store *memory.Store, f folderInfo, name, scopeArg string) {
	scope, dir, project, err := a.memoryScopeFor(store, f, scopeArg)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	versions, err := store.Versions(scope, project, name)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	if len(versions) == 0 {
		a.notice(cmd, fmt.Sprintf(tr("No archived versions of %q in the %s scope.", "%s 作用域中没有 %q 的归档版本。"), memory.NormalizeName(name), scope))
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s): %d", memory.NormalizeName(name), scope, len(versions))
	for _, v := range versions {
		b.WriteString("\n- " + v)
	}
	b.WriteString("\n" + tr("Older versions are under ", "旧版本位于 ") + filepath.Join(dir, "_archive", "versions") + tr("; a note's supersedes line links the version it replaced.", "；每条记忆的 supersedes 行指向它替换的那一版。"))
	a.notice(cmd, b.String())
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

// memoryWorklog shows the work-log counts and recent days, or one day's file.
func (a *app) memoryWorklog(cmd string, store *memory.Store, day string) {
	if day != "" {
		text, err := store.ReadWorklog(day)
		if err != nil {
			a.notice(cmd, err.Error())
			return
		}
		a.notice(cmd, text)
		return
	}
	days, bytes := store.WorklogCounts()
	list, _ := store.WorklogDays()
	var b strings.Builder
	fmt.Fprintf(&b, tr("Work log: %d days, %d bytes in %s", "工作日志：%d 天，%d 字节，位于 %s"), days, bytes, store.WorklogDir())
	for i, d := range list {
		if i >= 7 {
			break
		}
		b.WriteString("\n- " + d)
	}
	b.WriteString("\n" + tr("Usage: /memory worklog <YYYY-MM-DD>", "用法：/memory worklog <YYYY-MM-DD>"))
	a.notice(cmd, b.String())
}

// memoryRetire archives notes not updated for days days (default 90) into
// the scope's _archive folder, so they leave the index and the prompt.
func (a *app) memoryRetire(cmd string, store *memory.Store, f folderInfo, args []string) {
	days := 90
	scopeArg := ""
	for _, arg := range args {
		if n, err := strconv.Atoi(arg); err == nil && n > 0 {
			days = n
			continue
		}
		scopeArg = arg
	}
	before := time.Now().AddDate(0, 0, -days)
	var scopes []memory.Scope
	switch strings.ToLower(strings.TrimSpace(scopeArg)) {
	case "global":
		scopes = []memory.Scope{memory.Global}
	case "project":
		if f.project == "" {
			a.notice(cmd, tr("This chat has no project folder.", "该聊天没有项目文件夹。"))
			return
		}
		scopes = []memory.Scope{memory.Project}
	case "":
		scopes = []memory.Scope{memory.Global}
		if f.project != "" {
			scopes = append(scopes, memory.Project)
		}
	default:
		a.notice(cmd, fmt.Sprintf(tr("Unknown scope %q: use global or project.", "未知作用域 %q：请用 global 或 project。"), scopeArg))
		return
	}
	total := 0
	for _, sc := range scopes {
		project := ""
		if sc == memory.Project {
			project = f.project
		}
		moved, err := store.Retire(sc, project, before)
		if err != nil {
			a.notice(cmd, err.Error())
			return
		}
		total += len(moved)
	}
	if total == 0 {
		a.notice(cmd, fmt.Sprintf(tr("Nothing to retire: no note in that scope is older than %d days.", "无需归档：该作用域没有超过 %d 天未更新的记忆。"), days))
		return
	}
	a.notice(cmd, fmt.Sprintf(tr("Archived %d note(s) older than %d days to _archive; they leave the index and the prompt.", "已归档 %d 条超过 %d 天未更新的记忆到 _archive，它们不再进入索引与提示词。"), total, days))
}

// memoryDirPath is where a scope lives, for /doctor and the settings page.
func memoryDirPath(store *memory.Store, scope memory.Scope, project string) string {
	if dir, err := store.Dir(scope, project); err == nil {
		return dir
	}
	return filepath.Join(store.Root, string(scope))
}
