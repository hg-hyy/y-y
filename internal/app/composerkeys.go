// Composer keys: which Enter sends a message, and which key a voice
// shortcut name stands for.
package app

import "github.com/egoist/mygo/ui"

// isSendKey reports whether a key pressed in the composer sends the
// message, as the shortcuts of the settings say.
func (a *app) isSendKey(key ui.Key, mods ui.Modifiers) bool {
	if key != ui.KeyEnter {
		return false
	}
	if a.cfg.Shortcuts.sendKey() == shortcutSendCtrlEnter {
		return mods == ui.Cmd
	}
	return mods == 0
}

// voiceShortcut is the key and the modifiers a voice shortcut name stands
// for.
func voiceShortcut(name string) (ui.Modifiers, ui.Key) {
	switch name {
	case shortcutVoiceCtrlAltV:
		return ui.Cmd | ui.Alt, ui.KeyV
	case shortcutVoiceF9:
		return 0, ui.KeyF9
	}
	return ui.Cmd | ui.Shift, ui.KeySpace
}
