package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// PromptVersion hashes a prompt text into a short version id, so a change to
// the instructions changes the fingerprint.
func PromptVersion(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:6])
}

// Fingerprint hashes the case set (canonical JSON), the model name, the
// prompt version and the running implementation into a short id: runs with
// the same fingerprint are comparable, runs with another are not.
func Fingerprint(cases []Case, model, promptVersion string) string {
	return FingerprintFor(cases, model, promptVersion, "")
}

// FingerprintFor is Fingerprint with the judge model named too, so switching
// the judge to another model changes the fingerprint as well. The
// implementation identity (Go toolchain, module dependencies, tool table,
// tool schema version and platform) is always part of it, so an upgraded
// build cannot pass an old baseline.
func FingerprintFor(cases []Case, model, promptVersion, judgeModel string) string {
	return FingerprintVersion(cases, model, promptVersion, "", judgeModel)
}

// FingerprintVersion is FingerprintFor with the model version named too, so
// switching to another pinned model version gets its own fingerprint and
// baseline while the earlier version's baseline stays recorded for rollback.
func FingerprintVersion(cases []Case, model, promptVersion, modelVersion, judgeModel string) string {
	return fingerprintWith(cases, model, promptVersion, modelVersion, judgeModel, implementationInfo())
}

// fingerprintWith is the pure fingerprint computation over explicit inputs,
// so tests can vary the implementation identity without changing the build.
func fingerprintWith(cases []Case, model, promptVersion, modelVersion, judgeModel string, impl implInfo) string {
	sorted := append([]Case(nil), cases...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	raw, _ := json.Marshal(struct {
		Cases         []Case   `json:"cases"`
		Model         string   `json:"model"`
		ModelVersion  string   `json:"model_version,omitempty"`
		PromptVersion string   `json:"prompt_version"`
		JudgeModel    string   `json:"judge_model,omitempty"`
		Impl          implInfo `json:"impl"`
	}{sorted, model, modelVersion, promptVersion, judgeModel, impl})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}
