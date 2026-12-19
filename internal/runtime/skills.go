// The native skills provider: the framework's load_skill, read_skill_resource
// and run_skill_script tools, fed from the folders a chat offers. The app
// decides which folders a run sees (the person's always, the project's only
// when trusted) and how a skill script runs; this file wires the framework
// provider around those two callbacks.

package runtime

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	agentskills "github.com/microsoft/agent-framework-go/agent/skills"
	"github.com/microsoft/agent-framework-go/agent/skills/fsskills"

	yyskills "yy/internal/skills"
)

// SkillsOptions is what the skills provider needs from the app: the skill
// folders of the run's chat, in the order the context block lists them, and
// the runner for a skill's script.
type SkillsOptions struct {
	// Dirs returns the skill folders of the run's chat, the person's first
	// and the project's after (empty folders are skipped).
	Dirs func(ctx context.Context) []string
	// RunScript runs one script of a skill; nil uses the framework default.
	RunScript func(ctx context.Context, sk *agentskills.Skill, script *agentskills.Script, raw json.RawMessage) (any, error)
}

// skillFolderSource feeds the framework's skills provider from the skills a
// chat's folder offers. The provider calls it on every run with the run's
// context, so a run in another chat sees that chat's folder, and an untrusted
// project's skills stay out.
type skillFolderSource struct {
	dirs      func(ctx context.Context) []string
	runScript func(ctx context.Context, sk *agentskills.Skill, script *agentskills.Script, raw json.RawMessage) (any, error)
}

// Skills discovers the skills of the folders the run belongs to. The folders
// are walked in reverse: the framework keeps the first skill of a name, while
// the context block lets a project's skill replace the person's.
func (s skillFolderSource) Skills(ctx context.Context, _ agentskills.SourceContext) ([]*agentskills.Skill, error) {
	if s.dirs == nil {
		return nil, nil
	}
	dirs := s.dirs(ctx)
	var out []*agentskills.Skill
	for i := len(dirs) - 1; i >= 0; i-- {
		dir := strings.TrimSpace(dirs[i])
		if dir == "" {
			continue
		}
		opts := fsskills.SourceOptions{}
		if s.runScript != nil {
			opts.ScriptRunner = s.runScript
		}
		src := fsskills.NewSourceOptions(opts, os.DirFS(dir))
		found, err := src.Skills(ctx, agentskills.SourceContext{})
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}

// NewSkillsProvider makes the native skills provider: the model gets
// load_skill, read_skill_resource and run_skill_script, and the skills are
// listed in the instructions. A skill that turns off model invocation is left
// out, as it is in the context block; /NAME still works.
func NewSkillsProvider(opts SkillsOptions) *agentskills.ContextProvider {
	return agentskills.NewContextProvider(agentskills.ContextProviderOptions{
		SourceID: "yy-skills",
		Sources:  []agentskills.Source{skillFolderSource{dirs: opts.Dirs, runScript: opts.RunScript}},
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
