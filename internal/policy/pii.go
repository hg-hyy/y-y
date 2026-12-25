// Deterministic detection of high-confidence personal data leaving the
// computer: an 18-digit mainland ID card number (ISO 7064 MOD 11-2 check
// digit), a 16-19 digit bank card number (Luhn check) and an 11-digit
// mainland mobile number. Detection only fires when the call has an explicit
// network target (a transfer program or URL, an ssh target, a fetch URL, a
// web search, a research subagent or an MCP tool): writing a phone number to
// a local file or printing it in a local command is not an egress.
package policy

import (
	"strings"
	"time"
)

// PIIKind names a category of high-confidence personal data.
type PIIKind string

const (
	// PIIIDCard is an 18-digit mainland ID card number with a valid ISO 7064
	// MOD 11-2 check digit and a plausible birth date.
	PIIIDCard PIIKind = "id_card"
	// PIIBankCard is a 16-19 digit bank card number that passes the Luhn
	// check, has no leading zero and is not one repeated digit.
	PIIBankCard PIIKind = "bank_card"
	// PIIPhone is an 11-digit mainland mobile number in a current number
	// plan (1 followed by 3-9 and nine digits), optionally with an 86 or
	// +86 prefix.
	PIIPhone PIIKind = "phone"
)

// Label is the English category name used in approval reasons and audit
// details.
func (k PIIKind) Label() string {
	switch k {
	case PIIIDCard:
		return "ID card number"
	case PIIBankCard:
		return "bank card number"
	case PIIPhone:
		return "phone number"
	}
	return string(k)
}

// PIIHit is one detected PII value: its category and a masked fragment that
// keeps only the first two and last two characters.
type PIIHit struct {
	Kind   PIIKind
	Masked string
}

// String names the category and the masked fragment, never the full value.
func (h PIIHit) String() string {
	return h.Kind.Label() + " " + h.Masked
}

// piiSpan is one match in a text: byte offsets and the masked hit.
type piiSpan struct {
	start, end int
	hit        PIIHit
}

// maskPII keeps the first two and last two characters and masks the middle.
func maskPII(s string) string {
	r := []rune(s)
	if len(r) <= 4 {
		return "****"
	}
	return string(r[:2]) + "****" + string(r[len(r)-2:])
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isAlnumByte(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// FindPII returns the high-confidence PII values in text in the order they
// appear. A candidate is a maximal digit run that is not glued to a letter
// or digit on either side (so a run inside a git hash, a UUID or a longer
// number is not split out), plus an ID card's trailing X/x check digit.
func FindPII(text string) []PIIHit {
	spans := findPII(text)
	if len(spans) == 0 {
		return nil
	}
	out := make([]PIIHit, 0, len(spans))
	for _, sp := range spans {
		out = append(out, sp.hit)
	}
	return out
}

func findPII(text string) []piiSpan {
	var out []piiSpan
	for i := 0; i < len(text); {
		if !isDigit(text[i]) || (i > 0 && isAlnumByte(text[i-1])) {
			i++
			continue
		}
		j := i
		for j < len(text) && isDigit(text[j]) {
			j++
		}
		end := j
		if end < len(text) && isAlnumByte(text[end]) {
			// Only an ID card's check digit X/x may close a digit run; any
			// other trailing letter means this run is part of a larger token
			// such as a git hash or an identifier.
			if (text[end] == 'x' || text[end] == 'X') && end-i == 17 &&
				(end+1 >= len(text) || !isAlnumByte(text[end+1])) {
				end++
			} else {
				i = j
				continue
			}
		}
		if hit, ok := classifyPII(text[i:end]); ok {
			out = append(out, piiSpan{start: i, end: end, hit: hit})
		}
		i = end
	}
	return out
}

// classifyPII checks one maximal run against the three detectors in a fixed
// order: ID card, bank card, phone.
func classifyPII(run string) (PIIHit, bool) {
	if len(run) == 18 && validIDCard(run) {
		return PIIHit{Kind: PIIIDCard, Masked: maskPII(run)}, true
	}
	if len(run) >= 16 && len(run) <= 19 && validBankCard(run) {
		return PIIHit{Kind: PIIBankCard, Masked: maskPII(run)}, true
	}
	if validPhone(run) {
		return PIIHit{Kind: PIIPhone, Masked: maskPII(run)}, true
	}
	if len(run) == 13 && strings.HasPrefix(run, "86") && validPhone(run[2:]) {
		return PIIHit{Kind: PIIPhone, Masked: maskPII(run[2:])}, true
	}
	return PIIHit{}, false
}

// idWeights are the ISO 7064 MOD 11-2 weights for the first 17 digits.
var idWeights = [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}

// validIDCard reports whether s is an 18-character mainland ID card number
// with a valid ISO 7064 MOD 11-2 check digit and a real birth date.
func validIDCard(s string) bool {
	if len(s) != 18 {
		return false
	}
	for i := 0; i < 17; i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	last := s[17]
	if last == 'x' {
		last = 'X'
	}
	if last != 'X' && !isDigit(last) {
		return false
	}
	sum := 0
	for i := 0; i < 17; i++ {
		sum += int(s[i]-'0') * idWeights[i]
	}
	if last != "10X98765432"[sum%11] {
		return false
	}
	return validBirthDate(s[6:14])
}

// validBirthDate reports whether yyyymmdd is a real calendar date in
// 1900-2099.
func validBirthDate(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := 0; i < 8; i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	y := atoiDigits(s[0:4])
	m := atoiDigits(s[4:6])
	d := atoiDigits(s[6:8])
	if y < 1900 || y > 2099 || m < 1 || m > 12 || d < 1 || d > 31 {
		return false
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return t.Year() == y && int(t.Month()) == m && t.Day() == d
}

func atoiDigits(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// validBankCard reports whether s is a 16-19 digit bank card number that
// passes the Luhn check. A leading zero and a number made of one repeated
// digit (such as an all-zero placeholder) are rejected.
func validBankCard(s string) bool {
	if len(s) < 16 || len(s) > 19 || s[0] == '0' {
		return false
	}
	same := true
	for i := 1; i < len(s); i++ {
		if s[i] != s[0] {
			same = false
			break
		}
	}
	if same {
		return false
	}
	sum := 0
	for i := 0; i < len(s); i++ {
		d := int(s[len(s)-1-i] - '0')
		if i%2 == 1 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

// validPhone reports whether s is an 11-digit mainland mobile number: 1
// followed by 3-9 and nine digits.
func validPhone(s string) bool {
	if len(s) != 11 {
		return false
	}
	for i := 0; i < 11; i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return s[0] == '1' && s[1] >= '3' && s[1] <= '9'
}

// RedactPII replaces every high-confidence PII value in text with its
// category and masked fragment, e.g. "[phone number 13****00]". Text without
// PII is returned unchanged.
func RedactPII(text string) string {
	spans := findPII(text)
	if len(spans) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(text[last:sp.start])
		b.WriteString("[")
		b.WriteString(sp.hit.String())
		b.WriteString("]")
		last = sp.end
	}
	b.WriteString(text[last:])
	return b.String()
}

// EgressPII returns the high-confidence PII values a tool call would send to
// a network target. It reuses the shared egress target recognition
// (NetworkHosts, ReachesNetwork, commandText and hostOf) and returns nil for
// calls with no explicit network target, so local writes and local commands
// are never flagged.
func EgressPII(name, argsJSON string) []PIIHit {
	n := norm(name)
	text, ok := egressPayload(n, argsJSON)
	if !ok {
		return nil
	}
	return FindPII(text)
}

// egressPayload returns the text a call would send out and whether the call
// has an explicit network target.
func egressPayload(n, argsJSON string) (string, bool) {
	switch {
	case n == "ssh":
		// Everything in an ssh command is sent to the remote host.
		return commandText(argsJSON) + " " + ReadJSONString(argsJSON, "host"), true
	case n == "ssh_file":
		return argsJSON, true
	case IsShellCommandTool(n):
		// A shell command only egresses when it both looks like a network
		// sink and names a target host; echoing a phone number is local.
		if !ReachesNetwork(n, argsJSON) || len(NetworkHosts(n, argsJSON)) == 0 {
			return "", false
		}
		return commandText(argsJSON), true
	case n == "fetch_url" || n == "browser_open" || n == "library_add":
		if hostOf(ReadJSONString(argsJSON, "url")) == "" {
			return "", false
		}
		return argsJSON, true
	case n == "web_search":
		if strings.TrimSpace(ReadJSONString(argsJSON, "query")) == "" {
			return "", false
		}
		return argsJSON, true
	case n == "research" || n == "fanout":
		// The read-only subagent may search the web with its question.
		return argsJSON, true
	case strings.HasPrefix(n, "mcp__"):
		// An MCP tool runs on an external server.
		return argsJSON, true
	}
	return "", false
}
