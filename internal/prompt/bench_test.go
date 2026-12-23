package prompt

import (
	"testing"

	"yy/internal/toolsurface"
)

// BenchmarkDefaultInstructions measures building the default system prompt
// (core tool group only, no extra context), which runs for every new chat.
func BenchmarkDefaultInstructions(b *testing.B) {
	const transcript = `C:/Users/yy/.yy/sessions/s1/transcript.json`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = DefaultInstructions(toolsurface.Options{}, transcript)
	}
}

// BenchmarkFullInstructions measures the prompt with every tool group on.
func BenchmarkFullInstructions(b *testing.B) {
	on := true
	o := toolsurface.Options{
		Web: &on, Browser: &on, Desktop: &on, Memory: &on,
		Remote: &on, Script: &on, Install: &on, Research: &on, Library: &on,
		Windows: true,
	}
	const transcript = `C:/Users/yy/.yy/sessions/s1/transcript.json`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = DefaultInstructions(o, transcript)
	}
}
