// Implementation identity for eval fingerprints: the Go toolchain, the
// module's dependency versions, the tool table hash, its schema version and
// the platform. A dependency, tool-table or tool-schema change must make a
// new fingerprint, so an old baseline cannot judge a new build's behaviour as
// pass.
package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"

	"yy/internal/toolsurface"
)

// implInfo is the implementation identity hashed into every fingerprint.
type implInfo struct {
	Go       string `json:"go"`
	Platform string `json:"platform"`
	Tools    string `json:"tools"`
	// Schema is toolsurface.SchemaVersion: bumping the tool schema version
	// invalidates every earlier baseline even when the tool names are the same.
	Schema int    `json:"schema,omitempty"`
	Deps   string `json:"deps"`
}

// implementationInfo reads the running build's identity. Missing build info
// still contributes the toolchain, platform and tool table.
func implementationInfo() implInfo {
	return implInfo{
		Go:       runtime.Version(),
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Tools:    toolSurfaceHash(),
		Schema:   toolsurface.SchemaVersion,
		Deps:     moduleDepsHash(),
	}
}

// toolSurfaceHash hashes the mounted tool names of the full surface, in
// mount order, so adding, removing or reordering a tool changes it.
func toolSurfaceHash() string { return toolsurface.SurfaceHash() }

// moduleDepsHash hashes the module dependency paths and versions the binary
// was built with, sorted so the map order of build info cannot move it.
func moduleDepsHash() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	deps := make([]string, 0, len(bi.Deps))
	for _, d := range bi.Deps {
		if d == nil {
			continue
		}
		deps = append(deps, d.Path+"@"+d.Version)
	}
	sort.Strings(deps)
	sum := sha256.Sum256([]byte(strings.Join(deps, "\n")))
	return hex.EncodeToString(sum[:8])
}
