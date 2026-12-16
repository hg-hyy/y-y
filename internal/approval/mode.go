// Package approval turns the policy into behavior: which mode asks, which
// call a red line refuses, and how a tool-approval request from the framework
// reaches the user and comes back as an answer.
package approval

import "strings"

// Mode is when yy asks before running a tool.
type Mode int

const (
	// Auto runs ordinary tools without asking and asks only for dangerous calls.
	Auto Mode = iota
	// Network asks when a call reaches the network, and for dangerous calls.
	Network
	// Always asks for every tool that requires approval (write, exec, network).
	Always
	// Unsafe asks nothing and turns the sandbox off, but red lines still hold.
	Unsafe
)

// Modes lists every mode, in the order the approval menu shows them.
var Modes = []Mode{Auto, Network, Always, Unsafe}

// Default is the approval mode a fresh profile starts in: writes inside the
// workspace still run without asking, while calls that reach the network and
// external tools ask first.
const Default = Network

// ParseMode reads a mode name. Anything unknown is Auto.
func ParseMode(name string) Mode {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "network":
		return Network
	case "always":
		return Always
	case "unsafe":
		return Unsafe
	}
	return Auto
}

// ParseStored reads an approval mode saved in config.json. Only the three
// saved modes are accepted: unsafe is a session switch and is never saved,
// and a config naming it, or naming anything unknown, starts in Default.
func ParseStored(name string) Mode {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "auto":
		return Auto
	case "network":
		return Network
	case "always":
		return Always
	}
	return Default
}

// String is the config's name of a mode.
func (m Mode) String() string {
	switch m {
	case Network:
		return "network"
	case Always:
		return "always"
	case Unsafe:
		return "unsafe"
	}
	return "auto"
}

// Title is what the composer's approval button and the menu show.
func (m Mode) Title() string {
	switch m {
	case Network:
		return "Ask network"
	case Always:
		return "Ask all"
	case Unsafe:
		return "Unsafe"
	}
	return "Auto"
}

// Hint is the one-line explanation in the approval menu.
func (m Mode) Hint() string {
	switch m {
	case Network:
		return "Ask before a tool reaches the network"
	case Always:
		return "Ask before every tool call"
	case Unsafe:
		return "No prompts in this chat; red lines are still refused"
	}
	return "Ask only for dangerous tool calls"
}
