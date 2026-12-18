package policy

import (
	"reflect"
	"testing"
)

// TestNetworkHosts checks the hosts a call reaches for the network tools and
// shell commands, and that non-network tools have none.
func TestNetworkHosts(t *testing.T) {
	cases := []struct {
		name string
		tool string
		args string
		want []string
	}{
		{"fetch", "fetch_url", `{"url":"https://Example.com/a?b=1"}`, []string{"example.com"}},
		{"browser", "browser_open", `{"url":"http://sub.example.com:8080/x"}`, []string{"sub.example.com"}},
		{"ssh", "ssh", `{"host":"Host.Example.com","command":"ls"}`, []string{"host.example.com"}},
		{"curl", "bash", `{"command":"curl -s https://a.example/x && wget http://b.example/y"}`, []string{"a.example", "b.example"}},
		{"no url", "bash", `{"command":"echo hi"}`, nil},
		{"file tool", "read_file", `{"path":"x"}`, nil},
	}
	for _, tc := range cases {
		got := NetworkHosts(tc.tool, tc.args)
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: NetworkHosts = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestPlaintextHTTP checks plain http is flagged for non-loopback hosts and
// allowed for https and loopback addresses.
func TestPlaintextHTTP(t *testing.T) {
	cases := []struct {
		name string
		tool string
		args string
		want string
	}{
		{"fetch http", "fetch_url", `{"url":"http://example.com/x"}`, "example.com"},
		{"fetch https", "fetch_url", `{"url":"https://example.com/x"}`, ""},
		{"fetch loopback", "fetch_url", `{"url":"http://127.0.0.1:8080/x"}`, ""},
		{"fetch localhost", "fetch_url", `{"url":"http://localhost:3000"}`, ""},
		{"browser http", "browser_open", `{"url":"http://example.com"}`, "example.com"},
		{"curl http", "bash", `{"command":"curl http://example.com/x"}`, "example.com"},
		{"curl https", "bash", `{"command":"curl https://example.com/x"}`, ""},
		{"curl localhost", "bash", `{"command":"curl http://localhost:8080/x"}`, ""},
		{"echo url", "bash", `{"command":"echo http://example.com"}`, ""},
		{"fetch_url with http in path", "fetch_url", `{"url":"https://example.com/http://x"}`, ""},
	}
	for _, tc := range cases {
		if got := PlaintextHTTP(tc.tool, tc.args); got != tc.want {
			t.Errorf("%s: PlaintextHTTP = %q, want %q", tc.name, got, tc.want)
		}
	}
	if !PlaintextURL("http://example.com") || PlaintextURL("https://example.com") || PlaintextURL("http://127.0.0.1/x") {
		t.Error("PlaintextURL judged the sample addresses wrongly")
	}
}
