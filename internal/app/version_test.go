package app

import (
	"io"
	"os"
	"strings"
	"testing"
)

// TestVersionFlag checks `yy --version` prints the injected build version and
// exits cleanly without opening a window.
func TestVersionFlag(t *testing.T) {
	old := Version
	Version = "v9.9.9-test"
	defer func() { Version = old }()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut := os.Stdout
	os.Stdout = w
	code := Main([]string{"--version"})
	os.Stdout = oldOut
	w.Close()
	out, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if got, want := strings.TrimSpace(string(out)), "yy v9.9.9-test"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

// TestUsageListsSubcommands checks the usage text names the mcp and skill
// subcommands, so a bad argument points at them.
func TestUsageListsSubcommands(t *testing.T) {
	for _, want := range []string{"yy mcp", "yy skill"} {
		if !strings.Contains(headlessUsage, want) {
			t.Fatalf("usage does not mention %q:\n%s", want, headlessUsage)
		}
	}
}
