package platform

import (
	"strconv"
	"strings"
)

// FirewallRuleArgs is the netsh command line that lets phones on the same
// private subnet reach the remote-control port: inbound TCP, private profile
// only, from the local subnet only. Public networks are never opened.
func FirewallRuleArgs(port int) []string {
	p := strconv.Itoa(port)
	return []string{
		"advfirewall", "firewall", "add", "rule",
		"name=yy remote " + p,
		"dir=in", "action=allow", "protocol=TCP",
		"localport=" + p,
		"profile=private", "remoteip=localsubnet",
	}
}

// FirewallRuleCommand renders FirewallRuleArgs as a copyable command line.
func FirewallRuleCommand(port int) string {
	args := FirewallRuleArgs(port)
	out := make([]string, 0, len(args))
	for _, a := range args {
		if strings.ContainsAny(a, " \t") {
			a = `"` + a + `"`
		}
		out = append(out, a)
	}
	return "netsh " + strings.Join(out, " ")
}
