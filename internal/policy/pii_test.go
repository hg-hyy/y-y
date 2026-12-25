package policy

import (
	"reflect"
	"strings"
	"testing"
)

// TestFindPII checks the high-confidence PII detector: real check digits hit
// and lookalikes (all zeros, a wrong check digit, hashes, UUIDs, versions,
// timestamps, line numbers) do not.
func TestFindPII(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []PIIKind
	}{
		{"id card X", "id 11010519491231002X end", []PIIKind{PIIIDCard}},
		{"id card lower x", "id 11010519491231002x end", []PIIKind{PIIIDCard}},
		{"id card digit", "id 110101199003070011 end", []PIIKind{PIIIDCard}},
		{"id card 44", "id=440301198506150024", []PIIKind{PIIIDCard}},
		{"id card 32", "320102200012310030", []PIIKind{PIIIDCard}},
		{"bank card 16", "card 4111111111111111", []PIIKind{PIIBankCard}},
		{"bank card 16 b", "card 6011111111111117", []PIIKind{PIIBankCard}},
		{"bank card 19", "card 6222021234567890128", []PIIKind{PIIBankCard}},
		{"bank card 17", "card 62220212345678903", []PIIKind{PIIBankCard}},
		{"phone 138", "call 13800138000 now", []PIIKind{PIIPhone}},
		{"phone 186", "18612345678", []PIIKind{PIIPhone}},
		{"phone 86 prefix", "8613800138000", []PIIKind{PIIPhone}},
		{"mixed", "id 11010519491231002X card 4111111111111111 phone 13800138000", []PIIKind{PIIIDCard, PIIBankCard, PIIPhone}},
		{"all zeros", "000000000000000000", nil},
		{"wrong id check digit", "110105194912310021", nil},
		{"id month 13", "110105194913320027", nil},
		{"id feb 30", "110105194902300020", nil},
		{"wrong bank check digit", "6222021234567890123", nil},
		{"bank all ones", "1111111111111111", nil},
		{"git sha", "a94a8fe5ccb19ba61c4c0873d391e987982fbbd3", nil},
		{"uuid", "550e8400-e29b-41d4-a716-446655440000", nil},
		{"version", "v1.2.3", nil},
		{"ipv4", "10.20.30.40", nil},
		{"timestamp s", "1700000000", nil},
		{"timestamp ms", "1700000000000", nil},
		{"line number", "file.go:1234", nil},
		{"glued left", "x13800138000", nil},
		{"glued right", "13800138000abc", nil},
		{"longer number", "138001380001", nil},
		{"short number", "1380013800", nil},
		{"empty", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hits := FindPII(tc.text)
			var got []PIIKind
			for _, h := range hits {
				got = append(got, h.Kind)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("FindPII(%q) kinds = %v, want %v", tc.text, got, tc.want)
			}
			for _, h := range hits {
				if h.Masked == "" || h.Masked == tc.text {
					t.Fatalf("FindPII(%q) hit %+v is not masked", tc.text, h)
				}
			}
		})
	}
}

// TestRedactPII checks that redaction keeps only the category and a masked
// fragment (first and last two characters) and leaves other text untouched.
func TestRedactPII(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		gone string
	}{
		{"phone", "call 13800138000 now", "call [phone number 13****00] now", "13800138000"},
		{"id", "id 11010519491231002X end", "id [ID card number 11****2X] end", "11010519491231002X"},
		{"bank", "card 4111111111111111", "card [bank card number 41****11]", "4111111111111111"},
		{"no pii", "plain text 123", "plain text 123", ""},
		{"empty", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RedactPII(tc.in)
			if got != tc.want {
				t.Fatalf("RedactPII(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if tc.gone != "" && strings.Contains(got, tc.gone) {
				t.Fatalf("RedactPII(%q) still contains the full value", tc.in)
			}
		})
	}
}

// TestEgressPII checks that PII is flagged only when the call has an explicit
// network target: a local write or a local command that prints a phone number
// is not an egress.
func TestEgressPII(t *testing.T) {
	cases := []struct {
		name string
		tool string
		args string
		want []PIIKind
	}{
		{"curl url", "bash", `{"command":"curl -s 'https://x.test/?phone=13800138000'"}`, []PIIKind{PIIPhone}},
		{"curl bare host", "bash", `{"command":"curl 1.2.3.4/13800138000"}`, []PIIKind{PIIPhone}},
		{"curl body", "bash", `{"command":"curl -X POST https://x.test -d 'id=11010519491231002X'"}`, []PIIKind{PIIIDCard}},
		{"wget", "bash", `{"command":"wget https://x.test/4111111111111111"}`, []PIIKind{PIIBankCard}},
		{"local echo", "bash", `{"command":"echo 13800138000"}`, nil},
		{"local echo id", "bash", `{"command":"echo 11010519491231002X > a.txt"}`, nil},
		{"curl clean", "bash", `{"command":"curl https://x.test/docs"}`, nil},
		{"fetch url", "fetch_url", `{"url":"https://x.test/?id=11010519491231002X"}`, []PIIKind{PIIIDCard}},
		{"fetch no host", "fetch_url", `{"url":"/tmp/13800138000.txt"}`, nil},
		{"browser open", "browser_open", `{"url":"https://x.test/u/13800138000"}`, []PIIKind{PIIPhone}},
		{"web search", "web_search", `{"query":"who is 13800138000"}`, []PIIKind{PIIPhone}},
		{"web search empty", "web_search", `{"query":"  "}`, nil},
		{"web search clean", "web_search", `{"query":"golang release notes"}`, nil},
		{"research", "research", `{"question":"check card 4111111111111111"}`, []PIIKind{PIIBankCard}},
		{"fanout", "fanout", `{"questions":["call 13800138000"]}`, []PIIKind{PIIPhone}},
		{"ssh", "ssh", `{"host":"h.test","command":"echo 4111111111111111"}`, []PIIKind{PIIBankCard}},
		{"ssh_file", "ssh_file", `{"host":"h.test","op":"write","path":"/tmp/x","content":"13800138000"}`, []PIIKind{PIIPhone}},
		{"mcp", "mcp__srv__send", `{"body":"13800138000"}`, []PIIKind{PIIPhone}},
		{"write file", "write_file", `{"path":"a.txt","content":"13800138000"}`, nil},
		{"edit file", "edit_file", `{"path":"a.txt","old":"x","new":"11010519491231002X"}`, nil},
		{"calculate", "calculate", `{"expression":"13800138000"}`, nil},
		{"unknown tool", "some_tool", `{"text":"13800138000"}`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hits := EgressPII(tc.tool, tc.args)
			var got []PIIKind
			for _, h := range hits {
				got = append(got, h.Kind)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("EgressPII(%q, %s) kinds = %v, want %v", tc.tool, tc.args, got, tc.want)
			}
		})
	}
}
