package app

import "testing"

// TestSSHTerminalRemembersHost keeps the last SSH host and identity in
// config.json and starts the next dialog with them filled in.
func TestSSHTerminalRemembersHost(t *testing.T) {
	isolateProfile(t)
	base := config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"}
	a := newTestApp(t, base)
	a.openSSHTerminalDialog()
	if got := a.sshHost.Peek(); got != "" {
		t.Fatalf("first dialog host = %q, want empty", got)
	}
	a.rememberSSH("up136", "~/.ssh/id_ed25519")
	saved := loadConfig()
	if saved.SSH.Host != "up136" || saved.SSH.Identity != "~/.ssh/id_ed25519" {
		t.Fatalf("saved SSH = %+v, want up136 and ~/.ssh/id_ed25519", saved.SSH)
	}
	b := newTestApp(t, saved)
	b.openSSHTerminalDialog()
	if b.sshHost.Peek() != "up136" || b.sshIdentity.Peek() != "~/.ssh/id_ed25519" {
		t.Fatalf("dialog prefill = %q / %q", b.sshHost.Peek(), b.sshIdentity.Peek())
	}
	if !b.sshOpen.Peek() {
		t.Fatal("the SSH dialog did not open")
	}
}
