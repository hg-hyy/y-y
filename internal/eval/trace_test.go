package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAppendTraceAndRead checks records round-trip through the chat's trace
// file in order, with every field kept.
func TestAppendTraceAndRead(t *testing.T) {
	dir := t.TempDir()
	first := TraceRecord{Method: "POST", Path: "/v1/chat/completions", Request: `{"model":"m"}`, Status: 200, ContentType: "text/event-stream", Response: "data: ok\n\n"}
	second := TraceRecord{Method: "POST", Path: "/v1/chat/completions", Request: `{"model":"m","n":2}`, Status: 500, Response: `{"error":"boom"}`}
	if err := AppendTrace(dir, first); err != nil {
		t.Fatal(err)
	}
	if err := AppendTrace(dir, second); err != nil {
		t.Fatal(err)
	}
	recs, err := ReadTrace(TracePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("records = %d, want 2", len(recs))
	}
	if recs[0].Request != first.Request || recs[0].Response != first.Response || recs[0].Status != 200 || recs[0].ContentType != first.ContentType {
		t.Errorf("first record = %+v, want %+v", recs[0], first)
	}
	if recs[1].Status != 500 || recs[1].Response != second.Response || recs[1].Path != "/v1/chat/completions" {
		t.Errorf("second record = %+v, want %+v", recs[1], second)
	}
	if recs[0].At.IsZero() {
		t.Error("first record has no timestamp")
	}
}

// TestAppendTraceLimitDropsOldest checks the cap drops whole records from
// the oldest end, keeps the newest ones intact and still keeps the newest
// record when that record alone is over the limit.
func TestAppendTraceLimitDropsOldest(t *testing.T) {
	dir := t.TempDir()
	limit := int64(400)
	for i := 0; i < 12; i++ {
		rec := TraceRecord{Request: strings.Repeat("q", 100), Status: 200, Response: "r"}
		rec.Request = rec.Request[:100-len(itoa(i))] + itoa(i)
		if err := appendTraceLimit(dir, rec, limit); err != nil {
			t.Fatal(err)
		}
	}
	path := TracePath(dir)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > limit {
		t.Fatalf("trace file is %d bytes, want at most %d", info.Size(), limit)
	}
	recs, err := ReadTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) < 1 || len(recs) > 4 {
		t.Fatalf("kept %d records, want 1..4", len(recs))
	}
	last := recs[len(recs)-1]
	if !strings.HasSuffix(last.Request, "11") {
		t.Errorf("newest record = %q, want the last appended one", last.Request)
	}
	if recs[0].Request == last.Request {
		t.Errorf("only the newest record survived: %d records kept", len(recs))
	}
	// A single record over the limit is still kept, never dropped.
	big := TraceRecord{Request: strings.Repeat("z", 1000), Status: 200}
	if err := appendTraceLimit(dir, big, limit); err != nil {
		t.Fatal(err)
	}
	recs, err = ReadTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Request != big.Request {
		t.Fatalf("after an oversized record: %d records, want just the oversized one", len(recs))
	}
}

// TestReadTraceSkipsDamagedLines checks a damaged line and blank lines are
// skipped while the good records around them are read, and a missing file
// reads as empty.
func TestReadTraceSkipsDamagedLines(t *testing.T) {
	dir := t.TempDir()
	path := TracePath(dir)
	data := `{"request":"one","status":200}` + "\n" + "not json\n" + "\n" + `{"request":"two","status":201}` + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	recs, err := ReadTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[0].Request != "one" || recs[1].Request != "two" {
		t.Fatalf("records = %+v, want the two good ones", recs)
	}
	recs, err = ReadTrace(TracePath(t.TempDir()))
	if err != nil || len(recs) != 0 {
		t.Fatalf("missing trace = %v, %v; want empty and no error", recs, err)
	}
}

// TestAppendTraceRejectsEmptyDir checks a record without a folder is an
// error rather than a write into the current directory.
func TestAppendTraceRejectsEmptyDir(t *testing.T) {
	if err := AppendTrace("", TraceRecord{Request: "x"}); err == nil {
		t.Fatal("AppendTrace with an empty dir succeeded, want an error")
	}
}

// TestTracePathsThatCannotBeUsed checks every trace helper reports an
// unusable path instead of writing elsewhere: a folder under a regular file,
// a trace path that is a directory, a trim of a missing file and a trim whose
// temp file cannot be written.
func TestTracePathsThatCannotBeUsed(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AppendTrace(filepath.Join(blocker, "sub"), TraceRecord{Request: "x"}); err == nil {
		t.Error("AppendTrace under a regular file succeeded, want an error")
	}

	dir := t.TempDir()
	if err := os.Mkdir(TracePath(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadTrace(TracePath(dir)); err == nil {
		t.Error("ReadTrace on a directory succeeded, want an error")
	}
	if err := AppendTrace(dir, TraceRecord{Request: "x"}); err == nil {
		t.Error("AppendTrace over a directory succeeded, want an error")
	}

	if err := trimTrace(filepath.Join(t.TempDir(), "missing.jsonl"), 10); err == nil {
		t.Error("trimTrace on a missing file succeeded, want an error")
	}

	dir2 := t.TempDir()
	path := TracePath(dir2)
	if err := os.WriteFile(path, []byte(strings.Repeat("a", 200)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := trimTrace(path, 50); err == nil {
		t.Error("trimTrace with a directory at its temp path succeeded, want an error")
	}
	if err := appendTraceLimit(dir2, TraceRecord{Request: strings.Repeat("b", 300)}, 50); err == nil {
		t.Error("appendTraceLimit with a directory at its temp path succeeded, want an error")
	}
}

// TestAppendTraceTinyLimitKeepsTwoRecords checks a limit smaller than one
// record still trims to the newest record, and that a limit that fits two
// records keeps them in their original order.
func TestAppendTraceTinyLimitKeepsTwoRecords(t *testing.T) {
	dir := t.TempDir()
	if err := appendTraceLimit(dir, TraceRecord{Request: strings.Repeat("q", 80), Status: 200}, 1); err != nil {
		t.Fatal(err)
	}
	recs, err := ReadTrace(TracePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Request != strings.Repeat("q", 80) {
		t.Fatalf("tiny limit kept %+v, want the one newest record", recs)
	}

	dir2 := t.TempDir()
	// Fixed timestamps keep every record the same width: time.Now() trims
	// trailing zeros in the fractional seconds, so record sizes could
	// otherwise vary by a byte or two and shift where the limit trims.
	at := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	if err := appendTraceLimit(dir2, TraceRecord{At: at, Request: "r0", Status: 200, Response: "ok"}, 0); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(TracePath(dir2))
	if err != nil {
		t.Fatal(err)
	}
	limit := 4*info.Size() + 2
	for i := 1; i < 5; i++ {
		rec := TraceRecord{At: at, Request: "r" + itoa(i), Status: 200, Response: "ok"}
		if err := appendTraceLimit(dir2, rec, limit); err != nil {
			t.Fatal(err)
		}
	}
	recs, err = ReadTrace(TracePath(dir2))
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[0].Request != "r3" || recs[1].Request != "r4" {
		t.Fatalf("kept %+v, want the newest two records in order", recs)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
