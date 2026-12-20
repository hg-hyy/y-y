//go:build windows

package platform

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// AddFirewallRule adds the private-subnet inbound rule for port. It needs an
// elevated yy process: netsh reports an error otherwise and nothing changes.
func AddFirewallRule(port int) error {
	cmd := exec.Command("netsh", FirewallRuleArgs(port)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}
