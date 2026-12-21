package approval

import "testing"

func TestRiskForTiers(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name string
		args string
		want Risk
	}{
		{"read_file", `{"path":"a.txt"}`, RiskLow},
		{"calculate", `{"expression":"1+1"}`, RiskLow},
		{"write_file", `{"path":"a.txt","content":"x"}`, RiskMedium},
		{"edit_file", `{"path":"a.txt"}`, RiskMedium},
		{"bash", `{"command":"echo hi"}`, RiskMedium},
		{"bash", `{"command":"git push --force origin main"}`, RiskHigh},
		{"fetch_url", `{"url":"https://example.com"}`, RiskMedium},
		{"web_search", `{"query":"go"}`, RiskMedium},
		{"mcp__srv__tool", `{}`, RiskHigh},
		{"browser_eval", `{"script":"1"}`, RiskHigh},
		{"request_tools", `{"group":"s"}`, RiskHigh},
		{"desktop_click", `{}`, RiskHigh},
		{"ssh_file", `{"host":"h"}`, RiskHigh},
		{"ssh", `{"host":"h","command":"ls"}`, RiskHigh},
		{"memory_write", `{"scope":"global","name":"n","content":"c"}`, RiskMedium},
	}
	for _, tc := range cases {
		if got := RiskFor(tc.name, tc.args, root); got != tc.want {
			t.Errorf("RiskFor(%q, %s) = %s, want %s", tc.name, tc.args, got, tc.want)
		}
	}
}

func TestRiskString(t *testing.T) {
	if RiskLow.String() != "low" || RiskMedium.String() != "medium" || RiskHigh.String() != "high" {
		t.Fatalf("risk names = %q, %q, %q", RiskLow, RiskMedium, RiskHigh)
	}
}
