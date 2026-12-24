// Parsing of ~/.ssh/config for the ssh tool. The resolver itself lives in
// package policy so the network rules judge the host the ssh tool actually
// connects to, including HostName aliases.
package tools

import "yy/internal/policy"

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
	c := policy.SSHConfigFor(host)
	return sshConfigEntry{hostName: c.HostName, user: c.User, port: c.Port, identity: c.Identity}
}

// sshHostMatches reports whether any Host pattern matches host, honoring !
// negations.
func sshHostMatches(patterns, host string) bool {
	return policy.SSHHostMatches(patterns, host)
}
