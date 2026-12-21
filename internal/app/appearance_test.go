package app

import (
	"testing"

	"github.com/egoist/mygo/style"

	"yy/internal/ui/kit"
)

// TestGlassSetting checks the glass blur switch: on unless turned off, saved
// in config.json, and off degrades the material to no material (the element's
// solid Background shows).
func TestGlassSetting(t *testing.T) {
	isolateProfile(t)
	if !(config{}).glassOn() {
		t.Fatal("glass blur must default to on")
	}
	off := false
	cfg := config{Glass: &off}
	if cfg.glassOn() {
		t.Fatal("glassOn ignored the off switch")
	}
	if err := cfg.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	if loadConfig().glassOn() {
		t.Fatal("glass off did not persist in config.json")
	}
	layer := kit.GlassLayer{Tint: style.RGBA(38, 108, 246, 0.92), Interactive: true}
	if layer.Material(false) != nil {
		t.Fatal("blur off must degrade to the solid background")
	}
	if layer.Material(true) == nil {
		t.Fatal("blur on must return a glass material")
	}
}
