package policy

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// urlPattern finds http(s) addresses in shell command text. A bracketed IPv6
// authority is matched as a whole so the port and path after it survive; for
// any other address the match stops at ']' so a URL inside [brackets] keeps
// its closing bracket out of the host.
var urlPattern = regexp.MustCompile(`(?i)\bhttps?://(?:\[[0-9a-f:.%]+\]|[^\s"'<>|&;)\]])(?:[^\s"'<>|&;)\]]*)`)

// networkProgramPattern finds the programs in shell command text that send a
// request or copy over the network; unlike ReachesNetwork it ignores a bare
// URL, so echoing an address is not judged as a network call.
var networkProgramPattern = regexp.MustCompile(
	`(?i)(\bcurl\b|\bwget\b|\binvoke-webrequest\b|\binvoke-restmethod\b|\biwr\b|\birm\b|\bnc\s|\bnetcat\b|\bscp\s|\bsftp\b|\bftp\s` +
		`|\bpython[0-9.]*\b|\bpy\b|\bnode\b|\bdeno\b|\bruby\b|\bphp\b|\bperl\b|\bpowershell\b|\bpwsh\b)`)

// NetworkHosts lists the hosts a tool call reaches: the address of fetch_url
// and browser_open, the remote host of ssh and ssh_file, and every host in a
// shell command's text (http(s) addresses plus the targets of transfer
// programs such as curl or wget). Domain rules match against these hosts.
func NetworkHosts(name, argsJSON string) []string {
	n := norm(name)
	switch n {
	case "fetch_url", "browser_open", "library_add":
		if h := hostOf(ReadJSONString(argsJSON, "url")); h != "" {
			return []string{h}
		}
		return nil
	case "ssh", "ssh_file":
		return sshHosts(ReadJSONString(argsJSON, "host"))
	}
	if IsShellCommandTool(n) {
		var out []string
		seen := map[string]bool{}
		for _, t := range shellTargets(commandText(argsJSON)) {
			if t.host != "" && !seen[t.host] {
				seen[t.host] = true
				out = append(out, t.host)
			}
		}
		return out
	}
	return nil
}

// sshHosts lists the hosts an ssh call reaches: the host written in the call
// (user@host, host:port and [v6]:port are understood) and, when it is a
// ~/.ssh/config alias, the HostName it resolves to, as resolveSSH does.
func sshHosts(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if at := strings.LastIndex(s, "@"); at > 0 {
		s = s[at+1:]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	h := NormalizeHost(s)
	if h == "" {
		return nil
	}
	out := []string{h}
	if c := SSHConfigFor(h); c.HostName != "" {
		if resolved := NormalizeHost(c.HostName); resolved != "" && resolved != h {
			out = append(out, resolved)
		}
	}
	return out
}

// NormalizeHost folds a host name or IP address to one spelling: lower case,
// no trailing dot, no IPv6 brackets and the canonical form of an IP literal,
// so 2001:0db8::1, [2001:db8::1] and 2001:db8::1 match one another.
func NormalizeHost(raw string) string {
	h := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	h = strings.TrimSuffix(h, ".")
	if ip := net.ParseIP(strings.Trim(h, "[]")); ip != nil {
		return ip.String()
	}
	return h
}

// hostOf returns the normalized host name of a URL, or "" when raw is not
// one.
func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return NormalizeHost(u.Hostname())
}

// PlaintextHTTP returns the host of a plain http:// address a call uses that
// is not loopback, or "" when every address uses https or stays on this
// computer. Only calls that reach the network are judged, so a printed URL
// in an echo is not refused. A transfer program's or PowerShell web cmdlet's
// scheme-less target (curl 1.2.3.4/x, iwr host:port/x, Invoke-WebRequest -Uri
// host:port/x) is plain http too.
func PlaintextHTTP(name, argsJSON string) string {
	n := norm(name)
	switch n {
	case "fetch_url", "browser_open", "library_add":
		raw := strings.TrimSpace(ReadJSONString(argsJSON, "url"))
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Scheme, "http") {
			return ""
		}
		host := NormalizeHost(u.Hostname())
		if host == "" || IsLoopbackHost(host) {
			return ""
		}
		return host
	default:
		if !IsShellCommandTool(n) || !networkProgramPattern.MatchString(commandText(argsJSON)) {
			return ""
		}
		for _, t := range shellTargets(commandText(argsJSON)) {
			if t.plaintext && t.host != "" && !IsLoopbackHost(t.host) {
				return t.host
			}
		}
		return ""
	}
}

// PlaintextURL reports whether a single address uses plain http to a host
// other than this computer. It is used by the network tools themselves as a
// second check before a request goes out.
func PlaintextURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "http") {
		return false
	}
	host := NormalizeHost(u.Hostname())
	return host != "" && !IsLoopbackHost(host)
}

// IsLoopbackHost reports whether host names this computer.
func IsLoopbackHost(host string) bool {
	h := NormalizeHost(host)
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(strings.Trim(h, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
