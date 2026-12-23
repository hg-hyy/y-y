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
	// The window keys that work while yy has the focus.
	shortcutStopRunDefault     = "esc"
	shortcutSearchDefault      = "ctrl+f"
	shortcutSettingsDefault    = "ctrl+,"
	shortcutSidebarDefault     = "ctrl+b"
	shortcutPanelDefault       = "ctrl+j"
	shortcutFullScreenDefault  = "f11"
	shortcutScreenshotDefault  = "ctrl+alt+q"
	shortcutPrevChatDefault    = "ctrl+alt+up"
	shortcutNextChatDefault    = "ctrl+alt+down"
	shortcutLocateChatDefault  = "ctrl+alt+l"
	shortcutVoiceToggleDefault = "ctrl+d"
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
	// The window keys work while yy has the focus; "none" turns one off.
	// StopRun stops the reply being generated: "esc" unless set.
	StopRun string `json:"stopRun,omitempty"`
	// Search opens the in-chat find bar: "ctrl+f" unless set. Ctrl+Shift+F
	// always puts /search (global chat search) in the composer.
	Search string `json:"search,omitempty"`
	// Settings opens the settings dialog: "ctrl+," unless set.
	Settings string `json:"settings,omitempty"`
	// Sidebar shows or hides the chat list: "ctrl+b" unless set.
	Sidebar string `json:"sidebar,omitempty"`
	// Panel shows or hides the side panel: "ctrl+j" unless set.
	Panel string `json:"panel,omitempty"`
	// FullScreen toggles full screen: "f11" unless set.
	FullScreen string `json:"fullScreen,omitempty"`
	// Screenshot captures the screen into the composer: "ctrl+alt+q"
	// unless set.
	Screenshot string `json:"screenshot,omitempty"`
	// PrevChat opens the previous chat: "ctrl+alt+up" unless set.
	PrevChat string `json:"prevChat,omitempty"`
	// NextChat opens the next chat: "ctrl+alt+down" unless set.
	NextChat string `json:"nextChat,omitempty"`
	// LocateChat brings the current chat back into view: "ctrl+alt+l"
	// unless set.
	LocateChat string `json:"locateChat,omitempty"`
	// VoiceToggle starts or stops voice input while yy has the focus:
	// "ctrl+d" unless set.
	VoiceToggle string `json:"voiceToggle,omitempty"`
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

// stopRunKey is the window key that stops the reply being generated, ""
// when it is turned off.
func (s shortcutConfig) stopRunKey() string {
	return shortcutOr(s.StopRun, shortcutStopRunDefault)
}

// searchKey is the window key that opens chat search, "" when it is off.
func (s shortcutConfig) searchKey() string {
	return shortcutOr(s.Search, shortcutSearchDefault)
}

// settingsKey is the window key that opens the settings, "" when it is off.
func (s shortcutConfig) settingsKey() string {
	return shortcutOr(s.Settings, shortcutSettingsDefault)
}

// sidebarKey is the window key that shows or hides the chat list, "" when
// it is off.
func (s shortcutConfig) sidebarKey() string {
	return shortcutOr(s.Sidebar, shortcutSidebarDefault)
}

// panelKey is the window key that shows or hides the side panel, "" when it
// is off.
func (s shortcutConfig) panelKey() string {
	return shortcutOr(s.Panel, shortcutPanelDefault)
}

// fullScreenKey is the window key that toggles full screen, "" when it is
// off.
func (s shortcutConfig) fullScreenKey() string {
	return shortcutOr(s.FullScreen, shortcutFullScreenDefault)
}

// screenshotKey is the window key that captures the screen, "" when it is
// off.
func (s shortcutConfig) screenshotKey() string {
	return shortcutOr(s.Screenshot, shortcutScreenshotDefault)
}

// prevChatKey is the window key that opens the previous chat, "" when it
// is off.
func (s shortcutConfig) prevChatKey() string {
	return shortcutOr(s.PrevChat, shortcutPrevChatDefault)
}

// nextChatKey is the window key that opens the next chat, "" when it is
// off.
func (s shortcutConfig) nextChatKey() string {
	return shortcutOr(s.NextChat, shortcutNextChatDefault)
}

// locateChatKey is the window key that brings the current chat into view,
// "" when it is off.
func (s shortcutConfig) locateChatKey() string {
	return shortcutOr(s.LocateChat, shortcutLocateChatDefault)
}

// voiceToggleKey is the window key that starts or stops voice input, ""
// when it is off.
func (s shortcutConfig) voiceToggleKey() string {
	return shortcutOr(s.VoiceToggle, shortcutVoiceToggleDefault)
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
