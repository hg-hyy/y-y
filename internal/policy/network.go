package policy

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// urlPattern finds http(s) addresses in shell command text.
var urlPattern = regexp.MustCompile(`(?i)\bhttps?://[^\s"'<>|&;)\]]+`)

// networkProgramPattern finds the programs in shell command text that send a
// request or copy over the network; unlike ReachesNetwork it ignores a bare
// URL, so echoing an address is not judged as a network call.
var networkProgramPattern = regexp.MustCompile(
	`(?i)(\bcurl\b|\bwget\b|invoke-webrequest|invoke-restmethod|\bnc\s|\bnetcat\b|\bscp\s|\bsftp\b|\bftp\s` +
		`|\bpython[0-9.]*\b|\bpy\b|\bnode\b|\bdeno\b|\bruby\b|\bphp\b|\bperl\b|\bpowershell\b|\bpwsh\b)`)

// NetworkHosts lists the hosts a tool call reaches: the address of fetch_url
// and browser_open, the remote host of ssh and ssh_file, and every http(s)
// address in a shell command's text. Domain rules match against these hosts.
func NetworkHosts(name, argsJSON string) []string {
	n := norm(name)
	switch n {
	case "fetch_url", "browser_open", "library_add":
		if h := hostOf(ReadJSONString(argsJSON, "url")); h != "" {
			return []string{h}
		}
		return nil
	case "ssh", "ssh_file":
		if h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(ReadJSONString(argsJSON, "host"))), "."); h != "" {
			return []string{h}
		}
		return nil
	}
	if IsShellCommandTool(n) {
		var out []string
		seen := map[string]bool{}
		for _, raw := range urlPattern.FindAllString(commandText(argsJSON), -1) {
			h := hostOf(raw)
			if h != "" && !seen[h] {
				seen[h] = true
				out = append(out, h)
			}
		}
		return out
	}
	return nil
}

// hostOf returns the lower-case host name of a URL, or "" when raw is not
// one.
func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// PlaintextHTTP returns the host of a plain http:// address a call uses that
// is not loopback, or "" when every address uses https or stays on this
// computer. Only calls that reach the network are judged, so a printed URL
// in an echo is not refused.
func PlaintextHTTP(name, argsJSON string) string {
	n := norm(name)
	var urls []string
	switch n {
	case "fetch_url", "browser_open", "library_add":
		if raw := strings.TrimSpace(ReadJSONString(argsJSON, "url")); raw != "" {
			urls = []string{raw}
		}
	default:
		if !IsShellCommandTool(n) || !networkProgramPattern.MatchString(commandText(argsJSON)) {
			return ""
		}
		urls = urlPattern.FindAllString(commandText(argsJSON), -1)
	}
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Scheme, "http") {
			continue
		}
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		if host == "" || IsLoopbackHost(host) {
			continue
		}
		return host
	}
	return ""
}

// PlaintextURL reports whether a single address uses plain http to a host
// other than this computer. It is used by the network tools themselves as a
// second check before a request goes out.
func PlaintextURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "http") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	return host != "" && !IsLoopbackHost(host)
}

// IsLoopbackHost reports whether host names this computer.
func IsLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(strings.Trim(h, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
