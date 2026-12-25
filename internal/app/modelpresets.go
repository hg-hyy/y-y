// Model provider presets and the editor's connection test: common
// OpenAI-compatible endpoints filled in with one click, and a probe that
// checks the address and key answer before the model is saved.
package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
)

// modelPreset is one provider preset of the model editor: the name shown on
// its chip, the endpoint address and the API style it speaks.
type modelPreset struct {
	Name string
	Base string
	API  string
}

// modelPresets are the endpoints offered beside the address field. They are
// plain OpenAI-compatible addresses; the key and the model name stay the
// person's to fill in.
var modelPresets = []modelPreset{
	{"OpenAI", "https://api.openai.com/v1", "chat"},
	{"DeepSeek", "https://api.deepseek.com/v1", "chat"},
	{"Qwen", "https://dashscope.aliyuncs.com/compatible-mode/v1", "chat"},
	{"Kimi", "https://api.moonshot.cn/v1", "chat"},
	{"GLM", "https://open.bigmodel.cn/api/paas/v4", "chat"},
	{"SiliconFlow", "https://api.siliconflow.cn/v1", "chat"},
	{"OpenRouter", "https://openrouter.ai/api/v1", "chat"},
}

// modelPresetRow is the row of preset chips under the editor's address
// field: a press fills the address and API style of that provider.
func (a *app) modelPresetRow() {
	st := a.settingsState()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		ui.Text(tr("Presets", "常用服务商")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		for _, p := range modelPresets {
			preset := p
			on := func() bool {
				return strings.EqualFold(strings.TrimRight(st.eBase.Get(), "/"), strings.TrimRight(preset.Base, "/"))
			}
			ui.ButtonBase().Label(preset.Name).Tooltip(preset.Base).OnClick(func() {
				st.eBase.Set(preset.Base)
				st.eAPI.Set(preset.API)
				st.eTest.Set("")
			}).Style(s.Padding(4, 9), s.Radius(999), s.Cursor(s.CursorPointer), s.BorderWidth(1),
				s.BorderColor(func() s.Color {
					if on() {
						return fgAccent
					}
					return fgBorder
				}),
				s.Background(func() s.Color {
					if on() {
						return bgFieldHover
					}
					return s.Transparent
				}),
				s.Hover(s.Background(bgFieldHover))).Children(func() {
				ui.Text(preset.Name).Style(s.FontSize(11.5), s.TextColor(func() s.Color {
					if on() {
						return fgAccent
					}
					return fgMuted
				}))
			})
		}
	})
}

// modelProbeTimeout bounds the connection test so a slow or unreachable
// address answers the editor in a few seconds.
const modelProbeTimeout = 10 * time.Second

// probeModelEndpoint checks that an OpenAI-compatible endpoint answers its
// model list with the given key: it GETs <base>/models and returns one line
// the editor shows. key may be empty for servers that need none.
func probeModelEndpoint(ctx context.Context, base, key string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" || !validModelBaseURL(base) {
		return tr("Enter the endpoint address first.", "请先填写接口地址。")
	}
	ctx, cancel := context.WithTimeout(ctx, modelProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return tr("Could not test the connection: ", "无法测试连接：") + err.Error()
	}
	if key = strings.TrimSpace(key); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return tr("Connection failed: ", "连接失败：") + err.Error()
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return tr("The endpoint answered HTTP ", "接口返回 HTTP ") + itoa(resp.StatusCode) + probeErrorHint(data)
	}
	if n := countModelIDs(data); n > 0 {
		return tr("Connection OK: the endpoint lists ", "连接正常：接口列出 ") + itoa(n) + tr(" models.", " 个模型。")
	}
	return tr("Connection OK: the endpoint answered.", "连接正常：接口有响应。")
}

// countModelIDs counts the entries of an OpenAI-style model list, accepting
// the {"data":[...]} object and a bare array.
func countModelIDs(data []byte) int {
	var list struct {
		Data []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &list) == nil && len(list.Data) > 0 {
		return len(list.Data)
	}
	var arr []json.RawMessage
	if json.Unmarshal(data, &arr) == nil {
		return len(arr)
	}
	return 0
}

// probeErrorHint pulls a short, secret-masked error message out of a failed
// probe's answer for the editor's status line.
func probeErrorHint(data []byte) string {
	var v struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	msg := ""
	if json.Unmarshal(data, &v) == nil {
		msg = strings.TrimSpace(v.Error.Message)
		if msg == "" {
			msg = strings.TrimSpace(v.Message)
		}
	}
	if msg == "" {
		return ""
	}
	msg = audit.MaskSecrets(msg, false)
	if r := []rune(msg); len(r) > 120 {
		msg = string(r[:119]) + "…"
	}
	return " · " + msg
}

// testModelEditor runs the connection probe for the editor's address and
// key in the background and puts the result on the status line. A saved key
// stands in when the field is empty on an existing model.
func (a *app) testModelEditor() {
	st := a.settingsState()
	base := strings.TrimSpace(st.eBase.Peek())
	key := strings.TrimSpace(st.eKey.Peek())
	if key == "" && st.editID != "" {
		if e, ok := a.cfgCopy().modelByID(st.editID); ok {
			key = e.APIKey
		}
	}
	st.eTest.Set(tr("Testing…", "正在测试…"))
	go func() {
		msg := probeModelEndpoint(context.Background(), base, key)
		a.post(func() { st.eTest.Set(msg) })
	}()
}
