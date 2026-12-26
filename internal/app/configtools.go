// Tool group switches: the config side of the tool surface table.
package app

import (
	"time"

	"yy/internal/toolsurface"
)

// toolConfig is which optional tools the model is given. Every group switch
// is nil when unset, which takes the group table's default (on for core and
// browser, off for the rest).
type toolConfig struct {
	// Web gives the model fetch_url and web_search; unset means on, so only
	// false turns them off.
	Web *bool `json:"web,omitempty"`
	// Browser, Desktop, Memory, Remote, Script, Install, Research and
	// Library are the optional tool groups (see internal/toolsurface); unset
	// takes the group default.
	Browser  *bool `json:"browser,omitempty"`
	Desktop  *bool `json:"desktop,omitempty"`
	Memory   *bool `json:"memory,omitempty"`
	Remote   *bool `json:"remote,omitempty"`
	Script   *bool `json:"script,omitempty"`
	Install  *bool `json:"install,omitempty"`
	Research *bool `json:"research,omitempty"`
	Library  *bool `json:"library,omitempty"`
	// MaxCallsPerTurn caps how many tool calls one user turn may execute;
	// unset or zero means DefaultToolCallsPerTurn, and toolCallsUnlimited
	// (-1) removes the cap for the turn.
	MaxCallsPerTurn int `json:"max_calls_per_turn,omitempty"`
	// MaxTurnSeconds caps how long one user turn may run, in seconds;
	// unset or zero means no wall-clock limit. When the limit is reached the
	// turn is stopped like the cost cap: the transcript keeps the work so
	// far with a note of what was done and what was left.
	MaxTurnSeconds int `json:"max_turn_seconds,omitempty"`
	// Migrated marks a config written since the tool groups arrived: an
	// older config without it is moved to the trimmed default surface once.
	Migrated bool `json:"migrated,omitempty"`
}

// web reports whether fetch_url and web_search are on.
func (t toolConfig) web() bool { return t.Web == nil || *t.Web }

// toolCallsUnlimited is the max_calls_per_turn value that removes the
// per-turn tool call cap: the turn runs until it finishes, is stopped, or
// hits the cost cap or the loop guard.
const toolCallsUnlimited = -1

// maxCalls is the per-turn tool call budget: the configured value, -1 when
// the turn is unlimited, else DefaultToolCallsPerTurn.
func (t toolConfig) maxCalls() int {
	if t.MaxCallsPerTurn == toolCallsUnlimited {
		return toolCallsUnlimited
	}
	if t.MaxCallsPerTurn <= 0 {
		return DefaultToolCallsPerTurn
	}
	return t.MaxCallsPerTurn
}

// maxTurn is the per-turn wall-clock budget; zero means no limit.
func (t toolConfig) maxTurn() time.Duration {
	if t.MaxTurnSeconds <= 0 {
		return 0
	}
	return time.Duration(t.MaxTurnSeconds) * time.Second
}

// memorySwitch is the memory group's switch: tools.memory when set, else the
// older memory.enabled when set, else nil (the group default, off).
func (c config) memorySwitch() *bool {
	if c.Tools.Memory != nil {
		return c.Tools.Memory
	}
	return c.Memory.Enabled
}

// memoryOn reports whether the memory group is on: off by default, and on
// only when tools.memory (or the older memory.enabled) says so.
func (c config) memoryOn() bool {
	sw := c.memorySwitch()
	return sw != nil && *sw
}

// toolGroupSwitch returns the config switch of a switchable tool group;
// memory also honours the older memory.enabled, so a config that set it keeps
// its choice.
func (c config) toolGroupSwitch(name string) *bool {
	switch name {
	case "browser":
		return c.Tools.Browser
	case "desktop":
		return c.Tools.Desktop
	case "memory":
		return c.memorySwitch()
	case "remote":
		return c.Tools.Remote
	case "script":
		return c.Tools.Script
	case "install":
		return c.Tools.Install
	case "research":
		return c.Tools.Research
	case "library":
		return c.Tools.Library
	}
	return nil
}

// toolGroupOn reports whether a switchable tool group is on: its configured
// switch, else the group table's default.
func (c config) toolGroupOn(name string) bool {
	if sw := c.toolGroupSwitch(name); sw != nil {
		return *sw
	}
	return toolsurface.DefaultOn(name)
}

// enableToolGroups turns on the named switchable tool groups in the config;
// "all" turns on every group. Golden cases use it to mount the group they
// exercise.
func (c *config) enableToolGroups(names []string) {
	for _, name := range names {
		on := true
		switch name {
		case "browser":
			c.Tools.Browser = &on
		case "desktop":
			c.Tools.Desktop = &on
		case "memory":
			c.Tools.Memory = &on
		case "remote":
			c.Tools.Remote = &on
		case "script":
			c.Tools.Script = &on
		case "install":
			c.Tools.Install = &on
		case "research":
			c.Tools.Research = &on
		case "library":
			c.Tools.Library = &on
		case "all":
			c.Tools = fullToolConfig().Tools
		}
	}
}

// disableToolGroups turns off the named switchable tool groups in the config;
// golden cases use it to prove a group default (browser) can be switched off.
func (c *config) disableToolGroups(names []string) {
	for _, name := range names {
		off := false
		switch name {
		case "browser":
			c.Tools.Browser = &off
		case "desktop":
			c.Tools.Desktop = &off
		case "memory":
			c.Tools.Memory = &off
			c.Memory.Enabled = &off
		case "remote":
			c.Tools.Remote = &off
		case "script":
			c.Tools.Script = &off
		case "install":
			c.Tools.Install = &off
		case "research":
			c.Tools.Research = &off
		case "library":
			c.Tools.Library = &off
		}
	}
}

// surfaceOptions turns the config into the tool surface options: the group
// switches as configured, and the environment's platform and MCP mount.
func (c config) surfaceOptions(windows, mcp bool) toolsurface.Options {
	return toolsurface.Options{
		Web:      c.Tools.Web,
		Browser:  c.toolGroupSwitch("browser"),
		Desktop:  c.toolGroupSwitch("desktop"),
		Memory:   c.toolGroupSwitch("memory"),
		Remote:   c.toolGroupSwitch("remote"),
		Script:   c.toolGroupSwitch("script"),
		Install:  c.toolGroupSwitch("install"),
		Research: c.toolGroupSwitch("research"),
		Library:  c.toolGroupSwitch("library"),
		Windows:  windows,
		MCP:      mcp,
	}
}
