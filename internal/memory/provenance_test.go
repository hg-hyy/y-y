package memory

import (
	"strings"
	"testing"
	"time"
)

// TestProvenanceMissing checks the hard-literal provenance rules: ports,
// paths, error codes, version numbers and other numbers must appear in the
// source text; dates and years within five years of now are exempt.
func TestProvenanceMissing(t *testing.T) {
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		content string
		source  string
		want    []string
	}{
		{
			name:    "literals in source pass",
			content: "The server listens on port 8080 and logs to /var/log/yy/app.log (v2.3.1).",
			source:  "start it with --port 8080; logs go to /var/log/yy/app.log; release v2.3.1",
		},
		{
			name:    "port absent from source",
			content: "The server listens on port 8080.",
			source:  "the server listens on a port",
			want:    []string{"8080"},
		},
		{
			name:    "unix path absent from source",
			content: "Config lives at /etc/yy/config.json.",
			source:  "config is in the user profile",
			want:    []string{"/etc/yy/config.json"},
		},
		{
			name:    "windows path absent from source",
			content: `Cache is under C:\Users\yy\AppData\Local\yy.`,
			source:  "cache is in the profile",
			want:    []string{`C:\Users\yy\AppData\Local\yy`},
		},
		{
			name:    "windows path matches with other slashes",
			content: `Cache is under C:\Users\yy\cache.`,
			source:  "cache is under c:/users/yy/cache",
		},
		{
			name:    "relative path with extension absent",
			content: "The handler is internal/app/agent.go.",
			source:  "the handler is in the app package",
			want:    []string{"internal/app/agent.go"},
		},
		{
			name:    "prose pair is not a path",
			content: "The proxy speaks TCP/IP and user/tool notes.",
			source:  "the proxy speaks TCP/IP",
		},
		{
			name:    "error code absent from source",
			content: "It fails with ECONNREFUSED.",
			source:  "the connection is refused",
			want:    []string{"ECONNREFUSED"},
		},
		{
			name:    "error code matches case-insensitively",
			content: "It fails with ECONNREFUSED.",
			source:  "stderr: econnrefused",
		},
		{
			name:    "version absent from source",
			content: "Pin the tool to v2.3.1.",
			source:  "pin the tool to a release",
			want:    []string{"v2.3.1"},
		},
		{
			name:    "version matches without the v",
			content: "Pin the tool to v2.3.1.",
			source:  "release 2.3.1 is current",
		},
		{
			name:    "number absent from source",
			content: "The build takes 4500 ms.",
			source:  "the build is slow",
			want:    []string{"4500"},
		},
		{
			name:    "number in source passes",
			content: "The build takes 4500 ms.",
			source:  "timing: 4500 ms",
		},
		{
			name:    "dates and recent years are exempt",
			content: "Fixed on 2025-03-04; since 2024 the default changed.",
			source:  "no dates here",
		},
		{
			name:    "a far-off year is checked",
			content: "The project started in 1999.",
			source:  "the project is old",
			want:    []string{"1999"},
		},
		{
			name:    "single digits are not checked",
			content: "Use 2 workers for 3 jobs.",
			source:  "run a small pool",
		},
		{
			name:    "empty source skips the check",
			content: "Port 8080, /etc/x/y.conf, v1.2.3, ECONNREFUSED, 4500.",
			source:  "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := provenanceMissing(tc.content, tc.source, now)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("missing = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestVerifyProvenanceError checks the error names the missing literal and
// says where it should have come from.
func TestVerifyProvenanceError(t *testing.T) {
	err := VerifyProvenance("The service listens on port 8080.", "hello there")
	if err == nil {
		t.Fatal("VerifyProvenance accepted a literal absent from the source")
	}
	for _, want := range []string{`"8080"`, "does not appear", "/remember"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err.Error(), want)
		}
	}
	if err := VerifyProvenance("Be brief.", "hello there"); err != nil {
		t.Errorf("VerifyProvenance rejected a note with no literals: %v", err)
	}
}
