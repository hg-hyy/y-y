package toolsurface

import (
	"slices"
	"strings"
	"testing"
)

// TestOrderCoversEveryToolOnce keeps the mount order and the group table in
// step: every tool of every group is placed exactly once, and no tool outside
// the table is placed.
func TestOrderCoversEveryToolOnce(t *testing.T) {
	var all []string
	for _, g := range All() {
		all = append(all, g.Tools...)
	}
	if len(all) != len(Names()) {
		t.Fatalf("table has %d tools, Names() has %d", len(all), len(Names()))
	}
	seen := map[string]int{}
	for _, name := range Names() {
		seen[name]++
	}
	for _, name := range all {
		if seen[name] != 1 {
			t.Errorf("%s is placed %d times in the order, want once", name, seen[name])
		}
		delete(seen, name)
	}
	for name := range seen {
		t.Errorf("%s is placed in the order but is in no group", name)
	}
	// The basic four are core tools.
	for _, name := range BasicNames() {
		if g, ok := GroupOfTool(name); !ok || g != "core" {
			t.Errorf("basic tool %s is in group %q, want core", name, g)
		}
	}
}

// TestGroupTable locks the table: the tool counts, the defaults and the
// requirements the settings page and the docs rely on.
func TestGroupTable(t *testing.T) {
	want := []struct {
		name      string
		tools     int
		defaultOn bool
		requires  string
	}{
		{"core", 15, true, ""},
		{"browser", 6, true, ""},
		{"desktop", 9, false, RequiresWindows},
		{"memory", 8, false, ""},
		{"remote", 2, false, ""},
		{"install", 2, false, ""},
		{"research", 2, false, ""},
		{"library", 4, false, ""},
		{"gateway", 1, false, RequiresMCP},
	}
	if len(All()) != len(want) {
		t.Fatalf("table has %d groups, want %d", len(All()), len(want))
	}
	for i, w := range want {
		g := All()[i]
		if g.Name != w.name || len(g.Tools) != w.tools || g.DefaultOn != w.defaultOn || g.Requires != w.requires {
			t.Errorf("group %d = %+v, want %s with %d tools, default %v, requires %q", i, g, w.name, w.tools, w.defaultOn, w.requires)
		}
		if g.Label == "" {
			t.Errorf("%s has no label", g.Name)
		}
		if g.Switchable() == (g.Name == "core" || g.Name == "gateway") {
			t.Errorf("%s.Switchable() = %v", g.Name, g.Switchable())
		}
	}
}

// TestEnabledStates checks the enabled list in the states the settings and
// the tests use: default, one group at a time, and full.
func TestEnabledStates(t *testing.T) {
	def := DefaultNames()
	wantDef := "read_file write_file edit_file bash open_artifact calculate rg search_chats fetch_url web_search browser_open browser_snapshot browser_screenshot browser_click browser_type browser_eval now ask_user bash_async task_status task_stop"
	if got := strings.Join(def, " "); got != wantDef {
		t.Fatalf("default surface = %s, want %s", got, wantDef)
	}
	if len(def) != 21 {
		t.Fatalf("default surface has %d tools, want 21", len(def))
	}
	// Default is platform independent: desktop is off everywhere.
	for _, o := range []Options{{Windows: true}, {Windows: false}} {
		if got := strings.Join(Enabled(o), " "); got != wantDef {
			t.Errorf("default on windows=%v = %s", o.Windows, got)
		}
	}
	// Only browser.
	o := Options{Browser: flag(true)}
	if got := strings.Join(Enabled(o), " "); !strings.HasPrefix(got, wantDef[:strings.Index(wantDef, " fetch_url")]) ||
		!strings.Contains(got, "browser_open") || strings.Contains(got, "desktop_") || strings.Contains(got, "memory_") {
		t.Errorf("browser-only surface = %s", got)
	}
	// Only desktop needs Windows.
	o = Options{Desktop: flag(true), Windows: true}
	if got := strings.Join(Enabled(o), " "); !strings.Contains(got, "desktop_screenshot") || !strings.Contains(got, "desktop_procs") {
		t.Errorf("desktop-only surface = %s", got)
	}
	if got := strings.Join(Enabled(Options{Desktop: flag(true)}), " "); strings.Contains(got, "desktop_") {
		t.Errorf("desktop tools on a platform without them: %s", got)
	}
	// tools.web=false drops only the two web tools of core.
	o = Options{Web: flag(false)}
	if got := strings.Join(Enabled(o), " "); strings.Contains(got, "fetch_url") || strings.Contains(got, "web_search") || !strings.Contains(got, "read_file") {
		t.Errorf("web off surface = %s", got)
	}
	// The gateway follows the MCP mount.
	if got := strings.Join(Enabled(Options{MCP: true}), " "); !strings.Contains(got, "request_tools") {
		t.Errorf("MCP mount without request_tools: %s", got)
	}
	if got := strings.Join(Enabled(Options{}), " "); strings.Contains(got, "request_tools") {
		t.Errorf("request_tools without MCP mount: %s", got)
	}
	// Full is every tool in the table.
	full := Names()
	if len(full) != 49 {
		t.Fatalf("full surface has %d tools, want 49", len(full))
	}
	if !slices.Equal(Enabled(Full()), full) {
		t.Errorf("Enabled(Full()) = %v, want Names() = %v", Enabled(Full()), full)
	}
	for _, name := range full {
		if g, ok := GroupOfTool(name); !ok {
			t.Errorf("%s is in no group", name)
		} else if g == "" {
			t.Errorf("%s has an empty group", name)
		}
	}
}

// TestGroupOfTool checks the lookups the settings page and tests use.
func TestGroupOfTool(t *testing.T) {
	cases := map[string]string{
		"read_file": "core", "fetch_url": "core", "bash_async": "core",
		"browser_eval": "browser", "desktop_procs": "desktop", "worklog_write": "memory",
		"ssh_file": "remote", "mcp_add": "install",
		"research": "research", "request_tools": "gateway",
	}
	for tool, want := range cases {
		if got, ok := GroupOfTool(tool); !ok || got != want {
			t.Errorf("GroupOfTool(%q) = %q, %v; want %q", tool, got, ok, want)
		}
	}
	if _, ok := GroupOfTool("nope"); ok {
		t.Error("GroupOfTool(nope) found a group")
	}
	if DefaultOn("memory") || !DefaultOn("core") || !DefaultOn("browser") || DefaultOn("gateway") || DefaultOn("nope") {
		t.Error("DefaultOn does not follow the table")
	}
}

// TestSchemaVersionTracksSurface is the tool schema's compatibility policy:
// the mounted surface hash and the schema version it is recorded under are a
// pair. Changing a tool's name, group or mount order changes the hash, which
// fails here until SchemaVersion is bumped and this canary is updated with
// the new pair; the eval fingerprint then names the new schema version, so an
// old baseline cannot judge the changed surface.
func TestSchemaVersionTracksSurface(t *testing.T) {
	const canaryVersion = 1
	const canaryHash = "a2a5e3a52e4dba39"
	hash := SurfaceHash()
	if hash != canaryHash {
		t.Fatalf("the tool surface hash is %s, the canary records %s: bump toolsurface.SchemaVersion and record the new (version, hash) pair in this test", hash, canaryHash)
	}
	if SchemaVersion != canaryVersion {
		t.Fatalf("toolsurface.SchemaVersion = %d, the canary records %d: record the new (version, hash) pair in this test", SchemaVersion, canaryVersion)
	}
}
