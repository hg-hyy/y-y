//go:build !windows

package platform

import "errors"

// AddFirewallRule is only implemented for Windows: yy's remote host is the
// Windows window process, and other platforms open their firewall by hand.
func AddFirewallRule(int) error {
	return errors.New("adding a firewall rule is only supported on Windows")
}
