// Minimap: the switch that trades the scroll bars of the editor and the
// diff viewer for a minimap beside the text. The two never show together:
// with the switch on the editor hides its own bar (NoScrollbars) and the
// diff viewer shows its minimap instead of the plain scroll bar; with it
// off both show their scroll bars and no minimap.
package app

// editorMinimapWidth is the room the editor's minimap takes beside the
// text, as mygo's Minimap draws itself.
const editorMinimapWidth float32 = 86

// minimapOn reports whether the editor and the diff viewer show a minimap
// in place of their scroll bars. Off by default, so the scroll bars show.
func (a *app) minimapOn() bool { return a.prefsUI().minimap.Get() }
