package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestAppUserModelIDMatchesIdentifier keeps the id yy gives the Windows shell
// equal to mygo.json's identifier, the name the installed app registers
// under, so a shortcut and the running process share one taskbar group.
func TestAppUserModelIDMatchesIdentifier(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var cfg struct {
		Identifier string `json:"identifier"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse mygo.json: %v", err)
	}
	if cfg.Identifier != appUserModelID {
		t.Fatalf("appUserModelID = %q, mygo.json identifier = %q", appUserModelID, cfg.Identifier)
	}
}
