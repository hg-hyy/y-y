// The library tools: library_add, library_search, library_open and
// library_index. The store itself lives in internal/library; these handlers
// bind it to the turn's workspace, the sandbox and the network rules.
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/guard"
	"yy/internal/library"
	"yy/internal/sandbox"
	"yy/internal/tools"
)

func (a *app) libraryTools() []tool.Tool {
	return []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "library_add",
			Description: "Store a URL (optional same-host crawl) or a workspace file in .yy/library, deduplicated; returns lib:<id>.",
		}, func(ctx context.Context, in tools.LibraryAddInput) (string, error) {
			return toolText(a.libraryAdd(ctx, in))
		})),
		functool.MustNew(functool.Config{
			Name:        "library_search",
			Description: "Search library items by words and tags; returns ids, titles and snippets.",
		}, func(ctx context.Context, in tools.LibrarySearchInput) (string, error) {
			return toolText(a.librarySearch(ctx, in))
		}),
		functool.MustNew(functool.Config{
			Name:        "library_open",
			Description: "Read a library item by id, with line numbers for lib:<id> #L12-L20 citations.",
		}, func(ctx context.Context, in tools.LibraryOpenInput) (string, error) {
			return toolText(a.libraryOpen(ctx, in))
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "library_index",
			Description: "Rebuild the library index from items/*.md and report the item count.",
		}, func(ctx context.Context, _ struct{}) (string, error) {
			return toolText(a.libraryIndex(ctx))
		})),
	}
}

// libraryStore opens the chat workspace's library. A writer call also checks
// the index path against the sandbox, so a workspace that resolves into yy's
// own data folder is refused like any other protected write.
func (a *app) libraryStore(ctx context.Context, write bool) (*library.Store, error) {
	ws := a.workspace(ctx)
	if err := ws.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(ws.Root) == "" {
		return nil, fmt.Errorf("this chat has no workspace folder for a library")
	}
	store := library.Open(ws.Root)
	if write {
		g := sandbox.Guard{Mode: ws.Sandbox, Root: ws.Root}
		if _, err := g.CheckWrite(store.IndexPath()); err != nil {
			return nil, err
		}
	}
	return store, nil
}

// libraryAdd stores one URL (crawling within the same host when depth is set)
// or one workspace file.
func (a *app) libraryAdd(ctx context.Context, in tools.LibraryAddInput) (string, error) {
	rawURL, rel := strings.TrimSpace(in.URL), strings.TrimSpace(in.Path)
	if (rawURL == "") == (rel == "") {
		return "", fmt.Errorf("give exactly one of url or path")
	}
	if rawURL != "" {
		store, err := a.libraryStore(ctx, true)
		if err != nil {
			return "", err
		}
		res, err := store.AddURL(ctx, rawURL, library.AddOptions{
			Tags: in.Tags, Summary: in.Summary,
			Depth: in.Depth, MaxPages: in.MaxPages,
			AllowHost: allowLibraryHost,
		})
		if err != nil {
			return "", err
		}
		return formatAdd(res), nil
	}

	store, err := a.libraryStore(ctx, true)
	if err != nil {
		return "", err
	}
	ws := a.workspace(ctx)
	g := sandbox.Guard{Mode: ws.Sandbox, Root: ws.Root}
	abs, err := g.CheckRead(rel)
	if err != nil {
		return "", fmt.Errorf("read refused: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("could not open %s: %v", rel, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a folder; give one file", rel)
	}
	if info.Size() > library.DefaultMaxBytes {
		return "", fmt.Errorf("%s is %d KB, over the %d KB a library item may hold", rel, info.Size()/1024, library.DefaultMaxBytes/1024)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("could not read %s: %v", rel, err)
	}
	it, added, err := store.AddFile(filepath.ToSlash(rel), data, library.AddOptions{
		Tags: in.Tags, Summary: in.Summary,
	})
	if err != nil {
		return "", err
	}
	state := "added"
	if !added {
		state = "already in the library as"
	}
	return fmt.Sprintf("%s lib:%s · %s · %d lines", state, it.Short(), it.Title, it.Lines), nil
}

// formatAdd sums a crawl result for the model: every stored page with its
// citation id, then the pages that could not be read.
func formatAdd(res *library.AddResult) string {
	var b strings.Builder
	fresh := 0
	for _, a := range res.Added {
		if a.New {
			fresh++
		}
	}
	fmt.Fprintf(&b, "fetched %d page(s), %d new item(s)\n", res.Pages, fresh)
	for _, a := range res.Added {
		tag := "already stored"
		if a.New {
			tag = "added"
		}
		fmt.Fprintf(&b, "- %s lib:%s · %s · %d lines · %s\n", tag, a.Item.Short(), a.Item.Title, a.Item.Lines, a.Item.Origin)
	}
	for i, s := range res.Skipped {
		if i == 5 {
			fmt.Fprintf(&b, "- …and %d more skipped\n", len(res.Skipped)-i)
			break
		}
		fmt.Fprintf(&b, "- skipped %s\n", s)
	}
	return strings.TrimRight(b.String(), "\n")
}

// allowLibraryHost applies the signed network rules to a library fetch, the
// same way fetch_url does; a host that is not explicitly allowed by a rule
// passes, and a rule that asks or denies refuses the fetch outright (a crawl
// runs unattended, so it never guesses).
func allowLibraryHost(host string) error {
	verdict, id, ok := guard.DecideHost(host)
	if ok && verdict != "allow" {
		return fmt.Errorf("host %s is blocked by network rule %s (%s)", host, id, verdict)
	}
	return nil
}

func (a *app) librarySearch(ctx context.Context, in tools.LibrarySearchInput) (string, error) {
	store, err := a.libraryStore(ctx, false)
	if err != nil {
		return "", err
	}
	hits, err := store.Search(in.Query, in.Tags, in.Limit)
	if err != nil {
		return "", err
	}
	if len(hits) == 0 {
		items, _ := store.Load()
		if len(items) == 0 {
			return "The library is empty. Add a page or a file with library_add first.", nil
		}
		return fmt.Sprintf("No library item matches. The library has %d item(s); search with no words to list them.", len(items)), nil
	}
	var b strings.Builder
	for _, h := range hits {
		tags := ""
		if len(h.Item.Tags) > 0 {
			tags = " · " + strings.Join(h.Item.Tags, ", ")
		}
		fmt.Fprintf(&b, "lib:%s · %s · %d lines%s\n", h.Item.Short(), h.Item.Title, h.Item.Lines, tags)
		if h.Snippet != "" {
			fmt.Fprintf(&b, "  %s\n", h.Snippet)
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func (a *app) libraryOpen(ctx context.Context, in tools.LibraryOpenInput) (string, error) {
	store, err := a.libraryStore(ctx, false)
	if err != nil {
		return "", err
	}
	it, lines, err := store.ItemText(in.ID)
	if err != nil {
		return "", err
	}
	from := in.From
	if from <= 0 {
		from = 1
	}
	if from > len(lines) {
		return "", fmt.Errorf("item lib:%s has %d lines; from=%d is past the end", it.Short(), len(lines), from)
	}
	n := in.Lines
	if n <= 0 {
		n = 120
	}
	if n > 400 {
		n = 400
	}
	to := from + n - 1
	if to > len(lines) {
		to = len(lines)
	}
	header := fmt.Sprintf("lib:%s · %s · %d lines", it.Short(), it.Title, len(lines))
	if it.Origin != "" {
		header += " · " + it.Origin
	}
	if len(it.Tags) > 0 {
		header += " · tags: " + strings.Join(it.Tags, ", ")
	}
	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, "%4d: %s\n", i, clipLine(lines[i-1], 500))
	}
	if to < len(lines) {
		fmt.Fprintf(&b, "…(%d more line(s); call library_open with from=%d)\n", len(lines)-to, to+1)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func clipLine(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

func (a *app) libraryIndex(ctx context.Context) (string, error) {
	store, err := a.libraryStore(ctx, true)
	if err != nil {
		return "", err
	}
	items, err := store.Rebuild()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Library index rebuilt: %d item(s) in .yy/library (index.jsonl, INDEX.md).", len(items)), nil
}
