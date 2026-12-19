package app

import "strings"

// sandboxNetworkName normalizes the shell network setting: "block" turns on
// the proxy-based block, anything else is "allow".
func sandboxNetworkName(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "block") {
		return "block"
	}
	return "allow"
}

// shellNetworkBlocked reports whether sandboxed shell commands get the
// proxy-based network block.
func (c config) shellNetworkBlocked() bool {
	return sandboxNetworkName(c.SandboxNetwork) == "block"
}

// sandboxNetName is the human name of the shell network setting.
func sandboxNetName(v string) string {
	if sandboxNetworkName(v) == "block" {
		return tr("Blocked (proxy)", "阻断（代理）")
	}
	return tr("Allowed", "允许")
}
