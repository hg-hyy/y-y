package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"yy/internal/toolsurface"
)

var (
	readmeBacktickRe = regexp.MustCompile("`([^`]+)`")
	readmeGroupRe    = regexp.MustCompile(`tools\.([a-z_]+)`)
	readmeBasicRe    = regexp.MustCompile(`只挂基础工具（([^）]+)）`)
)

type readmeToolRow struct {
	head  string
	tools []string
}

// readmeToolTableRows parses the "### 工具一览" markdown table in README.md:
// each row's first cell and the backticked tool names in its second cell.
func readmeToolTableRows(t *testing.T, root string) []readmeToolRow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	var rows []readmeToolRow
	inSection := false
	for _, line := range strings.Split(string(data), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "### 工具一览") {
			inSection = true
			continue
		}
		if !inSection {
			continue
		}
		if strings.HasPrefix(trim, "## ") || strings.HasPrefix(trim, "### ") {
			break
		}
		if !strings.HasPrefix(trim, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(trim, "|"), "|")
		if len(cells) < 2 {
			continue
		}
		head := strings.TrimSpace(cells[0])
		if head == "组（开关）" || strings.HasPrefix(head, "---") {
			continue
		}
		var tools []string
		for _, m := range readmeBacktickRe.FindAllStringSubmatch(cells[1], -1) {
			tools = append(tools, m[1])
		}
		rows = append(rows, readmeToolRow{head: head, tools: tools})
	}
	return rows
}

// readmeRowGroup maps a README row head to its toolsurface group name; ""
// means the row is a dynamic provider (the skills provider), not a group.
func readmeRowGroup(head string) string {
	if m := readmeGroupRe.FindStringSubmatch(head); m != nil {
		return m[1]
	}
	if strings.Contains(head, "核心") {
		return "core"
	}
	if strings.Contains(head, "MCP 网关") {
		return "gateway"
	}
	return ""
}

func sameToolSet(a, b []string) bool {
	as := append([]string(nil), a...)
	bs := append([]string(nil), b...)
	sort.Strings(as)
	sort.Strings(bs)
	return strings.Join(as, " ") == strings.Join(bs, " ")
}

// TestReadmeToolTableMatchesSurface is the GAP-15 gate: the README tool table
// must list exactly the tools each toolsurface group declares (sets, not
// order), every group must have a row, and the basic-tools line must match
// toolsurface.BasicNames. Adding, renaming or removing a tool in the registry
// without updating README.md fails here instead of drifting silently.
func TestReadmeToolTableMatchesSurface(t *testing.T) {
	root := repoRoot(t)
	rows := readmeToolTableRows(t, root)
	if len(rows) == 0 {
		t.Fatal("README.md: no rows found under ### 工具一览")
	}
	groups := make(map[string]toolsurface.Group)
	for _, g := range toolsurface.All() {
		groups[g.Name] = g
	}
	seen := make(map[string]bool)
	for _, r := range rows {
		group := readmeRowGroup(r.head)
		if group == "" {
			if len(r.tools) == 0 {
				t.Errorf("README row %q lists no tools", r.head)
			}
			continue // dynamic provider row (skills provider)
		}
		g, ok := groups[group]
		if !ok {
			t.Errorf("README tool table row %q names group %q, which toolsurface does not define", r.head, group)
			continue
		}
		if seen[group] {
			t.Errorf("README tool table lists group %q more than once", group)
			continue
		}
		seen[group] = true
		if !sameToolSet(r.tools, g.Tools) {
			t.Errorf("README row %q lists %v, toolsurface group %q declares %v", r.head, r.tools, group, g.Tools)
		}
	}
	for name := range groups {
		if !seen[name] {
			t.Errorf("toolsurface group %q has no row in the README tool table", name)
		}
	}

	// The basic-tools line (/tools off and unsafe) must match the registry too.
	data, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	m := readmeBasicRe.FindStringSubmatch(string(data))
	if m == nil {
		t.Fatal("README.md: basic-tools line (只挂基础工具（...）) not found")
	}
	var basic []string
	for _, b := range readmeBacktickRe.FindAllStringSubmatch(m[1], -1) {
		basic = append(basic, b[1])
	}
	if !sameToolSet(basic, toolsurface.BasicNames()) {
		t.Errorf("README basic tools = %v, toolsurface.BasicNames() = %v", basic, toolsurface.BasicNames())
	}
}
