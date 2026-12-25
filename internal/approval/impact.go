package approval

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/policy"
)

// ImpactKind names what a call does to the thing it touches: the operation
// part of "tool + operation + resource + validity" that a person needs to see
// before allowing it.
type ImpactKind string

const (
	ImpactCreate    ImpactKind = "create"
	ImpactOverwrite ImpactKind = "overwrite"
	ImpactEdit      ImpactKind = "edit"
	ImpactRead      ImpactKind = "read"
	ImpactOpen      ImpactKind = "open"
	ImpactCommand   ImpactKind = "command"
	ImpactFetch     ImpactKind = "fetch"
	ImpactSearch    ImpactKind = "search"
	ImpactOther     ImpactKind = "other"
)

// Impact is what a call will do in terms a person deciding on it needs: the
// kind of operation, the file, command, host or query it touches, where that
// lives, and whether the file already exists — a write then replaces it.
type Impact struct {
	Kind   ImpactKind
	Target string // file name, command line, host or search query
	Path   string // absolute file path, or the full address for a fetch
	Folder string // folder holding Path, or the working folder of a command
	Exists bool   // Path already exists on disk
}

// Impact works out what c will do, resolving a relative file path against
// root, the workspace the call runs in. High-confidence personal data in the
// command, query or address is masked like Call.Label.
func (c Call) Impact(root string) Impact {
	im := c.impact(root)
	im.Target = policy.RedactPII(im.Target)
	im.Path = policy.RedactPII(im.Path)
	return im
}

func (c Call) impact(root string) Impact {
	args := c.args()
	im := Impact{Kind: ImpactOther, Target: oneLine(c.Arguments, 200)}
	switch c.Name {
	case "write_file", "edit_file", "read_file", "open_artifact":
		p := strings.TrimSpace(args["path"])
		if p == "" {
			return im
		}
		if !filepath.IsAbs(p) && strings.TrimSpace(root) != "" {
			p = filepath.Join(root, p)
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		p = filepath.Clean(p)
		im.Path, im.Folder, im.Target = p, filepath.Dir(p), filepath.Base(p)
		if _, err := os.Stat(p); err == nil {
			im.Exists = true
		}
		switch c.Name {
		case "write_file":
			if im.Exists {
				im.Kind = ImpactOverwrite
			} else {
				im.Kind = ImpactCreate
			}
		case "edit_file":
			im.Kind = ImpactEdit
		case "read_file":
			im.Kind = ImpactRead
		default:
			im.Kind = ImpactOpen
		}
	case "bash", "bash_async":
		im.Kind, im.Target, im.Folder = ImpactCommand, oneLine(args["command"], 300), strings.TrimSpace(root)
	case "fetch_url", "browser_open":
		im.Kind = ImpactFetch
		if raw := strings.TrimSpace(args["url"]); raw != "" {
			im.Path = raw
			if u, err := url.Parse(raw); err == nil && u.Host != "" {
				im.Target = u.Host
			} else {
				im.Target = oneLine(raw, 200)
			}
		}
	case "web_search":
		im.Kind, im.Target = ImpactSearch, oneLine(args["query"], 200)
	}
	return im
}
