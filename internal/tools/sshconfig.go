// Parsing of ~/.ssh/config for the ssh tool and the SSH terminal: Host
// blocks, HostName, User, Port and IdentityFile.
package tools

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// sshConfigEntry is what ~/.ssh/config says about one host.
type sshConfigEntry struct {
	hostName string
	user     string
	port     int
	identity string
}

// sshConfigLookup reads ~/.ssh/config and returns the options set for host:
// a Host block matches by alias, hostname or glob pattern (with ! negation),
// global options before the first Host apply to every host, and the first
// value found for an option wins, as in OpenSSH.
func sshConfigLookup(host string) sshConfigEntry {
	home, err := os.UserHomeDir()
	if err != nil || host == "" {
		return sshConfigEntry{}
	}
	data, err := os.ReadFile(filepath.Join(home, ".ssh", "config"))
	if err != nil {
		return sshConfigEntry{}
	}
	var out sshConfigEntry
	active := true
	for _, raw := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value := splitSSHConfigLine(line)
		if key == "" {
			continue
		}
		switch strings.ToLower(key) {
		case "host":
			active = sshHostMatches(value, host)
			continue
		case "match":
			// Match blocks use criteria this resolver does not evaluate.
			active = false
			continue
		}
		if !active {
			continue
		}
		switch strings.ToLower(key) {
		case "hostname":
			if out.hostName == "" {
				out.hostName = sshFirstField(value)
			}
		case "user":
			if out.user == "" {
				out.user = sshFirstField(value)
			}
		case "port":
			if out.port == 0 {
				if n, err := strconv.Atoi(sshFirstField(value)); err == nil && n > 0 {
					out.port = n
				}
			}
		case "identityfile":
			if out.identity == "" {
				out.identity = value
			}
		}
	}
	return out
}

// splitSSHConfigLine splits "Key Value" or "Key=Value" and strips quotes.
func splitSSHConfigLine(line string) (string, string) {
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return line, ""
	}
	key := strings.TrimSpace(line[:i])
	value := strings.TrimSpace(strings.TrimLeft(line[i:], "= \t"))
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value
}

func sshFirstField(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// sshHostMatches reports whether any Host pattern matches host, honoring !
// negations.
func sshHostMatches(patterns, host string) bool {
	host = strings.ToLower(host)
	matched := false
	for _, p := range strings.Fields(patterns) {
		neg := strings.HasPrefix(p, "!")
		p = strings.TrimPrefix(p, "!")
		ok, err := filepath.Match(strings.ToLower(p), host)
		if err != nil {
			continue
		}
		if ok {
			if neg {
				return false
			}
			matched = true
		}
	}
	return matched
}
