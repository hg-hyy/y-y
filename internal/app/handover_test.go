package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// handoverAnswer is a complete five-section answer for /handover tests.
const handoverAnswer = `## Objective
Ship the /handover command.

## Important Details
### 角色边界
Read and write inside the project folder; no network calls.

### 环境约定
Go project on Windows, approval mode auto.

### 可用工具链
read_file, write_file, edit_file, bash, rg.

## Work State
### Completed
The command is added.

### Active
Writing tests.

### Blocked
None.

## Next Move
1. Run go test ./internal/app and check it passes.

## Relevant Files
- internal/app/handover.go — the command.
`

// TestHandoverCommandWritesHandoverFile checks /handover asks the model once
// with the five-section prompt and the session facts, strips a code fence
// and writes handover.md in the project folder.
func TestHandoverCommandWritesHandoverFile(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "```markdown\n" + handoverAnswer + "```"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "add the handover command")
	sendTurn(t, tt, a, "/handover")
	raw, err := os.ReadFile(filepath.Join(dir, "handover.md"))
	if err != nil {
		t.Fatalf("/handover did not write handover.md: %v (notice %q)", err, lastReplyText(a))
	}
	doc := string(raw)
	for _, want := range []string{
		"# Handover", "## Objective", "Ship the /handover command.", "## Important Details",
		"### 角色边界", "### 环境约定", "### 可用工具链", "## Work State", "### Completed",
		"### Active", "### Blocked", "## Next Move", "## Relevant Files", "internal/app/handover.go",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("handover.md lacks %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "```") {
		t.Errorf("handover.md kept the code fence:\n%s", doc)
	}
	if notice := lastReplyText(a); !strings.Contains(notice, filepath.Join(dir, "handover.md")) {
		t.Errorf("/handover notice = %q, want the written path", notice)
	}
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (one turn and one handover)", got)
	}
	body := fm.bodyAt(1)
	if sys := systemTextOf(body); !strings.Contains(sys, "## Objective") || !strings.Contains(sys, "## Relevant Files") || !strings.Contains(sys, "handover") {
		t.Errorf("handover system prompt = %q, want the five-section template", sys)
	}
	users := strings.Join(userTextsOf(body), "\n")
	for _, want := range []string{"Session facts", "Working folder: " + dir, "Approval mode: auto", "Tools mounted:", "read_file", "add the handover command"} {
		if !strings.Contains(users, want) {
			t.Errorf("handover input lacks %q:\n%s", want, users)
		}
	}
}

// TestHandoverRefusesBadAnswerAndFailedCall checks an answer missing the
// sections or a failed call leaves an existing handover.md untouched.
func TestHandoverRefusesBadAnswerAndFailedCall(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "handover.md")
	if err := os.WriteFile(path, []byte("old handover\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "## Objective\nOnly one section."},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom","type":"invalid_request_error","code":"invalid"}}`},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "work")
	sendTurn(t, tt, a, "/handover")
	if notice := lastReplyText(a); !strings.Contains(notice, "Important Details") || !strings.Contains(notice, "was not written") {
		t.Errorf("bad answer notice = %q, want the missing sections", notice)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "old handover\n" {
		t.Errorf("bad answer changed handover.md: %q", raw)
	}
	sendTurn(t, tt, a, "/handover")
	if notice := lastReplyText(a); !strings.Contains(notice, "Could not write the handover") {
		t.Errorf("failed call notice = %q", notice)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "old handover\n" {
		t.Errorf("failed call changed handover.md: %q", raw)
	}
}

// TestHandoverRefusesWhenBusyEmptySideOrNoKey checks the command refuses
// without calling the model or writing a file in those cases.
func TestHandoverRefusesWhenBusyEmptySideOrNoKey(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendTurn(t, tt, a, "/handover")
	if notice := lastReplyText(a); !strings.Contains(notice, "Nothing to hand over yet") {
		t.Errorf("empty chat notice = %q", notice)
	}
	if fm.requests() != 0 {
		t.Fatalf("empty chat reached the model %d times", fm.requests())
	}
	sendTurn(t, tt, a, "hello")
	a.busy.Set(true)
	a.handoverCommand("/handover")
	a.busy.Set(false)
	if notice := lastReplyText(a); !strings.Contains(notice, "run is in flight") {
		t.Errorf("busy notice = %q", notice)
	}
	a.cur.side = true
	a.handoverCommand("/handover")
	a.cur.side = false
	if notice := lastReplyText(a); !strings.Contains(notice, "main chat") {
		t.Errorf("side chat notice = %q", notice)
	}
	a.cfg.APIKey = ""
	a.handoverCommand("/handover")
	if notice := lastReplyText(a); !strings.Contains(notice, "API key") {
		t.Errorf("no-key notice = %q", notice)
	}
	if fm.requests() != 1 {
		t.Errorf("model requests = %d, want only the hello turn", fm.requests())
	}
	if _, err := os.Stat(filepath.Join(dir, "handover.md")); err == nil {
		t.Fatal("a refused /handover wrote handover.md")
	}
}

// TestHandoverRedactsSecretsInDocument checks token shapes the model repeats
// are masked in handover.md while the Markdown layout stays intact.
func TestHandoverRedactsSecretsInDocument(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	answer := strings.Replace(handoverAnswer, "- internal/app/handover.go — the command.",
		"- internal/app/handover.go — the command.\n- used key sk-1234567890abcdef and postgres://user:hunter2@db.example/app", 1)
	_, baseURL := newFakeModel(t, modelTurn{text: "first answer"}, modelTurn{text: answer})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "work")
	sendTurn(t, tt, a, "/handover")
	raw, err := os.ReadFile(filepath.Join(dir, "handover.md"))
	if err != nil {
		t.Fatalf("/handover did not write handover.md: %v", err)
	}
	doc := string(raw)
	if strings.Contains(doc, "sk-1234567890abcdef") || strings.Contains(doc, "hunter2") {
		t.Errorf("handover.md kept a secret:\n%s", doc)
	}
	if !strings.Contains(doc, "[redacted]") {
		t.Errorf("handover.md lacks the redaction marker:\n%s", doc)
	}
	if !strings.Contains(doc, "\n\n## Next Move\n") || !strings.Contains(doc, "\n### Blocked\nNone.\n") {
		t.Errorf("handover.md lost its Markdown layout:\n%s", doc)
	}
}

// TestMissingHandoverSectionsAndTrim checks the section check tolerates
// heading depth and case, and long input keeps its head and newest tail.
func TestMissingHandoverSectionsAndTrim(t *testing.T) {
	if missing := missingHandoverSections(handoverAnswer); len(missing) != 0 {
		t.Errorf("complete answer reported missing %v", missing)
	}
	shallow := strings.ReplaceAll(handoverAnswer, "## ", "### ")
	if missing := missingHandoverSections(shallow); len(missing) != 0 {
		t.Errorf("deeper headings reported missing %v", missing)
	}
	if missing := missingHandoverSections("## Objective\nOnly this."); len(missing) != 4 {
		t.Errorf("partial answer missing = %v, want 4 sections", missing)
	}
	if got := stripHandoverFence("```markdown\n## Objective\n```"); got != "## Objective" {
		t.Errorf("stripHandoverFence = %q", got)
	}
	short := "short transcript"
	if trimHandoverInput(short) != short {
		t.Error("trimHandoverInput changed a short transcript")
	}
	long := "HEAD " + strings.Repeat("x", handoverMaxRunes) + " TAIL"
	got := trimHandoverInput(long)
	if n := len([]rune(got)); n > handoverMaxRunes {
		t.Errorf("trimmed input has %d runes, want at most %d", n, handoverMaxRunes)
	}
	if !strings.HasPrefix(got, "HEAD ") || !strings.HasSuffix(got, " TAIL") || !strings.Contains(got, "older messages omitted") {
		t.Errorf("trimmed input lost its head, tail or marker: %q...%q", got[:20], got[len(got)-20:])
	}
}
