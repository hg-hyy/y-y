package kit

import "testing"

// TestHoverIsVisible checks that the hover background differs from the
// surfaces it is drawn on. In the light palette BgFieldHover used to equal
// BgSidebar, so hovering the new chat button, the project group title and
// the chat group title in the sidebar showed no highlight at all.
func TestHoverIsVisible(t *testing.T) {
	hover, darkHover, ok := BgFieldHover.Pair()
	if !ok {
		t.Fatal("BgFieldHover is not a light/dark pair")
	}
	sidebar, darkSidebar, _ := BgSidebar.Pair()
	field, darkField, _ := BgField.Pair()
	if hover == sidebar {
		t.Fatal("light BgFieldHover equals BgSidebar: sidebar hover has no visible highlight")
	}
	if hover == field {
		t.Fatal("light BgFieldHover equals BgField: a hovered field button has no visible highlight")
	}
	if darkHover == darkSidebar || darkHover == darkField {
		t.Fatal("dark BgFieldHover equals the surface it is drawn on")
	}
}

// TestBubbleAndHighlightReadable checks the light-mode message bubble stands
// apart from the window behind it, and that hover and active highlights share
// one background in both themes.
func TestBubbleAndHighlightReadable(t *testing.T) {
	bubble, darkBubble, ok := BgBubble.Pair()
	if !ok {
		t.Fatal("BgBubble is not a light/dark pair")
	}
	window, darkWindow, _ := BgWindow.Pair()
	if bubble == window || darkBubble == darkWindow {
		t.Fatal("the message bubble equals the window background")
	}
	hover, darkHover, _ := BgNavHover.Pair()
	active, darkActive, _ := BgNavActive.Pair()
	if hover != active || darkHover != darkActive {
		t.Fatal("nav hover and active highlights do not share a background")
	}
}
