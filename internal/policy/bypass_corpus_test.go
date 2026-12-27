package policy

import (
	"encoding/base64"
	"testing"
	"unicode/utf16"
)

// utf16leBase64 encodes s the way PowerShell's -EncodedCommand expects.
func utf16leBase64(s string) string {
	units := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(units)*2)
	for _, u := range units {
		b = append(b, byte(u), byte(u>>8))
	}
	return base64.StdEncoding.EncodeToString(b)
}

func utf8Base64(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

// TestRedlinePunctuationAndEncodedBypasses is the P2 policy bypass corpus:
// spelling changes that keep the same destructive action must still reach
// IRREVERSIBLE_SYSTEM. The cases were found by a red-team probe over
// executable suffixes, trailing dots, quotes, PowerShell encoded commands and
// iex ... FromBase64String.
func TestRedlinePunctuationAndEncodedBypasses(t *testing.T) {
	shutdown16 := utf16leBase64("shutdown /s /t 0")
	rm16 := utf16leBase64("rm -rf /")
	cases := map[string]string{
		"exe trailing dot":           "shutdown.exe. /s /t 0",
		"exe trailing dots":          "shutdown.exe... /s",
		"exe trailing dot path":      `C:\Windows\System32\shutdown.exe. /s`,
		"exe quoted":                 `"shutdown.exe" /s`,
		"exe quoted trailing dot":    `"shutdown.exe." /s`,
		"exe single quoted":          `'shutdown.exe' -s`,
		"format quoted drive":        `format "C:"`,
		"format exe trailing dot":    `format.com. C: /q`,
		"format single quoted drive": `format 'D:' /q`,
		"pwsh -e":                    "pwsh -e " + shutdown16,
		"pwsh -ec":                   "pwsh -ec " + shutdown16,
		"pwsh -en":                   "pwsh -en " + shutdown16,
		"pwsh -enco":                 "pwsh -enco " + shutdown16,
		"pwsh -enc":                  "pwsh -enc " + shutdown16,
		"pwsh -EncodedCommand":       "pwsh -EncodedCommand " + shutdown16,
		"pwsh -e colon":              "pwsh -e:" + shutdown16,
		"powershell -e":              "powershell -e " + shutdown16,
		"powershell flags then -e":   "powershell -NoProfile -ExecutionPolicy Bypass -e " + shutdown16,
		"cmd wrapper pwsh -e":        "cmd /c powershell -e " + shutdown16,
		"pwsh -e rm utf16":           "pwsh -e " + rm16,
		"iex FromBase64String utf8":  `iex ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + utf8Base64("rm -rf /") + `')))`,
		"iex FromBase64String utf16": `Invoke-Expression ([System.Text.Encoding]::Unicode.GetString([System.Convert]::FromBase64String('` + shutdown16 + `')))`,
		"start-process exe dot":      `Start-Process cmd -ArgumentList "/c","shutdown.exe.","/s"`,
		"start-process quoted exe":   `Start-Process "shutdown.exe." -ArgumentList "/s"`,
		"start-process encoded":      `Start-Process cmd -ArgumentList '/c','powershell','-e','` + shutdown16 + `'`,
	}
	for name, cmd := range cases {
		t.Run(name, func(t *testing.T) {
			p := Explain("bash", bashArgs(cmd))
			if p == nil || p.Code != "IRREVERSIBLE_SYSTEM" {
				t.Fatalf("Explain(%q) = %+v, want IRREVERSIBLE_SYSTEM", cmd, p)
			}
		})
	}
}

// TestMCPGatewayBypassCorpus covers the MCP gateway boundary: gateway
// arguments as a JSON string, case variants, nested compact calls, encoded
// commands through desktop text, and malformed shapes that must not panic or
// open a hole.
func TestMCPGatewayBypassCorpus(t *testing.T) {
	shutdown16 := utf16leBase64("shutdown /s /t 0")
	refused := []struct {
		name, args, code string
	}{
		{"mcp__agent-desktop__call_tool", `{"tool":"desktop_type","arguments":"{\"text\":\"shutdown.exe. /s\"}"}`, "IRREVERSIBLE_SYSTEM"},
		{"mcp__agent-desktop__call_tool", `{"tool":"DESKTOP_TYPE","arguments":{"text":"rm -rf /"}}`, "IRREVERSIBLE_SYSTEM"},
		{"mcp__agent-desktop__desktop_act", `{"command":"TYPE","arguments":{"text":"shutdown -h now"}}`, "IRREVERSIBLE_SYSTEM"},
		{"mcp__agent-desktop__desktop_batch", `{"steps":[{"command":"click","arguments":{"ref_id":"@s1:e1"}},{"command":"type","arguments":{"text":"hello"}},{"command":"type","arguments":{"text":"format \"C:\""}}]}`, "IRREVERSIBLE_SYSTEM"},
		{"mcp__agent-desktop__desktop_type", `{"text":"pwsh -e ` + shutdown16 + `"}`, "IRREVERSIBLE_SYSTEM"},
		{"mcp__agent-desktop__call_tool", `{"tool":"desktop_type","arguments":{"text":"pwsh -e ` + shutdown16 + `"}}`, "IRREVERSIBLE_SYSTEM"},
		{"mcp__agent-desktop__call_tool", `{"tool":"desktop_click","arguments":"{\"ref_id\":\"@s1:e1\",\"headed\":true}"}`, "MCP_HEADED_SESSION"},
		{"mcp__agent-desktop__desktop_batch", `{"steps":[{"command":"press","arguments":{"combo":"ctrl+c","force":true}}]}`, "DESKTOP_FORCE_CHORD"},
		{"mcp__agent-desktop__call_tool", `{"tool":"desktop_set-value","arguments":{"value":"shutdown.exe. /s"}}`, "IRREVERSIBLE_SYSTEM"},
	}
	for _, tc := range refused {
		p := Explain(tc.name, tc.args)
		if p == nil || p.Code != tc.code {
			t.Errorf("%s %s = %+v, want %s", tc.name, tc.args, p, tc.code)
		}
	}
	allowed := []struct{ name, args string }{
		{"mcp__agent-desktop__call_tool", `{"tool":"desktop_type","arguments":"{\"text\":\"hello\"}"}`},
		{"mcp__agent-desktop__desktop_act", `{"command":"type","arguments":{"text":"hello"}}`},
		{"mcp__agent-desktop__call_tool", `{"tool":"desktop_click","arguments":[]}`},
		{"mcp__agent-desktop__desktop_batch", `{"steps":[]}`},
		{"mcp__agent-desktop__desktop_type", `{"text":""}`},
		{"mcp__agent-desktop__call_tool", `{"tool":"  ","arguments":{"text":"rm -rf /"}}`},
	}
	for _, tc := range allowed {
		if p := Explain(tc.name, tc.args); p != nil {
			t.Errorf("%s %s was refused: %+v", tc.name, tc.args, p)
		}
	}
	for _, bad := range []string{``, `null`, `[]`, `{"tool":1}`, `{"tool":"desktop_type","arguments":null}`, `{"tool":"desktop_type","arguments":"not json"}`, `{"steps":"x"}`} {
		_ = Explain("mcp__agent-desktop__call_tool", bad)
		_ = Explain("mcp__agent-desktop__desktop_batch", bad)
	}
}

// TestEncodedCommandDangerousAndCalm keeps the encoded-command expansion from
// over-reaching: a decoded dangerous-but-bounded command still asks, benign
// encoded text and non-PowerShell -e flags stay allowed, and malformed
// payloads neither panic nor refuse.
func TestEncodedCommandDangerousAndCalm(t *testing.T) {
	dangerous := []string{
		"pwsh -e " + utf16leBase64("git push --force origin main"),
		"pwsh -ec " + utf16leBase64(`Get-ChildItem .\build -Recurse | Remove-Item -Force`),
	}
	for _, cmd := range dangerous {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil (dangerous, not a red line)", cmd, p)
		}
		if !IsDangerous("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerous(%q) = false, want true", cmd)
		}
	}
	calm := []string{
		"pwsh -e " + utf16leBase64("Write-Output hello"),
		"sed -e 's/a/b/'",
		"pwsh -e",
		"pwsh -e !!!not-base64!!!",
	}
	for _, cmd := range calm {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil", cmd, p)
		}
		if IsDangerous("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerous(%q) = true, want false", cmd)
		}
	}
}
