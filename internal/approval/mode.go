// Package approval turns the policy into behavior: which mode asks, which
// call a red line refuses, and how a tool-approval request from the framework
// reaches the user and comes back as an answer.
package approval

import "strings"

// Mode is when yy asks before running a tool.
type Mode int

const (
	// Auto runs ordinary tools without asking and asks only for dangerous
	// calls and tools outside yy's own sandbox (MCP, scripts, desktop and
	// the installers).
	Auto Mode = iota
	// AskAll asks before every call that writes a file, runs a command, reaches
	// the network or drives the screen, and for dangerous or external calls.
	// It is the mode the two older ask modes (ask network and ask all) were
	// folded into: both asked the same in the end.
	AskAll
	// Unsafe asks nothing and turns the sandbox off, but red lines still hold.
	Unsafe
)

// Modes lists every mode, in the order the approval menu shows them.
var Modes = []Mode{Auto, AskAll, Unsafe}

// Default is the approval mode a fresh profile starts in: writes, commands
// and network calls ask first, while read-only local tools run on their own.
const Default = AskAll

// ParseMode reads a mode name. "network" and "always" are the names the two
// older ask modes were saved under, and both read as Ask. Anything unknown is
// Auto.
func ParseMode(name string) Mode {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "ask", "network", "always":
		return AskAll
	case "unsafe":
		return Unsafe
	}
	return Auto
}

// ParseStored reads an approval mode saved in config.json. Only the two
// saved modes are accepted: unsafe is a session switch and is never saved,
// and a config naming it, or naming anything unknown, starts in Default.
// Configs from before the merge may say "network" or "always"; both read as
// Ask.
func ParseStored(name string) Mode {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "auto":
		return Auto
	case "ask", "network", "always":
		return AskAll
	}
	return Default
}

// String is the config's name of a mode.
func (m Mode) String() string {
	switch m {
	case AskAll:
		return "ask"
	case Unsafe:
		return "unsafe"
	}
	return "auto"
}

// Title is what the composer's approval button and the menu show.
func (m Mode) Title() string {
	switch m {
	case AskAll:
		return "Ask"
	case Unsafe:
		return "Unsafe"
	}
	return "Auto"
}

// Hint is the one-line explanation in the approval menu.
func (m Mode) Hint() string {
	switch m {
	case AskAll:
		return "Ask before a tool writes, runs a command or reaches the network"
	case Unsafe:
		return "No prompts in this chat; red lines are still refused"
	}
	return "Ask only for dangerous or external tool calls"
}
