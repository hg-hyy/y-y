// Safety checks for `yy mcp serve`: the folder it exposes must be a project
// folder, the chats it lists and reads must belong to that workspace, and
// every call is written to the audit trail.
package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"yy/internal/audit"
	"yy/internal/transcript"
	"yy/internal/yyhome"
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

// SessionInWorkspace reports whether a chat belongs to root: the folder,
// project or worktree it records is root or inside it, or it works in its own
// per-chat folder under ~/.yy/chatspace while root is the default workspace
// (a chat without a project shares that workspace with the chats working in
// its shared root). A chat without a recorded folder belongs to no workspace
// and stays private. The remote chat search uses the same rule, so a chat is
// visible to the phone exactly when it is visible to `yy mcp serve`.
func SessionInWorkspace(id string, m transcript.Meta, root string) bool {
	root = resolvePath(root)
	for _, p := range []string{m.Cwd, m.ProjectPath, m.Worktree} {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if pathWithin(resolvePath(p), root) {
			return true
		}
	}
	def := defaultWorkspaceDir()
	return def != "" && samePath(root, resolvePath(def)) && perChatFolderInDefaultWorkspace(id, m.Cwd)
}

// defaultWorkspaceDir is the shared workspace root a chat without a project
// works in: %USERPROFILE%\.yy\workspace.
func defaultWorkspaceDir() string {
	root, err := yyhome.Dir()
	if err != nil || root == "" {
		return ""
	}
	return filepath.Join(root, "workspace")
}

// perChatFolderInDefaultWorkspace reports whether cwd is the chat's own
// working folder under ~/.yy/chatspace (or the legacy ~/.yy/workspaces): a
// direct child named for this chat (its name ends with "-<short id>"). Any
// other folder is not the chat's own.
func perChatFolderInDefaultWorkspace(id, cwd string) bool {
	cwd = strings.TrimSpace(cwd)
	if id == "" || cwd == "" {
		return false
	}
	base, err := yyhome.Dir()
	if err != nil || base == "" {
		return false
	}
	dir := resolvePath(cwd)
	for _, name := range []string{"chatspace", "workspaces"} {
		root := resolvePath(filepath.Join(base, name))
		if samePath(dir, root) || !samePath(filepath.Dir(dir), root) {
			continue
		}
		if strings.HasSuffix(strings.ToLower(filepath.Base(dir)), "-"+workspaceShortID(id)) {
			return true
		}
	}
	return false
}

// workspaceShortID is the folder-name short id of a chat's own working folder:
// the first six hex characters of the session id's SHA-256.
func workspaceShortID(sid string) string {
	sum := sha256.Sum256([]byte(sid))
	s := hex.EncodeToString(sum[:])
	if len(s) > 6 {
		s = s[:6]
	}
	return s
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
