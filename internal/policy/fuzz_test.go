package policy

import "testing"

// FuzzExplain feeds arbitrary tool names and arguments through the red-line
// checker: it must never panic, and a refusal must always carry a code.
func FuzzExplain(f *testing.F) {
	f.Add("bash", `{"command":"rm -rf /"}`)
	f.Add("bash", `{"command":"echo $IFS$IFSrm -rf ~"}`)
	f.Add("bash", `{"command":"Start-Process cmd -ArgumentList '/c','shutdown','/s'"}`)
	f.Add("desktop_keyboard", `{"text":"win+r"}`)
	f.Add("mcp__s__desktop_type", `{"text":"rm -rf /"}`)
	f.Add("read_file", `{"path":"a.txt"}`)
	f.Add("bash", `{`)
	f.Fuzz(func(t *testing.T, name, args string) {
		p := Explain(name, args)
		if p != nil && p.Code == "" {
			t.Fatalf("Explain(%q, %q) returned a refusal without a code", name, args)
		}
	})
}

// FuzzShellSegments feeds arbitrary shell text through the normalizer and the
// segment splitter used by the red-line checks: it must stay panic free.
func FuzzShellSegments(f *testing.F) {
	f.Add("echo hi && rm -rf /")
	f.Add("a; b | c\n d")
	f.Add(`"unterminated 'quote`)
	f.Add("$IFS\\\nrm -rf /")
	f.Add("Start-Process cmd -ArgumentList '/c','shutdown','/s'")
	f.Add("for x in 1 2; do rm -rf $x; done")
	f.Add("(cd /tmp && rm -rf *) || true")
	f.Fuzz(func(t *testing.T, text string) {
		_ = normalizeCommandText(text)
		_ = shellSegmentTexts(text, 0)
		_ = splitShellLine(text)
	})
}
