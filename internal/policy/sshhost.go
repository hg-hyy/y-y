package policy

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SSHConfig is what ~/.ssh/config says about one host: the options the ssh
// tool applies when it resolves an alias.
type SSHConfig struct {
	HostName string
	User     string
	Port     int
	Identity string
}

// SSHConfigFor reads ~/.ssh/config and returns the options set for host: a
// Host block matches by alias, hostname or glob pattern (with ! negation),
// global options before the first Host apply to every host, and the first
// value found for an option wins, as in OpenSSH. Both the ssh tool and the
// network policy use this resolver so they agree on the host actually
// contacted.
func SSHConfigFor(host string) SSHConfig {
	home, err := os.UserHomeDir()
	if err != nil || host == "" {
		return SSHConfig{}
	}
	data, err := os.ReadFile(filepath.Join(home, ".ssh", "config"))
	if err != nil {
		return SSHConfig{}
	}
	var out SSHConfig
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
			active = SSHHostMatches(value, host)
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
			if out.HostName == "" {
				out.HostName = sshFirstField(value)
			}
		case "user":
			if out.User == "" {
				out.User = sshFirstField(value)
			}
		case "port":
			if out.Port == 0 {
				if n, err := strconv.Atoi(sshFirstField(value)); err == nil && n > 0 {
					out.Port = n
				}
			}
		case "identityfile":
			if out.Identity == "" {
				out.Identity = value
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

// SSHHostMatches reports whether any Host pattern matches host, honoring !
// negations.
func SSHHostMatches(patterns, host string) bool {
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
