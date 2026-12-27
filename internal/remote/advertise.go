package remote

import (
	"net"
	"strings"
)

// AdvertiseHost is the host a pairing URL should name for a listen address.
// A wildcard address (0.0.0.0, ::) and an empty host cannot be dialed by a
// phone, so the computer's LAN IPv4 address stands in for them; a specific
// address is kept as it is.
func AdvertiseHost(listen string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(listen))
	if err != nil {
		return hostOrEmpty(listen)
	}
	if host == "" {
		return lanIPv4()
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if ip != nil && ip.IsUnspecified() {
		return lanIPv4()
	}
	return host
}

func hostOrEmpty(s string) string {
	if i := strings.LastIndexByte(s, ':'); i > 0 && !strings.Contains(s, "://") {
		s = s[:i]
	}
	return strings.Trim(s, "[]")
}

// lanIPv4 picks this computer's private IPv4 address for a pairing URL: a
// 192.168/16 address first, then 10/8, then 172.16/12, skipping loopback,
// link-local and down interfaces. When there is no such address it falls
// back to any non-loopback IPv4, and finally to 127.0.0.1 so the URL still
// encodes (the settings card warns that the phone cannot reach loopback).
func lanIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	best, bestScore := "", 0
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			v4 := ip.To4()
			if v4 == nil {
				continue
			}
			score := 1
			switch {
			case v4[0] == 192 && v4[1] == 168:
				score = 4
			case v4[0] == 10:
				score = 3
			case v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31:
				score = 2
			}
			if score > bestScore {
				best, bestScore = v4.String(), score
			}
		}
	}
	if best != "" {
		return best
	}
	return "127.0.0.1"
}
