package app

import (
	"context"
	"encoding/base64"
	"iter"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

// TestShotMiddlewareAttachesPictureOnce checks the provider hook adds a user
// message with the picture after the tool results, leaves the original
// messages alone, and attaches the picture only on the first call.
func TestShotMiddlewareAttachesPictureOnce(t *testing.T) {
	a := &app{shots: newShotStore()}
	raw := testPNG(t, 4, 3)
	a.shots.put("call_1", &shot{
		Data: raw, MediaType: "image/png", Name: "shot.png", W: 4, H: 3, Note: "A picture of the page",
	})
	msgs := []*message.Message{
		{Role: message.RoleUser, Contents: []message.Content{&message.TextContent{Text: "take a look"}}},
		{Role: message.RoleTool, Contents: []message.Content{&message.FunctionResultContent{CallID: "call_1", Result: "Took a screenshot."}}},
	}
	hooks := a.shotMiddleware().Hooks()
	var seen [][]*message.Message
	next := func(_ context.Context, in []*message.Message, _ ...agent.Option) iter.Seq2[*agent.ResponseUpdate, error] {
		seen = append(seen, in)
		return func(func(*agent.ResponseUpdate, error) bool) {}
	}
	for range hooks.Provider(next, context.Background(), msgs) {
	}
	if len(seen) != 1 || len(seen[0]) != len(msgs)+1 {
		t.Fatalf("provider got %d calls with %d messages, want one call with %d", len(seen), len(seen[0]), len(msgs)+1)
	}
	if len(msgs) != 2 {
		t.Fatalf("the original messages changed: %d", len(msgs))
	}
	last := seen[0][len(seen[0])-1]
	if last.Role != message.RoleUser || len(last.Contents) != 2 {
		t.Fatalf("attached message = %+v, want a user message with a note and an image", last)
	}
	text, ok := last.Contents[0].(*message.TextContent)
	if !ok || text.Text != "A picture of the page" {
		t.Errorf("picture note = %+v", last.Contents[0])
	}
	img, ok := last.Contents[1].(*message.DataContent)
	if !ok || img.MediaType != "image/png" || img.Data != base64.StdEncoding.EncodeToString(raw) {
		t.Errorf("picture content = %+v", last.Contents[1])
	}

	// The picture was handed over once: a later step with the same tool
	// result does not carry it again.
	seen = nil
	for range hooks.Provider(next, context.Background(), msgs) {
	}
	if len(seen[0]) != len(msgs) {
		t.Fatalf("second call got %d messages, want %d", len(seen[0]), len(msgs))
	}
}

// TestShotFunctionHookPassesCallID checks the function hook gives the tool's
// context the call ID the provider hook later matches the tool result by.
func TestShotFunctionHookPassesCallID(t *testing.T) {
	a := &app{shots: newShotStore()}
	hooks := a.shotMiddleware().Hooks()
	inv := &agent.FunctionInvocationContext{CallID: "call_7"}
	got := ""
	_, err := hooks.Function(func(ctx context.Context) (any, error) {
		got = shotCallID(ctx)
		return "ok", nil
	}, context.Background(), inv)
	if err != nil {
		t.Fatal(err)
	}
	if got != "call_7" {
		t.Fatalf("tool context call ID = %q, want call_7", got)
	}
	if got := shotCallID(context.Background()); got != "" {
		t.Fatalf("plain context has call ID %q, want empty", got)
	}
}

// TestShotReachesModelAsImage runs a real agent over the fake model: a tool
// leaves a picture under its call ID, and the next request carries the tool
// result text and a user message with the image as an image_url part.
func TestShotReachesModelAsImage(t *testing.T) {
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call_shot", name: "take_shot", args: "{}"}},
		modelTurn{text: "I see the picture"},
	)
	a := &app{shots: newShotStore()}
	raw := testPNG(t, 4, 3)
	var gotCallID string
	tl := functool.MustNew(functool.Config{
		Name:        "take_shot",
		Description: "Take a picture.",
	}, func(ctx context.Context, _ struct{}) (string, error) {
		gotCallID = shotCallID(ctx)
		a.shots.put(gotCallID, &shot{
			Data: raw, MediaType: "image/png", Name: "shot.png", W: 4, H: 3, Note: "A picture of the page",
		})
		return "Took a picture.", nil
	})
	client := openai.NewClient(option.WithAPIKey("test"), option.WithBaseURL(baseURL))
	ag := openaiprovider.NewChatCompletionsAgent(client, openaiprovider.AgentConfig{
		Model:        "m",
		Instructions: "test",
		Config: agent.Config{
			Name:        "test",
			Tools:       []tool.Tool{tl},
			Middlewares: []agent.Middleware{a.shotMiddleware()},
		},
	})
	var answer string
	for u, err := range ag.Run(context.Background(), []*message.Message{message.NewText("take a picture")}, agent.Stream(true)) {
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range u.Contents {
			if tc, ok := c.(*message.TextContent); ok {
				answer += tc.Text
			}
		}
	}
	if gotCallID != "call_shot" {
		t.Fatalf("tool context call ID = %q, want call_shot", gotCallID)
	}
	if !strings.Contains(answer, "I see the picture") {
		t.Fatalf("answer = %q", answer)
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want 2", fm.requests())
	}
	if strings.Contains(strings.Join(toolResultsOf(fm.bodyAt(0)), "\n"), "Took a picture") {
		t.Fatal("the first request already carried the tool result")
	}
	body := fm.bodyAt(1)
	results := toolResultsOf(body)
	if len(results) != 1 || results[0] != "Took a picture." {
		t.Fatalf("tool results = %q, want the clean text", results)
	}
	msgs, _ := body["messages"].([]any)
	toolAt, imageAt := -1, -1
	want := base64.StdEncoding.EncodeToString(raw)
	for i, m := range msgs {
		msg, _ := m.(map[string]any)
		switch role, _ := msg["role"].(string); role {
		case "tool":
			toolAt = i
		case "user":
			parts, _ := msg["content"].([]any)
			for _, p := range parts {
				pm, _ := p.(map[string]any)
				if pm["type"] != "image_url" {
					continue
				}
				iu, _ := pm["image_url"].(map[string]any)
				url, _ := iu["url"].(string)
				if strings.HasPrefix(url, "data:image/png;base64,") && strings.HasSuffix(url, want) {
					imageAt = i
				}
			}
		}
	}
	if toolAt < 0 || imageAt < 0 || imageAt <= toolAt {
		t.Fatalf("tool message at %d, image message at %d; want the image after the tool result: %v", toolAt, imageAt, msgs)
	}
}

// TestShrinkShotDownscalesLargeImages checks the long-edge cap: a wide or
// tall screenshot comes back with its long edge at 1600 px and its aspect
// ratio kept, and a small image is returned as is.
func TestShrinkShotDownscalesLargeImages(t *testing.T) {
	wide := testPNG(t, 3200, 900)
	out, w, h := shrinkShot(wide, 3200, 900)
	if w != 1600 || h != 450 {
		t.Fatalf("wide image = %dx%d, want 1600x450", w, h)
	}
	if gw, gh := imageSize(out); gw != w || gh != h {
		t.Fatalf("wide PNG is %dx%d, want %dx%d", gw, gh, w, h)
	}
	tall := testPNG(t, 400, 2000)
	out, w, h = shrinkShot(tall, 400, 2000)
	if w != 320 || h != 1600 {
		t.Fatalf("tall image = %dx%d, want 320x1600", w, h)
	}
	if gw, gh := imageSize(out); gw != w || gh != h {
		t.Fatalf("tall PNG is %dx%d, want %dx%d", gw, gh, w, h)
	}
	small := testPNG(t, 40, 30)
	out, w, h = shrinkShot(small, 40, 30)
	if w != 40 || h != 30 || len(out) != len(small) || &out[0] != &small[0] {
		t.Fatalf("small image changed: %dx%d", w, h)
	}
}
