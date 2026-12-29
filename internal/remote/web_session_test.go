package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestWebSessionTextFilters runs web/session.js in node (when available) and
// checks the phone page's session parser and display filters match the
// desktop: multi-line messages stay one message, and the <context> block,
// expanded @mention file blocks with the [yy] note, harness notes, archive
// pointers and follow-up suggestions never reach a bubble.
func TestWebSessionTextFilters(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js, err := os.ReadFile(filepath.Join("web", "session.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(js) + `
const assert = require("assert");
const raw = [
  "user: <context>ctx</context>\n\n@handover.md\n\nFile \x60handover.md\x60:\n\x60\x60\x60md\n# Handover\nsecret body\n\x60\x60\x60\n\n[yy] The person sent only the handover document.",
  "assistant: 这份文档概述了项目状态。\n\n请问你希望接下来做哪一步？",
  "user: [harness] turn 1 | context 1 tokens",
  "user: summarize this\n\nFile \x60notes.txt\x60:\n\x60\x60\x60txt\nsecret notes\n\x60\x60\x60",
  "assistant: [Summary] old stuff <compaction_archives>arch</compaction_archives>",
  "assistant: reply text\n<!-- yy:follow-ups -->\n- next step",
  "user: line one\nline two"
].join("\n");
const msgs = parseSessionText(raw);
assert.strictEqual(msgs.length, 7);
assert.strictEqual(cleanUserText(msgs[0].text), "@handover.md");
assert.strictEqual(cleanAssistantText(msgs[1].text), "这份文档概述了项目状态。\n\n请问你希望接下来做哪一步？");
assert.strictEqual(cleanUserText(msgs[2].text), "");
assert.strictEqual(cleanUserText(msgs[3].text), "summarize this");
assert.strictEqual(cleanAssistantText(msgs[4].text), "");
assert.strictEqual(cleanAssistantText(msgs[5].text), "reply text");
assert.strictEqual(cleanUserText(msgs[6].text), "line one\nline two");
assert.strictEqual(cleanUserText("@handover.md\n\n[yy] just a note"), "@handover.md\n\n[yy] just a note");
assert.strictEqual(cleanUserText("read it\nFile \x60doc.md\x60:\n\x60\x60\x60md\nbefore\n\n[yy] inside\n\x60\x60\x60"), "read it");
console.log("ok");
`
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("session.js checks failed: %v\n%s", err, out)
	}
}
