package platform

import (
	"runtime"
	"strings"
	"testing"
)

// TestSpeakEmptyText checks reading nothing aloud is refused before any
// speech program starts.
func TestSpeakEmptyText(t *testing.T) {
	if sp, err := Speak("   "); err == nil || sp != nil {
		t.Fatalf("Speak of blank text = %v, %v; want an error", sp, err)
	}
}

// TestSpeakCommand checks the speech command of this system: Windows runs
// System.Speech through its shell with the text on stdin, so no quoting
// touches it.
func TestSpeakCommand(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the Windows speech command is checked on Windows")
	}
	name, args, stdin := speakCommand("hello world")
	if name != "powershell" {
		t.Fatalf("speak command = %q, want powershell", name)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "System.Speech") {
		t.Fatalf("speak arguments do not use System.Speech: %q", args)
	}
	// The script must decode stdin as UTF-8 (the console's ANSI code page
	// mangles Chinese) and pick a voice by the text's language.
	if !strings.Contains(joined, "UTF8") || !strings.Contains(joined, "OpenStandardInput") {
		t.Fatalf("speak script does not read UTF-8 from stdin: %q", joined)
	}
	if !strings.Contains(joined, "SelectVoice") || !strings.Contains(joined, "StartsWith($want)") {
		t.Fatalf("speak script does not select a voice by language: %q", joined)
	}
	if stdin != "hello world" {
		t.Fatalf("speak stdin = %q, want the text", stdin)
	}
}
