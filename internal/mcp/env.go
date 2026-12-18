package mcp

import (
	"os"
	"sort"

	"yy/internal/tools"
)

// mergeEnv is the current environment (with credential variables scrubbed)
// with the server's own variables on top.
func mergeEnv(extra map[string]string) []string {
	env := tools.ScrubEnv(os.Environ())
	if len(extra) == 0 {
		return env
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env = append(env, k+"="+extra[k])
	}
	return env
}
