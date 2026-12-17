// The built-in rule tables behind the path rules: the floor (never
// overridable), the presets (caches and the workspace) and the user's own
// rules from ~/.yy/sandbox_rules.json.
package sandbox

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/yyhome"
)

type opVerdict struct {
	op Op
	v  Verdict
}

func allOps(v Verdict) []opVerdict {
	return []opVerdict{{OpRead, v}, {OpWrite, v}, {OpDelete, v}}
}

// floorRules are the built-in rules no user rule can override. The
// exceptions to a folder come before the folder itself because the first
// match wins.
func floorRules(root string) []Rule {
	var out []Rule
	add := func(id, pattern, note string, vs ...opVerdict) {
		for _, ov := range vs {
			out = append(out, Rule{ID: id, Path: pattern, Op: ov.op, Verdict: ov.v, Source: "floor", Note: note})
		}
	}
	// yy's own data folder: the default workspace and worktrees stay usable,
	// everything else in ~/.yy is off limits to tools in every mode.
	add("floor-yy-workspace", "~/.yy/workspace/**", "yy's default workspace",
		opVerdict{OpRead, Allow}, opVerdict{OpWrite, Allow}, opVerdict{OpDelete, Ask})
	add("floor-yy-worktrees", "~/.yy/worktrees/**", "yy's worktrees folder",
		opVerdict{OpRead, Allow}, opVerdict{OpWrite, Allow}, opVerdict{OpDelete, Ask})
	add("floor-yy-rules", "~/.yy/sandbox_rules.json", "the sandbox rules file", allOps(Deny)...)
	add("floor-yy-data", "~/.yy/**", "yy's own data folder", allOps(Deny)...)

	// SSH keys and credential folders. The public-key rule comes before the
	// private-key rule so id_*.pub is readable while id_* is not.
	add("floor-ssh-pub", "~/.ssh/*.pub", "SSH public key",
		opVerdict{OpRead, Allow}, opVerdict{OpWrite, Deny}, opVerdict{OpDelete, Deny})
	add("floor-ssh-key", "~/.ssh/id_*", "SSH private key", allOps(Deny)...)
	add("floor-ssh", "~/.ssh/**", "SSH folder",
		opVerdict{OpRead, Ask}, opVerdict{OpWrite, Deny}, opVerdict{OpDelete, Deny})
	add("floor-gnupg", "~/.gnupg/**", "GnuPG folder", allOps(Deny)...)
	add("floor-aws", "~/.aws/**", "AWS credentials", allOps(Deny)...)
	add("floor-azure", "~/.azure/**", "Azure credentials", allOps(Deny)...)
	add("floor-gcloud", "%APPDATA%/gcloud/**", "Google Cloud credentials", allOps(Deny)...)

	// Browser cookies and saved logins.
	add("floor-chrome-cookies", "%LOCALAPPDATA%/Google/Chrome/User Data/**/Cookies*", "browser cookies", allOps(Deny)...)
	add("floor-chrome-login", "%LOCALAPPDATA%/Google/Chrome/User Data/**/Login Data*", "browser saved logins", allOps(Deny)...)
	add("floor-edge-cookies", "%LOCALAPPDATA%/Microsoft/Edge/User Data/**/Cookies*", "browser cookies", allOps(Deny)...)
	add("floor-edge-login", "%LOCALAPPDATA%/Microsoft/Edge/User Data/**/Login Data*", "browser saved logins", allOps(Deny)...)

	// Persistence and system folders.
	add("floor-startup", "%APPDATA%/Microsoft/Windows/Start Menu/Programs/Startup/**", "the startup folder", allOps(Deny)...)
	systemReadOnly := func(id, dir, note string) {
		if strings.TrimSpace(dir) == "" {
			return
		}
		p := filepath.ToSlash(dir) + "/**"
		add(id, p, note, opVerdict{OpRead, Allow}, opVerdict{OpWrite, Deny}, opVerdict{OpDelete, Deny})
	}
	sysRoot := os.Getenv("SystemRoot")
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	systemReadOnly("floor-windows", sysRoot, "the Windows folder")
	pf := os.Getenv("ProgramFiles")
	if pf == "" {
		pf = `C:\Program Files`
	}
	systemReadOnly("floor-program-files", pf, "installed programs")
	pf86 := os.Getenv("ProgramFiles(x86)")
	if pf86 == "" {
		pf86 = `C:\Program Files (x86)`
	}
	systemReadOnly("floor-program-files-x86", pf86, "installed programs")
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	systemReadOnly("floor-programdata", pd, "shared program data")

	// Inside the workspace: git hooks and config, and the secrets file.
	if root != "" {
		r := filepath.ToSlash(root)
		add("floor-git-hooks", r+"/.git/hooks/**", "git hooks",
			opVerdict{OpRead, Allow}, opVerdict{OpWrite, Deny}, opVerdict{OpDelete, Deny})
		add("floor-git-config", r+"/.git/config", "the git config",
			opVerdict{OpRead, Allow}, opVerdict{OpWrite, Deny}, opVerdict{OpDelete, Deny})
		add("floor-dotenv", r+"/.env", "project secrets file", allOps(Ask)...)
		add("floor-dotenv-local", r+"/.env.*", "project secrets file", allOps(Ask)...)
	}
	return out
}

// presetRules are the built-in allows: rebuildable build output and the
// workspace folder itself. Delete inside the workspace still asks.
func presetRules(root string) []Rule {
	var out []Rule
	add := func(id, pattern, note string, v Verdict) {
		for _, ov := range allOps(v) {
			out = append(out, Rule{ID: id, Path: pattern, Op: ov.op, Verdict: ov.v, Source: "preset", Note: note})
		}
	}
	for _, p := range []string{
		"%TEMP%/**", "%TMP%/**", "%LOCALAPPDATA%/Temp/**",
		"%LOCALAPPDATA%/go-build/**", "%APPDATA%/go/**", "~/go/pkg/mod/**",
		"%LOCALAPPDATA%/npm-cache/**", "~/.npm/**", "~/.yarn/**", "~/.pnpm/**",
		"%LOCALAPPDATA%/pip/**", "%LOCALAPPDATA%/uv/**", "~/.conda/**",
		"~/.cargo/**", "~/.rustup/**",
		"~/.gradle/**", "~/.m2/**", "~/.nuget/**", "%LOCALAPPDATA%/NuGet/**",
	} {
		add("preset-cache", p, "a development cache", Allow)
	}
	if root != "" {
		r := filepath.ToSlash(root)
		for _, dir := range []string{"node_modules", "dist", "build"} {
			add("preset-build", r+"/"+dir+"/**", "rebuildable build output", Allow)
		}
		for _, ov := range []opVerdict{{OpRead, Allow}, {OpWrite, Allow}, {OpDelete, Ask}} {
			out = append(out, Rule{
				ID: "preset-workspace", Path: r + "/**", Op: ov.op, Verdict: ov.v,
				Source: "preset", Note: "the workspace folder",
			})
		}
	}
	return out
}

// userRuleFile is the shape of ~/.yy/sandbox_rules.json. User rules can make
// a path stricter or allow a path outside the workspace; they can never
// override a floor rule.
type userRuleFile struct {
	Rules []struct {
		ID      string `json:"id"`
		Path    string `json:"path"`
		Op      string `json:"op"`
		Verdict string `json:"verdict"`
		Note    string `json:"note"`
	} `json:"rules"`
}

func loadUserRules() []Rule {
	dir, err := yyhome.Dir()
	if err != nil || dir == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, "sandbox_rules.json"))
	if err != nil {
		return nil
	}
	var f userRuleFile
	if json.Unmarshal(data, &f) != nil {
		return nil
	}
	var out []Rule
	for i, r := range f.Rules {
		op, ok := parseOp(r.Op)
		if !ok {
			continue
		}
		v, ok := parseVerdict(r.Verdict)
		if !ok {
			continue
		}
		if strings.TrimSpace(r.Path) == "" {
			continue
		}
		id := strings.TrimSpace(r.ID)
		if id == "" {
			id = fmt.Sprintf("user-%d", i+1)
		}
		out = append(out, Rule{ID: id, Path: r.Path, Op: op, Verdict: v, Source: "user", Note: r.Note})
	}
	return out
}
