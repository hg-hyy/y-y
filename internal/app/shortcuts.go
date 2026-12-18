package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// The shortcut choices, as config.json spells them.
const (
	shortcutSendEnter     = "enter"
	shortcutSendCtrlEnter = "ctrl+enter"
	shortcutVoiceDefault  = "ctrl+shift+space"
	shortcutVoiceCtrlAltV = "ctrl+alt+v"
	shortcutVoiceF9       = "f9"
	// The system-wide keys that work while yy is in the background.
	shortcutToggleDefault  = "ctrl+alt+space"
	shortcutNewChatDefault = "ctrl+alt+n"
	shortcutStopDefault    = "ctrl+alt+esc"
)

// shortcutConfig is the keyboard shortcuts of the composer and of the
// system: the keys that work while yy is in the background.
type shortcutConfig struct {
	// Send is "enter" (default) or "ctrl+enter": which key sends the message.
	Send string `json:"send,omitempty"`
	// Voice starts voice input: "ctrl+shift+space" (default), "ctrl+alt+v"
	// or "f9".
	Voice string `json:"voice,omitempty"`
	// ToggleWindow shows or hides the window from any program:
	// "ctrl+alt+space" unless set; "none" leaves the key unregistered.
	ToggleWindow string `json:"toggleWindow,omitempty"`
	// NewChat starts a chat from any program: "ctrl+alt+n" unless set;
	// "none" leaves the key unregistered.
	NewChat string `json:"newChat,omitempty"`
	// Stop cancels the run in flight from any program, the emergency stop
	// while a desktop tool drives another window: "ctrl+alt+esc" unless set;
	// "none" leaves the key unregistered.
	Stop string `json:"stop,omitempty"`
}

// sendKey is the configured send shortcut, defaulting to Enter.
func (s shortcutConfig) sendKey() string {
	if strings.TrimSpace(s.Send) == shortcutSendCtrlEnter {
		return shortcutSendCtrlEnter
	}
	return shortcutSendEnter
}

// voiceKey is the configured voice shortcut, defaulting to Ctrl+Shift+Space.
func (s shortcutConfig) voiceKey() string {
	switch strings.TrimSpace(s.Voice) {
	case shortcutVoiceCtrlAltV, shortcutVoiceF9:
		return strings.TrimSpace(s.Voice)
	}
	return shortcutVoiceDefault
}

// toggleWindowKey is the accelerator that shows and hides the window from
// anywhere, "" when it is turned off.
func (s shortcutConfig) toggleWindowKey() string {
	return shortcutOr(s.ToggleWindow, shortcutToggleDefault)
}

// newChatKey is the accelerator that starts a chat from anywhere, "" when
// it is turned off.
func (s shortcutConfig) newChatKey() string {
	return shortcutOr(s.NewChat, shortcutNewChatDefault)
}

// stopKey is the accelerator that stops the running task from anywhere, ""
// when it is turned off.
func (s shortcutConfig) stopKey() string {
	return shortcutOr(s.Stop, shortcutStopDefault)
}

// shortcutOr reads a system-wide shortcut: unset takes def, "none" (or
// "off", "disabled") turns the key off, and anything else is passed to mygo
// as written.
func shortcutOr(v, def string) string {
	v = strings.TrimSpace(v)
	switch strings.ToLower(v) {
	case "":
		return def
	case "none", "off", "disabled":
		return ""
	}
	return v
}

// shortcutOf is the shortcut recorder's value of an accelerator: the zero
// shortcut when there is none or it cannot be read.
func shortcutOf(acc string) ui.KeyShortcut {
	if strings.TrimSpace(acc) == "" {
		return ui.KeyShortcut{}
	}
	k, err := ui.ParseKeyShortcut(acc)
	if err != nil {
		return ui.KeyShortcut{}
	}
	return k
}

// shortcutValue is what saving a recorded system-wide shortcut writes:
// the config value as it was while the field still holds it, "none" when
// the field was cleared, and the accelerator the field holds otherwise.
func shortcutValue(raw, effective string, k ui.KeyShortcut) string {
	if k == shortcutOf(effective) {
		return raw
	}
	if k.IsZero() {
		return "none"
	}
	return strings.ToLower(k.Accelerator())
}
