package models

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// TestBuiltinCost checks the price arithmetic against a fake usage, with no
// tolerance: the result must be the exact micro-dollar amount.
func TestBuiltinCost(t *testing.T) {
	table := Builtin()
	cases := []struct {
		name   string
		model  string
		input  int64
		cached int64
		output int64
		// wantMicro is the expected cost in millionths of a dollar.
		wantMicro int64
	}{
		{
			// gpt-4.1-mini: input 0.40, cached 0.10, output 1.60 per 1M.
			// 800 uncached * 0.40 + 200 cached * 0.10 + 500 out * 1.60
			// = 320 + 20 + 800 = 1140 micro-dollars.
			name: "gpt-4.1-mini mixed", model: "gpt-4.1-mini",
			input: 1000, cached: 200, output: 500, wantMicro: 1140,
		},
		{
			name: "gpt-4.1-mini no cache", model: "gpt-4.1-mini",
			input: 1_000_000, cached: 0, output: 1_000_000, wantMicro: 2_000_000,
		},
		{
			name: "gpt-4o cached", model: "gpt-4o",
			input: 1_000_000, cached: 1_000_000, output: 0, wantMicro: 1_250_000,
		},
		{
			// cached is clamped to input: everything is cached, nothing uncached.
			name: "cached over input", model: "gpt-4.1",
			input: 1000, cached: 5000, output: 0, wantMicro: 500,
		},
		{
			name: "dated model name", model: "gpt-4.1-mini-2025-04-14",
			input: 1000, cached: 200, output: 500, wantMicro: 1140,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			micro, ok := table.CostMicros(tc.model, tc.input, tc.cached, tc.output)
			if !ok {
				t.Fatalf("model %q has no price", tc.model)
			}
			if micro != tc.wantMicro {
				t.Fatalf("cost = %d micro-dollars, want %d", micro, tc.wantMicro)
			}
			got, ok := table.Cost(tc.model, tc.input, tc.cached, tc.output)
			if !ok {
				t.Fatalf("model %q has no price", tc.model)
			}
			want := float64(tc.wantMicro) / 1e6
			if math.Abs(got-want) != 0 {
				t.Fatalf("cost = %v, want exactly %v", got, want)
			}
		})
	}
}

func TestUnknownModelHasNoPrice(t *testing.T) {
	table := Builtin()
	if _, ok := table.Cost("m", 100, 0, 100); ok {
		t.Fatal("unknown model got a price")
	}
	if w := table.ContextWindow("m"); w != 0 {
		t.Fatalf("unknown model context window = %d, want 0", w)
	}
	if w := table.ContextWindow("gpt-4.1-mini"); w != 1047576 {
		t.Fatalf("gpt-4.1-mini context window = %d", w)
	}
}

func TestModelsJSONOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "models.json")
	content := `{
		"my-model": {"input": 1, "cached": 0.25, "output": 2, "context_window": 64000},
		"gpt-4.1-mini": {"input": 0.5, "output": 3}
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	table := LoadFile(path)
	// my-model: 1M uncached at $1 + 1M out at $2 = $3 exactly.
	got, ok := table.Cost("my-model", 1_000_000, 0, 1_000_000)
	if !ok || got != 3.0 {
		t.Fatalf("my-model cost = %v (ok=%v), want 3", got, ok)
	}
	if w := table.ContextWindow("my-model"); w != 64000 {
		t.Fatalf("my-model context window = %d, want 64000", w)
	}
	// The override replaces the built-in entry: 1M in at 0.5 + 1M out at 3.
	got, ok = table.Cost("gpt-4.1-mini", 1_000_000, 0, 1_000_000)
	if !ok || got != 3.5 {
		t.Fatalf("overridden gpt-4.1-mini cost = %v (ok=%v), want 3.5", got, ok)
	}
	// Other built-in entries stay.
	if w := table.ContextWindow("gpt-4o"); w != 128000 {
		t.Fatalf("gpt-4o context window = %d, want 128000", w)
	}
}

func TestLoadFileMissingOrBadKeepsBuiltin(t *testing.T) {
	table := LoadFile(filepath.Join(t.TempDir(), "missing.json"))
	if got, ok := table.Cost("gpt-4.1-mini", 1000, 200, 500); !ok || got != 0.00114 {
		t.Fatalf("missing models.json cost = %v (ok=%v), want 0.00114", got, ok)
	}
	bad := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	table = LoadFile(bad)
	if _, ok := table.Cost("gpt-4.1-mini", 1, 0, 1); !ok {
		t.Fatal("a malformed models.json dropped the built-in table")
	}
}

// TestLoadUsesYYDirAndMovesLegacy checks Load reads %USERPROFILE%\.yy\models.json
// and moves a file still at the old <config dir>/yy/models.json there.
func TestLoadUsesYYDirAndMovesLegacy(t *testing.T) {
	home := t.TempDir()
	appdata := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", appdata)
	t.Setenv("XDG_CONFIG_HOME", appdata)

	legacyDir := filepath.Join(appdata, "yy")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(legacyDir, "models.json")
	if err := os.WriteFile(legacy, []byte(`{"m": {"input": 1, "output": 2}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	table := Load()
	if p, ok := table.Lookup("m"); !ok || p.Input != 1 || p.Output != 2 {
		t.Fatalf("models.Load did not read the moved models.json: %+v (ok=%v)", p, ok)
	}
	moved := filepath.Join(home, ".yy", "models.json")
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("models.json was not moved to %s: %v", moved, err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("old models.json is still there: %v", err)
	}
}

// TestU2FlashBuiltin checks Unisound's u2-flash ships with its 1M window and
// its CNY list prices converted to dollars, so the meter and automatic
// compaction measure against the real window without a models.json entry.
func TestU2FlashBuiltin(t *testing.T) {
	table := Builtin()
	if w := table.ContextWindow("u2-flash"); w != 1000000 {
		t.Fatalf("u2-flash context window = %d, want 1000000", w)
	}
	p, ok := table["u2-flash"]
	if !ok {
		t.Fatal("u2-flash is not in the built-in table")
	}
	if p.Input != 0.083 || p.Cached != 0.0028 || p.Output != 0.167 {
		t.Fatalf("u2-flash prices = %+v", p)
	}
	// 1M input at ¥0.6 and 1M output at ¥1.2, about $0.083 and $0.167.
	micro, ok := table.CostMicros("u2-flash", 1_000_000, 0, 1_000_000)
	if !ok || micro != 250000 {
		t.Fatalf("u2-flash cost = %d micro-dollars (ok %v), want 250000", micro, ok)
	}
}

// TestDeepSeekFlashBuiltin checks the DeepSeek V4.1 Flash names ship with their
// 1M window and published peak-hour prices, so the meter, the context window
// and the per-turn cost cap work for that model without a models.json entry.
func TestDeepSeekFlashBuiltin(t *testing.T) {
	table := Builtin()
	for _, name := range []string{"deepseek-flash", "deepseek-v4.1-flash", "deepseek-v4-flash", "deepseek-v4-flash-vision-exp"} {
		if w := table.ContextWindow(name); w != 1000000 {
			t.Fatalf("%s context window = %d, want 1000000", name, w)
		}
		// 1M uncached input at $0.30 + 1M output at $1.20 = $1.50.
		micro, ok := table.CostMicros(name, 1_000_000, 0, 1_000_000)
		if !ok || micro != 1_500_000 {
			t.Fatalf("%s cost = %d micro-dollars (ok %v), want 1500000", name, micro, ok)
		}
	}
	// 1M cached input on the pro model at $0.044 per million.
	if micro, ok := table.CostMicros("deepseek-v4-pro", 1_000_000, 1_000_000, 0); !ok || micro != 44_000 {
		t.Fatalf("deepseek-v4-pro cached input = %d (ok %v), want 44000", micro, ok)
	}
}

// TestVersionAndDeprecationMetadata checks models.json can pin a model's
// version and mark one deprecated with its replacement, that the metadata
// follows the same lookup rules as prices, and that built-in models carry
// neither unless the person's file says so.
func TestVersionAndDeprecationMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "models.json")
	content := `{
		"my-model": {"input": 1, "output": 2, "version": " 2026-12 "},
		"old-model": {"input": 1, "output": 2, "deprecated": true, "replaced_by": " my-model "},
		"retired-model": {"input": 1, "output": 2, "deprecated": true}
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	table := LoadFile(path)
	if got := table.Version("my-model"); got != "2026-12" {
		t.Fatalf("my-model version = %q, want 2026-12", got)
	}
	// A dated model name resolves to its entry, so it sees the same pin.
	if got := table.Version("my-model-2026-12-01"); got != "2026-12" {
		t.Fatalf("dated my-model version = %q, want 2026-12", got)
	}
	if got := table.Version("gpt-4.1-mini"); got != "" {
		t.Fatalf("unpinned model version = %q, want empty", got)
	}
	replacedBy, deprecated := table.Deprecation("old-model")
	if !deprecated || replacedBy != "my-model" {
		t.Fatalf("old-model deprecation = (%q, %v), want (my-model, true)", replacedBy, deprecated)
	}
	if replacedBy, deprecated := table.Deprecation("old-model-2025-01-01"); !deprecated || replacedBy != "my-model" {
		t.Fatalf("dated old-model deprecation = (%q, %v), want (my-model, true)", replacedBy, deprecated)
	}
	if replacedBy, deprecated := table.Deprecation("retired-model"); !deprecated || replacedBy != "" {
		t.Fatalf("retired-model deprecation = (%q, %v), want (\"\", true)", replacedBy, deprecated)
	}
	if _, deprecated := table.Deprecation("my-model"); deprecated {
		t.Fatal("a current model was reported deprecated")
	}
	if _, deprecated := table.Deprecation("not-listed"); deprecated {
		t.Fatal("an unknown model was reported deprecated")
	}
	for name := range Builtin() {
		if _, deprecated := table.Deprecation(name); deprecated {
			t.Fatalf("built-in model %s is deprecated without the person's file saying so", name)
		}
	}
}
