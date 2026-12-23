package charset

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func gbk(t *testing.T, s string) []byte {
	t.Helper()
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestDecodeGBK checks the header charset, both meta forms and the fallbacks.
func TestDecodeGBK(t *testing.T) {
	text := "调度器与资料库"
	page := `<html><head><meta charset="gbk"><title>中文</title></head><body>` + text + `</body></html>`
	body := gbk(t, page)
	if got := Decode(body, "text/html; charset=gbk"); !strings.Contains(got, text) {
		t.Errorf("header charset: %q lacks %q", got, text)
	}
	if got := Decode(body, "text/html"); !strings.Contains(got, text) {
		t.Errorf("meta charset: %q lacks %q", got, text)
	}
	httpEquiv := `<html><head><meta http-equiv="Content-Type" content="text/html; charset=gb2312"></head><body>` + text + `</body></html>`
	body2 := gbk(t, httpEquiv)
	if got := Decode(body2, ""); !strings.Contains(got, text) {
		t.Errorf("http-equiv charset: %q lacks %q", got, text)
	}
	if got := Decode([]byte("plain utf-8 文本"), "text/plain; charset=utf-8"); got != "plain utf-8 文本" {
		t.Errorf("utf-8 changed: %q", got)
	}
}
