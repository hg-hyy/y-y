// Package charset decodes web page bytes into UTF-8 using the charset the
// response names: the Content-Type header first, then a <meta charset> or
// http-equiv in the first 2 KB, then UTF-8. GB2312, GBK and GB18030 are
// decoded; any other charset is read as UTF-8.
package charset

import (
	"regexp"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
)

var (
	paramRe    = regexp.MustCompile(`(?i)charset\s*=\s*["']?\s*([a-z0-9_\-]+)`)
	metaRe     = regexp.MustCompile(`(?is)<meta\b[^>]*\bcharset\s*=\s*["']?\s*([a-z0-9_\-]+)`)
	metaHTTPRe = regexp.MustCompile(`(?is)<meta\b[^>]*content\s*=\s*["'][^"']*charset\s*=\s*([a-z0-9_\-]+)`)
)

// Decode turns page bytes into a UTF-8 string.
func Decode(body []byte, contentType string) string {
	cs := ""
	if m := paramRe.FindStringSubmatch(contentType); len(m) == 2 {
		cs = strings.ToLower(m[1])
	}
	if cs == "" {
		head := body
		if len(head) > 2048 {
			head = head[:2048]
		}
		s := string(head)
		if m := metaRe.FindStringSubmatch(s); len(m) == 2 {
			cs = strings.ToLower(m[1])
		} else if m := metaHTTPRe.FindStringSubmatch(s); len(m) == 2 {
			cs = strings.ToLower(m[1])
		}
	}
	switch cs {
	case "gbk", "gb2312", "gb-2312", "gb_2312-80", "x-gbk", "gb18030":
		if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(body); err == nil {
			return string(out)
		}
	}
	return string(body)
}
