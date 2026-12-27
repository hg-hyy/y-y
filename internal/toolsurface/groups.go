// Package toolsurface is the single source of truth for the tools yy offers
// the model: the groups they are switched in, which groups are on by default,
// what a group needs to exist, and the order the tools are mounted and named
// in the instructions. The mounted tools, the prompt's tool line, the settings
// switches and the docs facts all read this table instead of keeping their
// own lists.
//
// The package is a leaf: it imports nothing, so every layer can read it
// without a cycle.
package toolsurface

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// SchemaVersion is the version of the tool surface's schema: the mounted
// tool names, their groups and their input schemas. Bump it whenever the
// surface changes, so the eval fingerprint and the recorded baselines name
// the new schema version and an old baseline cannot judge a changed surface.
// TestSchemaVersionTracksSurface fails until the version and its canary hash
// are updated together.
const SchemaVersion = 1

// The requirements a group may declare in Group.Requires.
const (
	// RequiresWindows marks a group whose tools exist only on Windows (the
	// desktop tools).
	RequiresWindows = "windows"
	// RequiresMCP marks the gateway tool (request_tools), which is mounted
	// only while MCP servers are configured and their tools mounted.
	RequiresMCP = "mcp"
)

// Group is one named set of tools: the unit the config switches and the
// settings page show.
type Group struct {
	// Name is the group's name in the table and in the config, as
	// tools.<name>.
	Name string
	// Label is the group's English label; the settings page translates it.
	Label string
	// Tools are the group's tools, in the order they are listed.
	Tools []string
	// DefaultOn is whether the group is on when the config leaves it unset.
	DefaultOn bool
	// Requires is what the group needs to exist: "" for none, RequiresWindows
	// or RequiresMCP.
	Requires string
}

// Switchable reports whether the group has a switch of its own in the
// settings and in tools.<name>: core is always on, and gateway follows the
// MCP mount.
func (g Group) Switchable() bool {
	return g.Name != "core" && g.Name != "gateway"
}

// groups are the tool groups, in the order the settings page and the docs
// list them. core and browser are on unless the config turns them off;
// gateway follows the MCP mount; the rest are off unless the config turns them on.
var groups = []Group{
	{Name: "core", Label: "Core", DefaultOn: true, Tools: []string{
		"read_file", "write_file", "edit_file", "bash", "open_artifact", "calculate", "rg",
		"search_chats", "fetch_url", "web_search", "now", "ask_user", "bash_async", "task_status", "task_stop",
	}},
	{Name: "browser", Label: "Browser", DefaultOn: true, Tools: []string{
		"browser_open", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_eval",
	}},
	{Name: "desktop", Label: "Desktop", Requires: RequiresWindows, Tools: []string{
		"desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse", "desktop_keyboard",
		"desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs",
	}},
	{Name: "memory", Label: "Memory", Tools: []string{
		"memory_read", "memory_search", "memory_list", "memory_write", "memory_delete",
		"worklog_search", "worklog_read", "worklog_write",
	}},
	{Name: "remote", Label: "Remote (SSH)", Tools: []string{"ssh", "ssh_file"}},
	{Name: "install", Label: "Install", Tools: []string{"skill_install", "mcp_add"}},
	{Name: "research", Label: "Research", Tools: []string{"research", "fanout"}},
	{Name: "library", Label: "Library", Tools: []string{"library_add", "library_search", "library_open", "library_index"}},
	{Name: "gateway", Label: "MCP gateway", Requires: RequiresMCP, Tools: []string{"request_tools"}},
}

// order is the order tools are mounted in and listed in the instructions. A
// group name stands for all of that group's tools in their listed order; a
// single tool name places one core tool at that point. The core tools are
// spread around the optional groups because the order is historical and the
// golden eval prompt fingerprint is hashed from it.
var order = []string{
	"read_file", "write_file", "edit_file", "bash", "open_artifact", "calculate", "rg",
	"search_chats", "fetch_url", "web_search",
	"browser",
	"desktop",
	"memory",
	"now", "ssh", "ssh_file", "ask_user",
	"skill_install", "mcp_add",
	"request_tools",
	"research",
	"library",
	"bash_async", "task_status", "task_stop",
}

// basic are the tools /tools on and unsafe mode mount: the file tools, the
// shell and rg, the search every mode keeps.
var basic = []string{"read_file", "write_file", "edit_file", "bash", "rg"}

// All returns every group in table order. The slice is shared: do not modify
// it.
func All() []Group { return groups }

// GroupOf returns the group named name.
func GroupOf(name string) (Group, bool) {
	for _, g := range groups {
		if g.Name == name {
			return g, true
		}
	}
	return Group{}, false
}

// GroupOfTool returns the name of the group tool belongs to.
func GroupOfTool(tool string) (string, bool) {
	for _, g := range groups {
		for _, t := range g.Tools {
			if t == tool {
				return g.Name, true
			}
		}
	}
	return "", false
}

// DefaultOn reports the table default of a group: whether it is on when the
// config leaves tools.<name> unset. An unknown group is off.
func DefaultOn(name string) bool {
	g, ok := GroupOf(name)
	if !ok || g.Requires == RequiresMCP {
		return false
	}
	return g.DefaultOn
}

// BasicNames returns the basic tools every mode keeps, in mount order.
func BasicNames() []string { return append([]string(nil), basic...) }

// Options is what decides which tools are enabled: the config's switches (a
// nil pointer means the group's default from the table) and the environment
// the tools run in.
type Options struct {
	// Web switches fetch_url and web_search (tools.web); nil means on.
	Web *bool
	// Browser, Desktop, Memory, Remote, Install, Research and Library are
	// the group switches (tools.<name>); nil means the group's default.
	Browser  *bool
	Desktop  *bool
	Memory   *bool
	Remote   *bool
	Install  *bool
	Research *bool
	Library  *bool
	// Windows reports whether this platform has the desktop tools.
	Windows bool
	// MCP reports whether MCP servers are configured and their tools
	// mounted, which is what request_tools needs.
	MCP bool
}

// Full returns the options with every group on: the full surface the golden
// prompt fingerprint and the full-open docs numbers describe.
func Full() Options {
	return Options{
		Web: flag(true), Browser: flag(true), Desktop: flag(true), Memory: flag(true),
		Remote: flag(true), Install: flag(true), Research: flag(true),
		Library: flag(true),
		Windows: true, MCP: true,
	}
}

// flag returns a pointer to b, so each switch of an Options is its own bool.
func flag(b bool) *bool { return &b }

// switchFor returns the config switch of a group, or nil when the group has
// none or the options leave it unset.
func switchFor(name string, o Options) *bool {
	switch name {
	case "browser":
		return o.Browser
	case "desktop":
		return o.Desktop
	case "memory":
		return o.Memory
	case "remote":
		return o.Remote
	case "install":
		return o.Install
	case "research":
		return o.Research
	case "library":
		return o.Library
	}
	return nil
}

// groupOn reports whether a group is enabled under o.
func groupOn(g Group, o Options) bool {
	switch g.Requires {
	case RequiresWindows:
		if !o.Windows {
			return false
		}
	case RequiresMCP:
		return o.MCP
	}
	if sw := switchFor(g.Name, o); sw != nil {
		return *sw
	}
	return g.DefaultOn
}

// Enabled returns the tools the options enable, in mount order.
func Enabled(o Options) []string {
	on := make(map[string]bool, len(groups))
	for _, g := range groups {
		on[g.Name] = groupOn(g, o)
	}
	out := make([]string, 0, len(order))
	for _, token := range order {
		if g, ok := GroupOf(token); ok {
			if on[g.Name] {
				out = append(out, g.Tools...)
			}
			continue
		}
		name := token
		group, ok := GroupOfTool(name)
		if !ok || !on[group] {
			continue
		}
		// The two web tools of the core group follow tools.web.
		if (name == "fetch_url" || name == "web_search") && o.Web != nil && !*o.Web {
			continue
		}
		out = append(out, name)
	}
	return out
}

// Names returns every tool in mount order.
func Names() []string { return Enabled(Full()) }

// DefaultNames returns the tools a fresh config mounts, in mount order.
func DefaultNames() []string { return Enabled(Options{}) }

// SurfaceHash is a short hash of the mounted tool names of the full surface,
// in mount order, so adding, removing or reordering a tool changes it.
func SurfaceHash() string {
	sum := sha256.Sum256([]byte(strings.Join(Names(), "\n")))
	return hex.EncodeToString(sum[:8])
}
