package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestOverlongTokenWrapsInsideBubble checks a message holding a token too
// long for the bubble (an API key in an MCP config) breaks inside the bubble
// instead of running past its right edge, while ordinary prose and Chinese
// text keep the wrapping they had.
func TestOverlongTokenWrapsInsideBubble(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	key := "keen_6gyygjo7rp9e4fa7b9d2f2b40a346a76113bab33ef2afca655baa7c8d3e756675673a"
	msg := "安装这个mcp\n\n{\n  \"mcpServers\": {\n    \"keenable\": {\n      \"url\": \"https://api.keenable.ai/mcp\",\n      \"headers\": {\n        \"X-API-Key\": \"" + key + key + "\"\n      }\n    }\n  }\n}"
	a.turns.Peek()[0].text.Set(msg)
	a.turns.Peek()[1].done.Set(true)

	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	// The bubble is at most 520 DIPs wide; the long key must stay inside it.
	found := false
	for _, n := range tt.AccessAll() {
		if n.Role != ui.RoleText || !strings.Contains(n.Name, "keen_6gyy") {
			continue
		}
		found = true
		if n.Bounds.W > 520.5 {
			t.Fatalf("the bubble text is %v DIPs wide, past the bubble's 520 DIP limit: %+v", n.Bounds.W, n.Bounds)
		}
	}
	if !found {
		t.Fatal("no text node holds the message with the long key")
	}
}

// TestHasOverlongToken checks which messages need breaking between any two
// characters: runs longer than the bubble holds without a break chance.
func TestHasOverlongToken(t *testing.T) {
	key := "keen_6gyygjo7rp9e4fa7b9d2f2b40a346a76113bab33ef2afca655baa7c8d3e756675673a"
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"empty", "", false},
		{"short words", "the quick brown fox jumps over the lazy dog", false},
		{"key", "X-API-Key: " + key, true},
		{"long url", "https://example.com/" + strings.Repeat("segment/", 6), true},
		{"chinese prose", "这是一段没有空格的中文消息，默认换行会在任意两个汉字之间断开，不会溢出气泡。", false},
		{"chinese with a key", "密钥是 " + key + " 请收好", true},
		{"exactly at the limit", strings.Repeat("a", overlongTokenRunes), false},
		{"one past the limit", strings.Repeat("a", overlongTokenRunes+1), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasOverlongToken(tc.text); got != tc.want {
				t.Errorf("hasOverlongToken(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}
