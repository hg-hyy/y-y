// Package webrobots reads robots.txt rules and keeps the crawl etiquette
// yy's page fetchers share: a robots.txt cache per host and a minimum gap
// between two page requests to the same host.
package webrobots

import "strings"

// Rules are the Allow/Disallow prefixes of every robots.txt group that
// names "*" (or yy).
type Rules struct {
	allow    []string
	disallow []string
}

// Parse keeps the rules of every group that names "*" (or yy).
func Parse(txt string) *Rules {
	r := &Rules{}
	var agents []string
	apply := false
	inRules := false
	for _, raw := range strings.Split(txt, "\n") {
		line := strings.TrimSpace(strings.SplitN(raw, "#", 2)[0])
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "user-agent":
			if inRules {
				agents, apply, inRules = nil, false, false
			}
			agents = append(agents, strings.ToLower(v))
			if v == "*" || strings.EqualFold(v, "yy") {
				apply = true
			}
		case "disallow", "allow":
			inRules = true
			if !apply || v == "" {
				continue
			}
			if k == "disallow" {
				r.disallow = append(r.disallow, v)
			} else {
				r.allow = append(r.allow, v)
			}
		default:
			inRules = true
		}
	}
	return r
}

// Disallowed reports whether p is blocked: the longest matching prefix wins,
// Allow on a tie or a longer Allow, and no match allows.
func (r *Rules) Disallowed(p string) bool {
	best, allow := 0, true
	for _, pre := range r.disallow {
		if strings.HasPrefix(p, pre) && len(pre) > best {
			best, allow = len(pre), false
		}
	}
	for _, pre := range r.allow {
		if strings.HasPrefix(p, pre) && len(pre) >= best {
			best, allow = len(pre), true
		}
	}
	return !allow
}
