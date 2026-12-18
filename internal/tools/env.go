// Child process environments: every process yy starts for the model (the
// shell, MCP stdio servers) gets a scrubbed copy of the parent environment
// so a command like `env` cannot read API keys, tokens or passwords that the
// user exported in their own shell.
package tools

import "strings"

// envKeep lists variables that are passed through even when their name
// looks sensitive. SSH_AUTH_SOCK is a capability handle (a named pipe on
// Windows) rather than a secret, and git push over the agent needs it.
var envKeep = map[string]bool{
	"SSH_AUTH_SOCK": true,
}

// envSensitiveSegments are the upper-case name segments that mark a variable
// as carrying a credential.
var envSensitiveSegments = map[string]bool{
	"KEY":         true,
	"APIKEY":      true,
	"TOKEN":       true,
	"SECRET":      true,
	"PASSWORD":    true,
	"PASSWD":      true,
	"CREDENTIAL":  true,
	"CREDENTIALS": true,
	"AUTH":        true,
	"COOKIE":      true,
	"COOKIES":     true,
}

// envSensitiveSuffixes catch names whose segment is glued together, like
// DBPASSWORD or MYAPIKEY.
var envSensitiveSuffixes = []string{
	"KEY", "APIKEY", "TOKEN", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL", "CREDENTIALS",
}

// ScrubEnv returns a copy of env without credential-carrying variables:
// entries whose name has a sensitive segment (KEY, TOKEN, SECRET, PASSWORD,
// CREDENTIAL, AUTH, COOKIE, ...), except the few in envKeep. Variables are
// kept in their original order; entries without a name are dropped.
func ScrubEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if name == "" {
			continue
		}
		if !envKeep[strings.ToUpper(name)] && sensitiveEnvName(name) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// sensitiveEnvName reports whether name looks like it carries a credential.
func sensitiveEnvName(name string) bool {
	for _, seg := range strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || r == ' '
	}) {
		if envSensitiveSegments[seg] {
			return true
		}
		for _, suf := range envSensitiveSuffixes {
			if strings.HasSuffix(seg, suf) {
				return true
			}
		}
	}
	return false
}
