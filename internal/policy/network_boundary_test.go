package policy

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNetworkTargetsSegmentParsingAndGaps(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cases := []struct {
		name      string
		cmd       string
		wantPT    string
		wantHosts []string
	}{
		{"git http clone", "git clone http://192.0.2.77/repo.git", "192.0.2.77", []string{"192.0.2.77"}},
		{"git https clone", "git clone https://example.com/repo.git", "", []string{"example.com"}},
		{"ssh bare host", "ssh denied.example uptime", "", []string{"denied.example"}},
		{"ssh port user", "ssh -p 2222 user@denied.example ls", "", []string{"denied.example"}},
		{"ssh wrapped", `powershell -NoProfile -Command "ssh user@denied.example"`, "", []string{"denied.example"}},
		{"curl https via http proxy", "curl -s https://ok.example -x http://192.0.2.99:8080", "", []string{"ok.example"}},
		{"curl https with http body url", `curl -s https://ok.example/cb -d "url=http://192.0.2.99/hook"`, "", []string{"ok.example"}},
		{"iwr https with http proxy", "iwr https://example.com -Proxy http://192.0.2.99:8080", "", []string{"example.com"}},
		{"echo url stays non-network", "echo http://192.0.2.77/x", "", nil},
		{"python inline http still judged", `python -c "import urllib.request; urllib.request.urlopen('http://192.0.2.88/x')"`, "192.0.2.88", []string{"192.0.2.88"}},
	}
	for _, tc := range cases {
		args, _ := json.Marshal(map[string]string{"command": tc.cmd})
		if got := PlaintextHTTP("bash", string(args)); got != tc.wantPT {
			t.Errorf("%s: PlaintextHTTP = %q, want %q", tc.name, got, tc.wantPT)
		}
		gotHosts := NetworkHosts("bash", string(args))
		if len(gotHosts) == 0 && len(tc.wantHosts) == 0 {
			continue
		}
		if !reflect.DeepEqual(gotHosts, tc.wantHosts) {
			t.Errorf("%s: NetworkHosts = %q, want %q", tc.name, gotHosts, tc.wantHosts)
		}
	}
}
