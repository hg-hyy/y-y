// The model editor's connection test: a probe that checks the endpoint
// address and key answer before the model is saved.
package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"yy/internal/audit"
)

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
