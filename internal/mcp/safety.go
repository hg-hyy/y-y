// Safety checks for `yy mcp serve`: the folder it exposes must be a project
// folder, the chats it lists and reads must belong to that workspace, and
// every call is written to the audit trail.
package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"yy/internal/audit"
	"yy/internal/transcript"
)

// workspaceRoot checks that dir is a project folder the server may expose:
// an existing folder that is not a drive root, not the person's home folder
// and not a parent of it.
func workspaceRoot(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("no workspace folder")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	abs = resolvePath(abs)
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	if isVolumeRoot(abs) {
		return "", fmt.Errorf("%s is a drive root; point --workspace at one project folder", abs)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		h := resolvePath(home)
		if samePath(abs, h) {
			return "", fmt.Errorf("%s is your home folder; point --workspace at one project folder", abs)
		}
		if pathWithin(h, abs) {
			return "", fmt.Errorf("%s contains your home folder; point --workspace at one project folder", abs)
		}
	}
	return abs, nil
}

// resolvePath returns the real path when it exists, else the cleaned path.
func resolvePath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(real)
	}
	return filepath.Clean(p)
}

// isVolumeRoot reports whether p is a drive or filesystem root.
func isVolumeRoot(p string) bool {
	vol := filepath.VolumeName(p)
	rest := strings.TrimPrefix(filepath.Clean(p), vol)
	return rest == "" || rest == string(filepath.Separator)
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// pathWithin reports whether child is parent or inside it.
func pathWithin(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		rel = strings.ToLower(rel)
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// sessionInWorkspace reports whether a chat belongs to root: the folder,
// project or worktree it records is root or inside it. A chat without a
// recorded folder belongs to no workspace and stays private.
func sessionInWorkspace(m transcript.Meta, root string) bool {
	root = resolvePath(root)
	for _, p := range []string{m.Cwd, m.ProjectPath, m.Worktree} {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if pathWithin(resolvePath(p), root) {
			return true
		}
	}
	return false
}

// auditMCP records one MCP call in the audit trail; a failure is logged and
// never fails the call.
func auditMCP(typ, tool, action, detail string) {
	if err := audit.Append(audit.Entry{
		Type:   typ,
		Tool:   tool,
		Action: action,
		Detail: detail,
	}); err != nil {
		audit.Logf("%v", err)
	}
}

// mcpCallDetail summarizes the arguments of a tool call for the audit trail:
// the path, command, pattern or chat id, never file content.
func mcpCallDetail(name string, raw json.RawMessage) string {
	var probe struct {
		Path    string `json:"path"`
		Command string `json:"command"`
		Pattern string `json:"pattern"`
		ID      string `json:"id"`
	}
	_ = json.Unmarshal(raw, &probe)
	switch {
	case probe.Command != "":
		return "command: " + oneLine(probe.Command)
	case probe.Path != "":
		return "path: " + probe.Path
	case probe.Pattern != "":
		return "pattern: " + probe.Pattern
	case probe.ID != "":
		return "chat: " + probe.ID
	default:
		return name
	}
}
