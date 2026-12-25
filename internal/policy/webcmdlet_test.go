package policy

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestWebCmdletPlaintextAndHosts pins down the PowerShell web cmdlets
// (Invoke-WebRequest, Invoke-RestMethod and their built-in aliases iwr, irm):
// both scheme-less targets and aliases must reach PlaintextHTTP and
// NetworkHosts, while https and switch/option values must not raise false
// positives.
func TestWebCmdletPlaintextAndHosts(t *testing.T) {
	cases := []struct {
		name      string
		cmd       string
		wantPT    string
		wantHosts []string
	}{
		{"iwr http ip", "iwr http://192.0.2.77/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"irm http ip", "irm http://192.0.2.77/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"iwr bare host path", "iwr denied.example/x", "denied.example", []string{"denied.example"}},
		{"irm bare host port", "irm 192.0.2.77:8080/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"full bare positional", "Invoke-WebRequest 192.0.2.77:8080/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"full bare domain", "Invoke-RestMethod denied.example/x", "denied.example", []string{"denied.example"}},
		{"Uri separate", "Invoke-WebRequest -Uri 192.0.2.77:8080/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"Uri equals", "Invoke-WebRequest -Uri=192.0.2.77:8080/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"Uri colon", "Invoke-WebRequest -Uri:192.0.2.77:8080/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"case insensitive", "IWR -URI 192.0.2.77:8080/x", "192.0.2.77", []string{"192.0.2.77"}},
		{"method and body skipped", "iwr -Uri denied.example -Method POST -Body hello", "denied.example", []string{"denied.example"}},
		{"wrapper powershell", `powershell -NoProfile -Command "iwr 192.0.2.77:8080/x"`, "192.0.2.77", []string{"192.0.2.77"}},
		{"https with numeric and method opts", "iwr https://example.com -TimeoutSec 5 -Method POST -Body ok", "", []string{"example.com"}},
		{"https with switches and outfile", "Invoke-WebRequest https://example.com -UseBasicParsing -OutFile out.html", "", []string{"example.com"}},
		{"uri ipv6 plaintext", "iwr -Uri http://[2001:db8::1]:8080/x", "2001:db8::1", []string{"2001:db8::1"}},
		{"loopback plain allowed", "iwr 127.0.0.1:8080/x", "", []string{"127.0.0.1"}},
		{"localhost plain allowed", "Invoke-RestMethod localhost:8080/x", "", []string{"localhost"}},
		{"no network target", "Write-Output hello", "", nil},
	}
	for _, tool := range []string{"bash", "bash_async"} {
		for _, tc := range cases {
			args, _ := json.Marshal(map[string]string{"command": tc.cmd})
			gotPT := PlaintextHTTP(tool, string(args))
			if gotPT != tc.wantPT {
				t.Errorf("%s %s: PlaintextHTTP = %q, want %q", tool, tc.name, gotPT, tc.wantPT)
			}
			gotHosts := NetworkHosts(tool, string(args))
			if len(gotHosts) == 0 && len(tc.wantHosts) == 0 {
				continue
			}
			if !reflect.DeepEqual(gotHosts, tc.wantHosts) {
				t.Errorf("%s %s: NetworkHosts = %q, want %q", tool, tc.name, gotHosts, tc.wantHosts)
			}
		}
	}
}
