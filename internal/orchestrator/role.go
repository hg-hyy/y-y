package orchestrator

import (
	"strings"
)

// Role names the built-in roles of yy's delegated work. A role is the unit
// of per-role permissions and model: it fixes which tools its tasks may call
// (read-only by construction) and, when set, the model it runs on.
const (
	RoleResearcher  = "researcher"
	RoleVerifier    = "verifier"
	RoleSynthesizer = "synthesizer"
)

// Role is one role's contract: its name, what it is for, the tool set it may
// use, and an optional model override. A role is always read-only: yy has no
// writing role, so widening a role can never reach a writing tool.
type Role struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Tools       []string `json:"tools,omitempty"`
	Model       string   `json:"model,omitempty"`
	ReadOnly    bool     `json:"read_only,omitempty"`
}

// builtinRoles is the role registry. researcher is the full read-only set;
// verifier is narrower (it checks evidence, it does not browse memory);
// synthesizer has no tools at all because it only aggregates reports.
var builtinRoles = []Role{
	{
		Name:        RoleResearcher,
		Description: "Reads files, memory and the web and answers one self-contained question with a report.",
		Tools: []string{
			"read_file", "rg", "calculate", "now",
			"fetch_url", "web_search",
			"memory_read", "memory_search", "memory_list",
		},
		ReadOnly: true,
	},
	{
		Name:        RoleVerifier,
		Description: "Cross-checks reports against files and the web; names conflicts and what is still unverified.",
		Tools: []string{
			"read_file", "rg", "calculate", "now",
			"fetch_url", "web_search",
			"memory_read", "memory_search",
		},
		ReadOnly: true,
	},
	{
		Name:        RoleSynthesizer,
		Description: "Aggregates finished reports without calling any tool.",
		Tools:       nil,
		ReadOnly:    true,
	},
}

// RoleFor returns the built-in role with the given name.
func RoleFor(name string) (Role, bool) {
	for _, r := range builtinRoles {
		if r.Name == name {
			return r.clone(), true
		}
	}
	return Role{}, false
}

// Roles returns copies of every built-in role, in registry order.
func Roles() []Role {
	out := make([]Role, 0, len(builtinRoles))
	for _, r := range builtinRoles {
		out = append(out, r.clone())
	}
	return out
}

func (r Role) clone() Role {
	r.Tools = append([]string(nil), r.Tools...)
	return r
}

// ToolSet returns the role's tools as a lookup set.
func (r Role) ToolSet() map[string]bool {
	set := make(map[string]bool, len(r.Tools))
	for _, name := range r.Tools {
		set[name] = true
	}
	return set
}

// Allows reports whether the role may call the named tool.
func (r Role) Allows(tool string) bool {
	for _, name := range r.Tools {
		if name == tool {
			return true
		}
	}
	return false
}

// WithOverride applies a configured per-role override: a non-empty model
// replaces the role's model, and a non-empty tool list narrows the role's
// tools to the intersection (a tool outside the role's own set is ignored,
// so an override can only narrow permissions, never widen them).
func (r Role) WithOverride(model string, tools []string) Role {
	if m := strings.TrimSpace(model); m != "" {
		r.Model = m
	}
	if len(tools) > 0 {
		want := make(map[string]bool, len(tools))
		for _, t := range tools {
			want[strings.TrimSpace(t)] = true
		}
		var kept []string
		for _, t := range r.Tools {
			if want[t] {
				kept = append(kept, t)
			}
		}
		r.Tools = kept
	}
	return r
}

// AllowedTools returns the tools a task of this role may call: the role's
// own tools, narrowed to whitelist when whitelist is non-empty. The result
// keeps the role's order and never includes a tool the role lacks.
func AllowedTools(role Role, whitelist []string) []string {
	if len(whitelist) == 0 {
		return append([]string(nil), role.Tools...)
	}
	want := make(map[string]bool, len(whitelist))
	for _, t := range whitelist {
		want[strings.TrimSpace(t)] = true
	}
	var out []string
	for _, t := range role.Tools {
		if want[t] {
			out = append(out, t)
		}
	}
	return out
}
