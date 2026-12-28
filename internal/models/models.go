// Package models keeps the built-in table of model prices and context
// windows, and merges the person's models.json over it.
//
// Prices are in US dollars per million tokens. A models.json in the user's
// yy folder may add or override entries with the same shape, and may pin a
// model's version or mark it deprecated:
//
//	{
//	  "my-model": {"input": 0.5, "cached": 0.1, "output": 1.5, "context_window": 128000,
//	               "version": "2026-12"},
//	  "old-model": {"input": 1, "output": 2, "deprecated": true, "replaced_by": "my-model"}
//	}
package models

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"yy/internal/yyhome"
)

// Price is one model's price and context window.
type Price struct {
	// Input is the price per million uncached input tokens.
	Input float64 `json:"input"`
	// Cached is the price per million cached input tokens; zero means the
	// same as Input.
	Cached float64 `json:"cached,omitempty"`
	// Output is the price per million output tokens.
	Output float64 `json:"output"`
	// Context is the model's context window in tokens; zero means unknown.
	Context int `json:"context_window,omitempty"`
	// Version pins the model snapshot the entry stands for, such as a dated
	// model id or a release name. It is recorded with eval baselines so a run
	// on another version gets its own fingerprint while the earlier baseline
	// stays for rollback.
	Version string `json:"version,omitempty"`
	// Deprecated marks a model that should no longer be chosen for new chats.
	// yy still runs it but says so, and names ReplacedBy when one is set.
	Deprecated bool `json:"deprecated,omitempty"`
	// ReplacedBy names the model to use instead of a deprecated one.
	ReplacedBy string `json:"replaced_by,omitempty"`
}

// Table maps model names to their prices.
type Table map[string]Price

// builtin is the price table shipped with yy.
var builtin = Table{
	"gpt-4.1":      {Input: 2.00, Cached: 0.50, Output: 8.00, Context: 1047576},
	"gpt-4.1-mini": {Input: 0.40, Cached: 0.10, Output: 1.60, Context: 1047576},
	"gpt-4.1-nano": {Input: 0.10, Cached: 0.025, Output: 0.40, Context: 1047576},
	"gpt-4o":       {Input: 2.50, Cached: 1.25, Output: 10.00, Context: 128000},
	"gpt-4o-mini":  {Input: 0.15, Cached: 0.075, Output: 0.60, Context: 128000},
	"o3-mini":      {Input: 1.10, Cached: 0.55, Output: 4.40, Context: 200000},
	"gpt-5":        {Input: 1.25, Cached: 0.125, Output: 10.00, Context: 400000},
	"gpt-5-mini":   {Input: 0.25, Cached: 0.025, Output: 2.00, Context: 400000},
	// u2-flash is Unisound's MaaS model (maas-api.unisound.com/v1). Its
	// list prices are in CNY (¥0.6 input, ¥0.02 cached input, ¥1.2 output
	// per million tokens); they are converted here at about ¥7.2 per US
	// dollar. Its context window is 1M tokens.
	"u2-flash": {Input: 0.083, Cached: 0.0028, Output: 0.167, Context: 1000000},
	// DeepSeek's published list prices (api-docs.deepseek.com, Dec 2026), per
	// million tokens in USD, at the peak-hour rate so the cost meter never
	// under-counts against the real bill. deepseek-flash is served by
	// DeepSeek-V4.1-Flash (1M window); the retired v4-flash names are billed
	// the same, and deepseek-v4.1-flash is the id some gateways use for it.
	"deepseek-flash":               deepseekFlash,
	"deepseek-v4.1-flash":          deepseekFlash,
	"deepseek-v4-flash":            deepseekFlash,
	"deepseek-v4-flash-vision-exp": deepseekFlash,
	"deepseek-v4-pro":              {Input: 1.32, Cached: 0.044, Output: 3.96, Context: 1000000},
}

// deepseekFlash is the price of DeepSeek-V4.1-Flash (and its alias names).
var deepseekFlash = Price{Input: 0.30, Cached: 0.006, Output: 1.20, Context: 1000000}

// Builtin returns a copy of the built-in price table.
func Builtin() Table {
	t := make(Table, len(builtin))
	for name, p := range builtin {
		t[name] = p
	}
	return t
}

// Load returns the built-in table with the user's models.json merged over it.
// The file lives in the person's yy folder, %USERPROFILE%\.yy\models.json;
// one still at the old <user config dir>/yy/models.json is moved over first.
func Load() Table {
	path, err := yyhome.Resolve("models.json")
	if err != nil {
		return Builtin()
	}
	return LoadFile(path)
}

// LoadFile returns the built-in table with the file at path merged over it. A
// missing or unreadable file leaves the built-in table as it is.
//
// The parsed overrides are remembered per file until its size or modification
// time changes: opening a chat's transcript asks for the table every time, and
// reading and decoding models.json again on each switch is wasted work. Every
// call still returns a fresh table, so callers may keep or change it.
func LoadFile(path string) Table {
	t := Builtin()
	raw, ok := loadOverrides(path)
	if !ok {
		return t
	}
	for name, p := range raw {
		t[name] = p
	}
	return t
}

type overrideEntry struct {
	size int64
	mod  time.Time
	raw  map[string]Price
	ok   bool
}

var (
	overrideMu    sync.Mutex
	overrideCache = map[string]overrideEntry{}
)

// loadOverrides returns the normalized entries of path's models.json, from
// the cache while the file is unchanged.
func loadOverrides(path string) (map[string]Price, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	size, mod := fi.Size(), fi.ModTime()
	overrideMu.Lock()
	if e, hit := overrideCache[path]; hit && e.size == size && e.mod.Equal(mod) {
		overrideMu.Unlock()
		return e.raw, e.ok
	}
	overrideMu.Unlock()
	raw, ok := readOverrides(path)
	overrideMu.Lock()
	overrideCache[path] = overrideEntry{size: size, mod: mod, raw: raw, ok: ok}
	overrideMu.Unlock()
	return raw, ok
}

// readOverrides reads and normalizes path's model entries.
func readOverrides(path string) (map[string]Price, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var raw map[string]Price
	if err := json.Unmarshal(data, &raw); err != nil {
		// Also accept {"models": {...}}.
		var wrapper struct {
			Models map[string]Price `json:"models"`
		}
		if err := json.Unmarshal(data, &wrapper); err != nil || wrapper.Models == nil {
			return nil, false
		}
		raw = wrapper.Models
	}
	out := make(map[string]Price, len(raw))
	for name, p := range raw {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		p.Version = strings.TrimSpace(p.Version)
		p.ReplacedBy = strings.TrimSpace(p.ReplacedBy)
		out[name] = p
	}
	return out, true
}

// Lookup finds a model's price: exact name first, then ignoring case, then
// the longest name that is a prefix of model followed by "-" or ":" (so
// gpt-4.1-mini-2025-04-14 finds gpt-4.1-mini).
func (t Table) Lookup(model string) (Price, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return Price{}, false
	}
	if p, ok := t[model]; ok {
		return p, true
	}
	lower := strings.ToLower(model)
	for name, p := range t {
		if strings.ToLower(name) == lower {
			return p, true
		}
	}
	best := ""
	var bestPrice Price
	for name, p := range t {
		n := strings.ToLower(name)
		if strings.HasPrefix(lower, n+"-") || strings.HasPrefix(lower, n+":") {
			if len(n) > len(best) {
				best, bestPrice = n, p
			}
		}
	}
	if best != "" {
		return bestPrice, true
	}
	return Price{}, false
}

// Version returns the model snapshot its entry pins, or "" when the entry
// does not pin one.
func (t Table) Version(model string) string {
	if p, ok := t.Lookup(model); ok {
		return strings.TrimSpace(p.Version)
	}
	return ""
}

// Deprecation reports whether a model is marked deprecated, and the model
// its entry names as the replacement ("" when none is named).
func (t Table) Deprecation(model string) (replacedBy string, deprecated bool) {
	p, ok := t.Lookup(model)
	if !ok || !p.Deprecated {
		return "", false
	}
	return strings.TrimSpace(p.ReplacedBy), true
}

// ContextWindow is the model's context window in tokens, or 0 when unknown.
func (t Table) ContextWindow(model string) int {
	if p, ok := t.Lookup(model); ok {
		return p.Context
	}
	return 0
}

// micros converts a USD-per-million price to integer micro-dollars per
// million tokens, so costs stay exact to the micro-dollar.
func micros(price float64) int64 {
	return int64(math.Round(price * 1e6))
}

// CostMicros is the cost of one call in micro-dollars (millionths of a
// dollar). cached is the part of input that was served from cache. It
// reports false when the model has no price.
func (t Table) CostMicros(model string, input, cached, output int64) (int64, bool) {
	p, ok := t.Lookup(model)
	if !ok {
		return 0, false
	}
	if input < 0 {
		input = 0
	}
	if output < 0 {
		output = 0
	}
	if cached < 0 {
		cached = 0
	}
	if cached > input {
		cached = input
	}
	inPrice := micros(p.Input)
	cachedPrice := micros(p.Cached)
	if p.Cached == 0 {
		cachedPrice = inPrice
	}
	outPrice := micros(p.Output)
	sum := (input-cached)*inPrice + cached*cachedPrice + output*outPrice
	micro := (sum + 500_000) / 1_000_000
	return micro, true
}

// Cost is CostMicros in dollars. It reports false when the model has no
// price.
func (t Table) Cost(model string, input, cached, output int64) (float64, bool) {
	micro, ok := t.CostMicros(model, input, cached, output)
	if !ok {
		return 0, false
	}
	return float64(micro) / 1e6, true
}
