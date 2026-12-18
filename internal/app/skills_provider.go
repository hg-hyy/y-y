package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	agentskills "github.com/microsoft/agent-framework-go/agent/skills"
	"github.com/microsoft/agent-framework-go/agent/skills/fsskills"

	"yy/internal/audit"
	"yy/internal/prompt"
	yyskills "yy/internal/skills"
	"yy/internal/tools"
)

// skillFolderSource feeds the framework's skills provider from the skills a
// chat's folder offers. The provider calls it on every run with the run's
// context, so a run in another chat sees that chat's folder, and an untrusted
// project's skills stay out.
type skillFolderSource struct {
	a *app
}

// Skills discovers the skills of the folder the run belongs to. The folders
// are walked in reverse: the framework keeps the first skill of a name, while
// the context block lets a project's skill replace the person's.
func (s skillFolderSource) Skills(ctx context.Context, _ agentskills.SourceContext) ([]*agentskills.Skill, error) {
	var c *conversation
	if t := turnFrom(ctx); t != nil {
		c = s.a.conversationOf(t)
	}
	f := s.a.folderFor(c)
	// A headless run has no turn; the run context names the folder instead.
	if rc := runFrom(ctx); rc != nil && rc.root != "" {
		f = folderInfo{cwd: rc.root, trusted: rc.trusted, gitRoot: tools.GitRoot(rc.root)}
	}
	dirs := prompt.SkillDirs(f.userSkills(), f.cwd, f.gitRoot, f.trusted)
	var out []*agentskills.Skill
	for i := len(dirs) - 1; i >= 0; i-- {
		dir := strings.TrimSpace(dirs[i])
		if dir == "" {
			continue
		}
		src := fsskills.NewSourceOptions(fsskills.SourceOptions{ScriptRunner: runSkillScript}, os.DirFS(dir))
		found, err := src.Skills(ctx, agentskills.SourceContext{})
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}

// newSkillsProvider makes the native skills provider: the model gets
// load_skill, read_skill_resource and run_skill_script, and the skills are
// listed in the instructions. A skill that turns off model invocation is left
// out, as it is in the context block; /NAME still works.
func newSkillsProvider(a *app) *agentskills.ContextProvider {
	return agentskills.NewContextProvider(agentskills.ContextProviderOptions{
		SourceID: "yy-skills",
		Sources:  []agentskills.Source{skillFolderSource{a: a}},
		SkillFilter: func(ctx context.Context, sk *agentskills.Skill, _ agentskills.SourceContext) bool {
			if sk == nil {
				return false
			}
			if sk.GetContent == nil {
				return true
			}
			content, err := sk.GetContent(ctx)
			if err != nil {
				return true
			}
			return yyskills.AllowsModel(content)
		},
		// A chat's folder can change from run to run, so the source is asked
		// every time instead of the first answer being kept.
		DisableCaching: true,
	})
}

// runSkillScript runs a skill's script: the skill's files are copied to a
// temporary folder and the script runs there, with the arguments as a JSON
// array of positional strings.
func runSkillScript(ctx context.Context, sk *agentskills.Skill, script *agentskills.Script, raw json.RawMessage) (any, error) {
	if sk == nil || script == nil {
		return nil, fmt.Errorf("skill and script are required")
	}
	var args []string
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("script arguments must be a JSON array of strings: %w", err)
		}
	}
	root, err := fsskills.FSFromSkill(sk)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "yy-skill-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := copyFS(root, dir); err != nil {
		return nil, err
	}
	scriptPath := filepath.Join(dir, filepath.FromSlash(script.Name))
	command, cmdArgs, err := scriptCommand(scriptPath, args)
	if err != nil {
		return nil, err
	}
	// A skill script gets its own timeout and a bounded output, like a shell
	// command: a runaway script is stopped with its children and a long
	// output is cut in the middle rather than flooding the context.
	res, err := tools.RunCommandWith(ctx, tools.RunOptions{
		Name:         command,
		Args:         cmdArgs,
		Dir:          dir,
		Timeout:      tools.DefaultScriptTimeout,
		MaxChars:     tools.DefaultScriptOutputChars,
		BlockProgram: programBlocker(),
	})
	if err != nil {
		return nil, err
	}
	for _, program := range res.Blocked {
		auditEventFor(ctx, audit.TypeFile, "run_skill_script", "refused", programBlockedReason(program))
	}
	if len(res.Blocked) > 0 {
		return nil, fmt.Errorf("%s; the script was stopped", programBlockedReason(res.Blocked[0]))
	}
	text := strings.TrimSpace(res.Output)
	if res.TimedOut {
		if text == "" {
			text = "no output"
		}
		return nil, fmt.Errorf("script timed out after %s and was stopped with its child processes: %s", tools.DefaultScriptTimeout, text)
	}
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return nil, fmt.Errorf("script execution failed: %s", text)
	}
	if res.Code != 0 {
		if text == "" {
			text = fmt.Sprintf("exit status %d", res.Code)
		}
		return nil, fmt.Errorf("script execution failed ([exit %d]): %s", res.Code, text)
	}
	if text == "" {
		return "(no output)", nil
	}
	return text, nil
}

// copyFS copies a skill's files into a folder of their own.
func copyFS(root fs.FS, destination string) error {
	return fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		target := filepath.Join(destination, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// scriptCommand says how a script runs, by its extension.
func scriptCommand(scriptPath string, args []string) (string, []string, error) {
	switch strings.ToLower(filepath.Ext(scriptPath)) {
	case ".py":
		return "python", append([]string{scriptPath}, args...), nil
	case ".js":
		return "node", append([]string{scriptPath}, args...), nil
	case ".sh":
		return "bash", append([]string{scriptPath}, args...), nil
	case ".ps1":
		return "pwsh", append([]string{scriptPath}, args...), nil
	default:
		return "", nil, fmt.Errorf("unsupported script type %q", filepath.Ext(scriptPath))
	}
}
