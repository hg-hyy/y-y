package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/memory"
)

// The memory tools: the model reads, searches, lists, writes and deletes
// long-term notes in the global and project scopes. Only mounted when
// memory is enabled and the chat is not in plan mode (plan mounts the
// read-only three) or in unsafe / tools-minimal mode (which mount none).

type memoryReadInput struct {
	Scope string `json:"scope,omitempty"`
	Name  string `json:"name"`
}

type memoryWriteInput struct {
	Scope       string `json:"scope,omitempty"`
	Name        string `json:"name"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description"`
	Content     string `json:"content"`
	Source      string `json:"source,omitempty"`
}

type memorySearchInput struct {
	Scope string `json:"scope,omitempty"`
	Query string `json:"query"`
}

type memoryListInput struct {
	Scope string `json:"scope,omitempty"`
}

type memoryDeleteInput struct {
	Scope string `json:"scope,omitempty"`
	Name  string `json:"name"`
}

// memoryTools are the five memory tools for a normal chat.
func (a *app) memoryTools() []tool.Tool {
	return append(a.memoryReadTools(),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "memory_write",
			Description: "Create or update a long-term memory note (type: user, feedback, project or reference). Scope defaults to the project; use global only for facts that apply to every project. source defaults to assistant; use tool for a note distilled from a tool result; a note the person stated (source: user) cannot be overwritten by a model write. Numbers, paths, ports, error codes and version numbers in the note must appear in this chat's user messages or tool results.",
		}, func(ctx context.Context, in memoryWriteInput) (string, error) {
			store, scope, project, err := a.memoryTarget(ctx, in.Scope)
			if err != nil {
				return toolText("", err)
			}
			source, err := memory.NormalizeWriteSource(in.Source)
			if err != nil {
				return toolText("", err)
			}
			if err := memory.VerifyProvenance(in.Description+"\n"+in.Content, a.memorySourceFor(ctx)); err != nil {
				return toolText("", err)
			}
			e, err := store.Write(scope, project, memory.Entry{
				Name: in.Name, Type: in.Type, Description: in.Description, Content: in.Content, Source: source,
			})
			if err != nil {
				return toolText("", err)
			}
			dir, _ := store.Dir(scope, project)
			a.toastMemory(fmt.Sprintf(tr("Remembered (%s): %s", "已记住（%s）：%s"), scope, oneLineText(e.Description, 80)))
			return fmt.Sprintf("Saved memory %q in the %s scope (source: %s): %s", e.Name, scope, e.Source, filepath.Join(dir, e.Name+".md")), nil
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "memory_delete",
			Description: "Delete a long-term memory note by name. Scope defaults to the project.",
		}, func(ctx context.Context, in memoryDeleteInput) (string, error) {
			store, scope, project, err := a.memoryTarget(ctx, in.Scope)
			if err != nil {
				return toolText("", err)
			}
			if err := store.Delete(scope, project, in.Name); err != nil {
				return toolText("", err)
			}
			a.toastMemory(tr("Forgot memory: ", "已忘记记忆：") + memory.NormalizeName(in.Name))
			return fmt.Sprintf("Deleted memory %q from the %s scope.", memory.NormalizeName(in.Name), scope), nil
		})),
	)
}

// memoryReadTools are the read-only memory tools: mounted in plan mode too.
func (a *app) memoryReadTools() []tool.Tool {
	return []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "memory_read",
			Description: "Read one long-term memory note by name (without .md). Scope defaults to the project.",
		}, func(ctx context.Context, in memoryReadInput) (string, error) {
			store, scope, project, err := a.memoryTarget(ctx, in.Scope)
			if err != nil {
				return toolText("", err)
			}
			e, err := store.Read(scope, project, in.Name)
			if err != nil {
				return toolText("", err)
			}
			a.noteMemoryUsed(ctx, e.Name)
			return fmt.Sprintf("# %s\nType: %s\nDescription: %s\nUpdated: %s\n\n%s", e.Name, e.Type, e.Description, e.Updated, e.Content), nil
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "memory_search",
			Description: "Search long-term memory notes by text (case-insensitive) across name, description and content. Scope defaults to the project.",
		}, func(ctx context.Context, in memorySearchInput) (string, error) {
			store, scope, project, err := a.memoryTarget(ctx, in.Scope)
			if err != nil {
				return toolText("", err)
			}
			hits, err := store.Search(scope, project, in.Query)
			if err != nil {
				return toolText("", err)
			}
			if len(hits) == 0 {
				return fmt.Sprintf("No memories in the %s scope match %q.", scope, in.Query), nil
			}
			names := make([]string, 0, len(hits))
			for _, h := range hits {
				names = append(names, h.Name)
			}
			a.noteMemoryUsed(ctx, names...)
			var b strings.Builder
			fmt.Fprintf(&b, "%d memories in the %s scope match %q:", len(hits), scope, in.Query)
			for _, h := range hits {
				fmt.Fprintf(&b, "\n- %s [%s]: %s", h.Name, h.Type, h.Description)
				if h.Snippet != "" {
					fmt.Fprintf(&b, "\n  %s", h.Snippet)
				}
			}
			return b.String(), nil
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "memory_list",
			Description: "List the long-term memory notes of a scope (name, type, description, updated date). Scope defaults to the project.",
		}, func(ctx context.Context, in memoryListInput) (string, error) {
			store, scope, project, err := a.memoryTarget(ctx, in.Scope)
			if err != nil {
				return toolText("", err)
			}
			idx, err := store.Index(scope, project)
			if err != nil {
				return toolText("", err)
			}
			if idx.Total == 0 {
				return fmt.Sprintf("No memories in the %s scope yet.", scope), nil
			}
			lines := append([]string(nil), idx.Lines...)
			if idx.Shown < idx.Total {
				lines = append(lines, fmt.Sprintf("showing %d of %d entries; use memory_search to find the rest", idx.Shown, idx.Total))
			}
			return fmt.Sprintf("%d memories in the %s scope:\n%s", idx.Total, scope, strings.Join(lines, "\n")), nil
		})),
	}
}

// memoryTarget resolves the store, scope and project folder of a memory tool
// call. Memory is unavailable in an untrusted folder, outside a chat run, or
// when the config turned it off.
func (a *app) memoryTarget(ctx context.Context, scopeArg string) (*memory.Store, memory.Scope, string, error) {
	if !a.cfgCopy().memoryOn() {
		return nil, "", "", errors.New("long-term memory is turned off in the settings (tools.memory)")
	}
	rc := runFrom(ctx)
	if rc == nil {
		return nil, "", "", errors.New("memory is only available during a chat run")
	}
	if !rc.trusted {
		return nil, "", "", errors.New("this folder is not trusted, so memory is unavailable here; trust the folder first")
	}
	root, err := memoryRoot()
	if err != nil {
		return nil, "", "", err
	}
	scope, err := memory.ParseScope(scopeArg, rc.project != "")
	if err != nil {
		return nil, "", "", err
	}
	return memory.New(root), scope, rc.project, nil
}
