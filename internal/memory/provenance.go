// Hard-literal provenance: a memory note must not introduce concrete
// literals that never appeared in the material it was written from — ports,
// paths, error codes, version numbers and other numbers. A date, or a
// four-digit year within five years of now, is exempt so ordinary prose like
// "since 2024" still saves.
package memory

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// dateSlackYears is how far a four-digit year may be from now without
	// having to appear in the source text.
	dateSlackYears = 5
	// maxMissingLiterals bounds how many missing literals one error names.
	maxMissingLiterals = 6
)

var (
	// reWinPath matches a Windows drive path such as C:\Users\x\y.
	reWinPath = regexp.MustCompile(`(?i)\b[a-z]:\\[^\s"'\x60]+`)
	// reUnixPath matches an absolute, home or relative path of two or more
	// segments, such as /var/log/app.log, ~/.yy/x.json or ./src/main.go.
	reUnixPath = regexp.MustCompile(`(?:^|[\s"'(=\x60])((?:~|\.\.?)?/[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)+)`)
	// reRelPath matches a relative path with a file extension, such as
	// internal/app/agent.go, without matching prose pairs like TCP/IP.
	reRelPath = regexp.MustCompile(`\b[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)+\.[A-Za-z0-9]{1,8}\b`)
	// reIP matches an IPv4 address as a whole, before its dotted parts are
	// read as version numbers.
	reIP = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	// rePort matches :8080, localhost:3000 and port 5432 / port=5432.
	rePort = regexp.MustCompile(`(?i)(?::(\d{2,5})\b|\bport\s*[=:#]?\s*(\d{2,5})\b)`)
	// reErrCode matches error codes such as ECONNREFUSED, ERR_IPC_CHANNEL
	// and SQLITE_BUSY.
	reErrCode = regexp.MustCompile(`\b(?:ERR_[A-Z0-9_]+|E[A-Z]{2,}[A-Z0-9]*|[A-Z]{2,}_[A-Z0-9_]+)\b`)
	// reVersion matches a version number such as v2.3.1, 2.3 or 1.5.
	reVersion = regexp.MustCompile(`(?i)\bv?\d+\.\d+(?:\.\d+)?\b`)
	// reDate matches a date such as 2026-12-25, 2026/12/25 or 25.12.2026.
	reDate = regexp.MustCompile(`\b\d{4}[-/.]\d{1,2}[-/.]\d{1,2}\b|\b\d{1,2}[-/.]\d{1,2}[-/.]\d{2,4}\b`)
	// reNumber matches a remaining number.
	reNumber = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
)

// errCodeWords are all-caps words that look like error codes but are
// ordinary English; they are not checked.
var errCodeWords = map[string]bool{
	"END": true, "ERROR": true, "EACH": true, "ELSE": true, "EMPTY": true, "ENUM": true,
	"EVENT": true, "EVERY": true, "EXCEPT": true, "EXEC": true, "EXISTS": true,
	"NOTE": true, "TODO": true, "FIXME": true, "WARNING": true, "OK": true,
}

// VerifyProvenance refuses a memory body that states hard literals — ports,
// paths, error codes, version numbers, other numbers — absent from source,
// the material the note was written from (what the person typed and what
// tools returned). An empty source skips the check, because there is nothing
// to compare against. Dates and years within five years of now are exempt.
func VerifyProvenance(content, source string) error {
	missing := provenanceMissing(content, source, time.Now())
	if len(missing) == 0 {
		return nil
	}
	quoted := make([]string, len(missing))
	for i, m := range missing {
		quoted[i] = strconv.Quote(m)
	}
	verb := "do"
	if len(missing) == 1 {
		verb = "does"
	}
	return fmt.Errorf("the note states %s, which %s not appear in the conversation it was written from; quote the source exactly, drop the exact value, or let the person save it with /remember",
		strings.Join(quoted, ", "), verb)
}

// provenanceMissing lists the hard literals of content that do not appear in
// source. Dates and recent years are exempt; a literal already found inside
// a longer one (the digits of a path that is in the source) is not checked
// again.
func provenanceMissing(content, source string, now time.Time) []string {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	lowerSrc := strings.ToLower(source)
	slashSrc := strings.ReplaceAll(lowerSrc, "\\", "/")
	work := []byte(content)
	var missing []string
	add := func(lit string) {
		for _, m := range missing {
			if m == lit {
				return
			}
		}
		if len(missing) < maxMissingLiterals {
			missing = append(missing, lit)
		}
	}
	// mask runs check over every match of re, replaces the matched text with
	// spaces so later passes do not read it again, and records the literal
	// check names when it returns false. pick chooses which submatch is the
	// literal and the span to mask (0: the whole match, 1: the first group).
	mask := func(re *regexp.Regexp, pick int, check func(lit string) (string, bool)) {
		for _, loc := range re.FindAllSubmatchIndex(work, -1) {
			start, end := loc[0], loc[1]
			lit := string(work[start:end])
			if pick == 1 && len(loc) >= 4 && loc[2] >= 0 {
				lit = string(work[loc[2]:loc[3]])
			}
			lit = strings.TrimSpace(lit)
			if lit != "" {
				if reported, ok := check(lit); !ok {
					add(reported)
				}
			}
			for i := start; i < end; i++ {
				work[i] = ' '
			}
		}
	}
	inSource := func(lit string) bool {
		if strings.Contains(source, lit) {
			return true
		}
		norm := strings.ReplaceAll(strings.ToLower(lit), "\\", "/")
		return strings.Contains(slashSrc, norm)
	}
	// Dates go first: their digits are not numbers to check.
	mask(reDate, 0, func(string) (string, bool) { return "", true })
	mask(reIP, 0, func(lit string) (string, bool) { return lit, inSource(lit) })
	// A path stops at a trailing sentence mark: "/etc/x.conf." checks the
	// path without the period.
	pathOK := func(lit string) (string, bool) {
		trimmed := strings.TrimRight(lit, ".,;:)]}'\"")
		return trimmed, inSource(trimmed)
	}
	mask(reWinPath, 0, pathOK)
	mask(reUnixPath, 1, pathOK)
	mask(reRelPath, 0, pathOK)
	mask(rePort, 0, func(lit string) (string, bool) {
		digits := lit
		if i := strings.IndexAny(lit, "0123456789"); i >= 0 {
			digits = lit[i:]
		}
		return digits, strings.Contains(source, digits)
	})
	mask(reErrCode, 0, func(lit string) (string, bool) {
		if errCodeWords[lit] {
			return lit, true
		}
		return lit, strings.Contains(lowerSrc, strings.ToLower(lit))
	})
	mask(reVersion, 0, func(lit string) (string, bool) {
		if inSource(lit) {
			return lit, true
		}
		bare := strings.TrimLeft(lit, "vV")
		return lit, bare != lit && strings.Contains(source, bare)
	})
	mask(reNumber, 0, func(lit string) (string, bool) {
		if digitCount(lit) < 2 {
			return lit, true
		}
		if isRecentYear(lit, now) {
			return lit, true
		}
		return lit, strings.Contains(source, lit)
	})
	return missing
}

// digitCount counts the digits of a numeric literal.
func digitCount(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// isRecentYear reports whether lit is a four-digit year within dateSlackYears
// of now, which is exempt from the source check.
func isRecentYear(lit string, now time.Time) bool {
	if len(lit) != 4 || digitCount(lit) != 4 {
		return false
	}
	y, err := strconv.Atoi(lit)
	if err != nil || y < 1900 || y > 2100 {
		return false
	}
	d := y - now.Year()
	if d < 0 {
		d = -d
	}
	return d <= dateSlackYears
}
