package policy

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// testSelf is a stand-in for the running yy process: the PID from the
// 2026-12-30 incident (a walkthrough agent ran Stop-Process on yy's own
// remote-listener PID) and the image names a kill command may spell.
var testSelf = selfProcess{
	pid:   21424,
	names: []string{"yy", "yy.exe"},
	paths: []string{
		"c:/users/administrator/desktop/yy.exe",
		"c:/users/administrator/desktop/yy/yy.exe",
	},
}

// TestSelfKillTextRefusesOwnProcessKills pins the commands that would end yy
// itself: the incident's exact cleanup line, PowerShell stop verbs and their
// aliases, taskkill, Get-Process pipelines and .Kill(), WMI/CIM Terminate,
// .NET Process APIs and Unix kill/pkill/killall.
func TestSelfKillTextRefusesOwnProcessKills(t *testing.T) {
	blocked := []string{
		// The incident: killing the remote listener PID (yy) among leftovers.
		`Stop-Process -Id 21424, 19184, 17616 -Force -ErrorAction SilentlyContinue; Start-Sleep 2; netstat -ano | Select-String "8765"`,
		`Stop-Process -Id 21424 -Force`,
		`stop-process -id 21424,9999`,
		`Stop-Process -Id @(19184, 21424)`,
		`Stop-Process 21424`,
		`spps -Id 21424`,
		`kill -Id 21424`,
		`kill 21424`,
		`kill -9 21424`,
		`kill -KILL 21424`,
		`kill -s TERM 21424`,
		`kill --signal 9 21424`,
		`Stop-Process -Name yy`,
		`Stop-Process -Name yy.exe -Force`,
		`Stop-Process -Name "YY*"`,
		`Stop-Process -Name python,yy`,
		`taskkill /F /PID 21424`,
		`taskkill /PID 21424 /T`,
		`taskkill /F /IM yy.exe`,
		`taskkill /IM "yy*" /F`,
		`taskkill /F /IM *`,
		`taskkill /FI "PID eq 21424" /F`,
		`taskkill /FI "IMAGENAME eq yy.exe" /F`,
		`Get-Process -Id 21424 | Stop-Process -Force`,
		`Get-Process -Id 21424 | ForEach-Object { $_.Kill() }`,
		`(Get-Process -Id 21424).Kill()`,
		`$p = Get-Process -Id 21424; $p.Kill()`,
		`Get-Process yy | Stop-Process -Force`,
		`Get-Process -Name yy | Stop-Process`,
		`Get-Process | Stop-Process -Force`,
		`Get-Process | Where-Object { $_.Name -like 'yy*' } | Stop-Process`,
		`Get-Process | Where-Object { $_.Id -eq 21424 } | Stop-Process`,
		`Get-CimInstance Win32_Process -Filter "ProcessId=21424" | Invoke-CimMethod -MethodName Terminate`,
		`Get-CimInstance Win32_Process -Filter "Name='yy.exe'" | Invoke-CimMethod -MethodName Terminate`,
		`wmic process where processid=21424 delete`,
		`wmic process where name="yy.exe" call terminate`,
		`Get-WmiObject Win32_Process -Filter "ProcessId=21424" | ForEach-Object { $_.Terminate() }`,
		`[System.Diagnostics.Process]::GetProcessById(21424).Kill()`,
		`[Diagnostics.Process]::GetProcessesByName('yy')[0].Kill()`,
		`powershell -Command "Stop-Process -Id 21424 -Force"`,
		`cmd /c taskkill /F /PID 21424`,
		`pkill yy`,
		`pkill -9 -x yy`,
		`pkill -f yy`,
		`pkill -f '/desktop/yy/yy.exe'`,
		`killall yy`,
		`killall -9 yy.exe`,
	}
	for _, cmd := range blocked {
		if !selfKillText(cmd, testSelf) {
			t.Errorf("selfKillText(%q) = false, want true", cmd)
		}
	}
}

// TestSelfKillTextAllowsInspectionAndOtherProcesses keeps the rule narrow:
// looking a process up is fine, and killing some other PID or name is not
// this red line's business.
func TestSelfKillTextAllowsInspectionAndOtherProcesses(t *testing.T) {
	allowed := []string{
		`Get-Process -Id 21424`,
		`Get-Process -Name yy`,
		`tasklist /FI "PID eq 21424"`,
		`netstat -ano | Select-String "8765"`,
		`Stop-Process -Id 9999 -Force`,
		`Stop-Process -Name python`,
		`taskkill /F /IM python.exe`,
		`taskkill /F /PID 9999`,
		`kill 9999`,
		`kill -9 9999`,
		`kill -0 21424`,
		`pkill node`,
		`pkill -f "python.*http.server 8765"`,
		`killall node`,
		`Get-Process python | Stop-Process -Force`,
		`Get-Process | Where-Object { $_.Name -eq 'python' } | Stop-Process`,
		`Get-Process -Name python | Out-File kill.txt`,
		`wmic process where name='python.exe' get processid`,
		`[System.Diagnostics.Process]::GetProcessById(9999).Kill()`,
		`Get-CimInstance Win32_Process -Filter "ProcessId=9999" | Invoke-CimMethod -MethodName Terminate`,
		`rm -rf ./build`,
		`echo done`,
	}
	for _, cmd := range allowed {
		if selfKillText(cmd, testSelf) {
			t.Errorf("selfKillText(%q) = true, want false", cmd)
		}
	}
}

// TestSelfKillExplainUsesRunningProcess checks the policy entry point uses
// the real process identity: bash and bash_async refuse killing this test
// process by PID or by its image name, while ssh (which runs on the remote
// host) is not judged by the local self-protection rule.
func TestSelfKillExplainUsesRunningProcess(t *testing.T) {
	pid := os.Getpid()
	exe := "yy"
	if p, err := os.Executable(); err == nil && p != "" {
		exe = filepath.Base(p)
	}
	commands := []string{
		fmt.Sprintf("Stop-Process -Id %d -Force", pid),
		fmt.Sprintf("taskkill /F /PID %d", pid),
		fmt.Sprintf("kill -9 %d", pid),
		fmt.Sprintf("Stop-Process -Name %s", strings.TrimSuffix(strings.ToLower(exe), ".exe")),
		fmt.Sprintf("taskkill /F /IM %s", exe),
	}
	for _, tool := range []string{"bash", "bash_async"} {
		for _, cmd := range commands {
			p := Explain(tool, bashArgs(cmd))
			if p == nil || p.Code != "SELF_PROCESS_KILL" {
				t.Errorf("Explain(%s, %q) = %+v, want SELF_PROCESS_KILL", tool, cmd, p)
			}
		}
	}
	if p := Explain("ssh", bashArgs(fmt.Sprintf("kill -9 %d", pid))); p != nil {
		t.Errorf("Explain(ssh, kill local pid) = %+v, want nil: ssh runs on the remote host", p)
	}
}

// TestSelfKillEncodedPayloadRefused checks a self-kill hidden in a PowerShell
// -EncodedCommand payload is decoded and judged by the same rule.
func TestSelfKillEncodedPayloadRefused(t *testing.T) {
	script := fmt.Sprintf("Stop-Process -Id %d -Force", os.Getpid())
	units := utf16.Encode([]rune(script))
	raw := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(raw[i*2:], u)
	}
	cmd := "powershell -EncodedCommand " + base64.StdEncoding.EncodeToString(raw)
	p := Explain("bash", bashArgs(cmd))
	if p == nil || p.Code != "SELF_PROCESS_KILL" {
		t.Fatalf("Explain(bash, encoded self kill) = %+v, want SELF_PROCESS_KILL", p)
	}
}

// TestSelfKillDesktopTools covers the desktop surface: desktop_procs may not
// end yy's own PID (PID 4 stays DESKTOP_PROTECTED_PROCESS), and text typed
// into a terminal through desktop_keyboard is checked as a local command.
func TestSelfKillDesktopTools(t *testing.T) {
	pid := os.Getpid()
	kill, _ := json.Marshal(map[string]any{"action": "kill", "pid": pid})
	if p := Explain("desktop_procs", string(kill)); p == nil || p.Code != "SELF_PROCESS_KILL" {
		t.Fatalf("Explain(desktop_procs kill self) = %+v, want SELF_PROCESS_KILL", p)
	}
	kernel, _ := json.Marshal(map[string]any{"action": "kill", "pid": 4})
	if p := Explain("desktop_procs", string(kernel)); p == nil || p.Code != "DESKTOP_PROTECTED_PROCESS" {
		t.Fatalf("Explain(desktop_procs kill 4) = %+v, want DESKTOP_PROTECTED_PROCESS", p)
	}
	other, _ := json.Marshal(map[string]any{"action": "kill", "pid": 999999})
	if p := Explain("desktop_procs", string(other)); p != nil {
		t.Fatalf("Explain(desktop_procs kill other) = %+v, want nil", p)
	}
	typed, _ := json.Marshal(map[string]any{"action": "type", "text": fmt.Sprintf("Stop-Process -Id %d -Force", pid)})
	if p := Explain("desktop_keyboard", string(typed)); p == nil || p.Code != "SELF_PROCESS_KILL" {
		t.Fatalf("Explain(desktop_keyboard typed self kill) = %+v, want SELF_PROCESS_KILL", p)
	}
}
