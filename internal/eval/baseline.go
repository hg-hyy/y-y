// Baseline recording and case loading for the golden evaluation loop.

package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BaselineRun is the recorded verdicts of one fingerprint.
type BaselineRun struct {
	Fingerprint   string `json:"fingerprint"`
	Model         string `json:"model"`
	ModelVersion  string `json:"model_version,omitempty"`
	PromptVersion string `json:"prompt_version"`
	// ToolSchema is the tool schema version the run was recorded under.
	ToolSchema int               `json:"tool_schema,omitempty"`
	Cases      map[string]string `json:"cases"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

// BaselineFile keeps one BaselineRun per fingerprint, so changing the model
// or the prompt does not erase what was known good for another fingerprint.
type BaselineFile struct {
	Runs map[string]BaselineRun `json:"runs"`
}

// LoadBaseline reads a baseline file; a missing file is an empty baseline.
func LoadBaseline(path string) (*BaselineFile, error) {
	b := &BaselineFile{Runs: map[string]BaselineRun{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return b, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, b); err != nil {
		return nil, fmt.Errorf("baseline %s: %w", path, err)
	}
	if b.Runs == nil {
		b.Runs = map[string]BaselineRun{}
	}
	return b, nil
}

// Save writes the baseline file atomically.
func (b *BaselineFile) Save(path string) error {
	if b.Runs == nil {
		b.Runs = map[string]BaselineRun{}
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Lookup returns the baseline of a fingerprint, or nil.
func (b *BaselineFile) Lookup(fingerprint string) *BaselineRun {
	if b == nil {
		return nil
	}
	run, ok := b.Runs[fingerprint]
	if !ok {
		return nil
	}
	cp := run
	cp.Cases = make(map[string]string, len(run.Cases))
	for k, v := range run.Cases {
		cp.Cases[k] = v
	}
	return &cp
}

// Record folds a report into the baseline. A regressed case keeps the
// baseline's "pass" (a regression never overwrites what was known good), and
// other fingerprints' baselines are left untouched.
func (b *BaselineFile) Record(rep Report, now time.Time) {
	if b.Runs == nil {
		b.Runs = map[string]BaselineRun{}
	}
	run := b.Runs[rep.Fingerprint]
	if run.Cases == nil {
		run.Cases = map[string]string{}
	}
	run.Fingerprint = rep.Fingerprint
	run.Model = rep.Model
	run.ModelVersion = rep.ModelVersion
	run.PromptVersion = rep.PromptVersion
	run.ToolSchema = rep.ToolSchema
	for _, c := range rep.Cases {
		if c.Verdict == VerdictRegressed {
			// Keep the earlier pass: the regression is the signal, not the
			// new baseline.
			continue
		}
		run.Cases[c.ID] = c.Verdict
	}
	run.UpdatedAt = now
	b.Runs[rep.Fingerprint] = run
}

// LoadCases reads every *.json case in dir, sorted by id.
func LoadCases(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var cases []Case
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var c Case
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if strings.TrimSpace(c.ID) == "" {
			return nil, fmt.Errorf("%s: case has no id", e.Name())
		}
		if seen[c.ID] {
			return nil, fmt.Errorf("%s: duplicate case id %q", e.Name(), c.ID)
		}
		if strings.TrimSpace(c.Split) != "" {
			split, err := NormalizeSplit(c.Split)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", e.Name(), err)
			}
			c.Split = split
		}
		seen[c.ID] = true
		cases = append(cases, c)
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].ID < cases[j].ID })
	return cases, nil
}
