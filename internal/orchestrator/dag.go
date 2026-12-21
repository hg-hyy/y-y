package orchestrator

import (
	"fmt"
	"strings"
	"time"
)

// Plan is a decidable execution graph: a named set of task contracts whose
// DependsOn edges form a DAG. It is built by the fixed flows below (or by a
// test), validated before anything runs, and replayed by the scheduler layer
// by layer.
type Plan struct {
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
	Tasks  []Task `json:"tasks"`
}

// Validate checks the whole plan: every task contract holds, IDs are unique,
// every dependency exists and the dependency graph is acyclic.
func (p Plan) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("%w: plan has no name", ErrContract)
	}
	seen := make(map[string]bool, len(p.Tasks))
	for _, t := range p.Tasks {
		if err := t.Validate(); err != nil {
			return err
		}
		if seen[t.ID] {
			return fmt.Errorf("%w: duplicate task id %s", ErrContract, t.ID)
		}
		seen[t.ID] = true
	}
	for _, t := range p.Tasks {
		for _, dep := range t.DependsOn {
			if !seen[dep] {
				return fmt.Errorf("%w: task %s depends on unknown task %s", ErrContract, t.ID, dep)
			}
		}
	}
	if _, err := p.Layers(); err != nil {
		return err
	}
	return nil
}

// Layers returns the tasks grouped by dependency layer: layer 0 has no
// dependencies, layer N only depends on earlier layers. An error names the
// tasks left over by a cycle.
func (p Plan) Layers() ([][]string, error) {
	indeg := make(map[string]int, len(p.Tasks))
	for _, t := range p.Tasks {
		indeg[t.ID] = len(t.DependsOn)
	}
	done := make(map[string]bool, len(p.Tasks))
	var layers [][]string
	for len(done) < len(p.Tasks) {
		var layer []string
		for _, t := range p.Tasks {
			if done[t.ID] || indeg[t.ID] > 0 {
				continue
			}
			layer = append(layer, t.ID)
		}
		if len(layer) == 0 {
			var stuck []string
			for _, t := range p.Tasks {
				if !done[t.ID] {
					stuck = append(stuck, t.ID)
				}
			}
			return nil, fmt.Errorf("%w: dependency cycle among %s", ErrContract, strings.Join(stuck, ", "))
		}
		for _, id := range layer {
			done[id] = true
		}
		// Tasks unlocked by this layer become ready for the next one.
		for _, t := range p.Tasks {
			if done[t.ID] {
				continue
			}
			n := 0
			for _, dep := range t.DependsOn {
				if !done[dep] {
					n++
				}
			}
			indeg[t.ID] = n
		}
		layers = append(layers, layer)
	}
	return layers, nil
}

// Ready returns the IDs of tasks that are not yet completed and whose
// dependencies are all in completed, in plan order. The scheduler uses it as
// its dependency tracker.
func (p Plan) Ready(completed map[string]bool) []string {
	var ready []string
	for _, t := range p.Tasks {
		if completed[t.ID] {
			continue
		}
		ok := true
		for _, dep := range t.DependsOn {
			if !completed[dep] {
				ok = false
				break
			}
		}
		if ok {
			ready = append(ready, t.ID)
		}
	}
	return ready
}

// Task returns the task with the given id.
func (p Plan) Task(id string) (Task, bool) {
	for _, t := range p.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return Task{}, false
}

// Fixed flow names. yy keeps to a small set of decidable flows instead of a
// general planner.
const (
	FlowSingle       = "single_research"
	FlowFanout       = "parallel_research"
	FlowGatherVerify = "gather_verify"
)

// ResearchSpec is the contract of one research task in a fixed flow.
type ResearchSpec struct {
	ID           string
	Parent       string
	Objective    string
	Role         string
	InputRefs    []string
	AllowedTools []string
	Budget       Budget
	Deadline     time.Time
	Retries      int
}

// ResearchTask turns a spec into a task contract: the default role is
// researcher and the output must be a research report.
func (s ResearchSpec) ResearchTask() Task {
	role := strings.TrimSpace(s.Role)
	if role == "" {
		role = RoleResearcher
	}
	return Task{
		ID:           s.ID,
		Parent:       s.Parent,
		Role:         role,
		Objective:    s.Objective,
		InputRefs:    s.InputRefs,
		OutputSchema: "research/report",
		AllowedTools: s.AllowedTools,
		Budget:       s.Budget,
		Deadline:     s.Deadline,
		Retries:      s.Retries,
	}
}

// PlanSingle is the one-task flow: one research question, one contract.
func PlanSingle(parent string, spec ResearchSpec) Plan {
	t := spec.ResearchTask()
	if t.Parent == "" {
		t.Parent = parent
	}
	return Plan{Name: FlowSingle, Parent: parent, Tasks: []Task{t}}
}

// PlanFanout is the parallel flow: one independent research task per
// question, no dependencies between them.
func PlanFanout(parent string, specs []ResearchSpec) Plan {
	tasks := make([]Task, 0, len(specs))
	for _, s := range specs {
		t := s.ResearchTask()
		if t.Parent == "" {
			t.Parent = parent
		}
		tasks = append(tasks, t)
	}
	return Plan{Name: FlowFanout, Parent: parent, Tasks: tasks}
}

// PlanGatherVerify is the fan-out-then-verify flow: the research tasks run
// first, then one verifier task depends on all of them and cross-checks
// their reports. The verify task uses the verifier role and the first
// research spec's budget and deadline.
func PlanGatherVerify(parent string, specs []ResearchSpec) Plan {
	tasks := make([]Task, 0, len(specs)+1)
	var deps []string
	verify := Task{
		ID:           "verify",
		Parent:       parent,
		Role:         RoleVerifier,
		Objective:    "Cross-check the research reports, resolve conflicts and name what is still unverified.",
		OutputSchema: "research/report",
	}
	if len(specs) > 0 {
		verify.InputRefs = append([]string(nil), specs[0].InputRefs...)
		verify.AllowedTools = append([]string(nil), specs[0].AllowedTools...)
		verify.Budget = specs[0].Budget
		verify.Deadline = specs[0].Deadline
	}
	for _, s := range specs {
		t := s.ResearchTask()
		t.Parent = parent
		tasks = append(tasks, t)
		deps = append(deps, t.ID)
	}
	verify.DependsOn = deps
	tasks = append(tasks, verify)
	return Plan{Name: FlowGatherVerify, Parent: parent, Tasks: tasks}
}
