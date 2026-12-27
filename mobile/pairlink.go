package main

import (
	"errors"
	"net/url"
	"strings"
)

// pairLink is what a pairing QR code or link carries: the desktop address,
// the 6-digit code, its certificate fingerprint and the optional relay.
type pairLink struct {
	Addr         string
	Code         string
	Fingerprint  string
	RelayURL     string
	RelayHostKey string
}

// parsePairLink parses a pairing link as the desktop shows it:
//
//	https://192.168.1.3:8765/pair#code=123456&fp=AA:BB:...&relay=https%3A%2F%2Frelay&host=<key>
//
// It accepts surrounding text and whitespace around the link, as a message
// forwarded to the phone may hold. Any scheme but http or https, any path but
// /pair, a missing code or a code that is not 6 digits is refused with a
// message the person can act on.
func parsePairLink(raw string) (pairLink, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return pairLink{}, errors.New("内容为空")
	}
	i := strings.Index(raw, "://")
	if i < 0 {
		return pairLink{}, errors.New("这不是 yy 的配对链接：应类似 https://192.168.1.3:8765/pair#code=123456")
	}
	start := i
	for start > 0 && !strings.ContainsRune(" \t\r\n\"'<>", rune(raw[start-1])) {
		start--
	}
	cand := raw[start:]
	if end := strings.IndexAny(cand, " \t\r\n\"'<>"); end >= 0 {
		cand = cand[:end]
	}
	u, err := url.Parse(cand)
	if err != nil || u.Host == "" {
		return pairLink{}, errors.New("配对链接格式不对：缺少桌面地址")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return pairLink{}, errors.New("配对链接应以 https:// 或 http:// 开头")
	}
	if strings.TrimRight(u.Path, "/") != "/pair" {
		return pairLink{}, errors.New("这不是 yy 的配对链接：路径应为 /pair")
	}
	if strings.TrimSpace(u.Fragment) == "" {
		return pairLink{}, errors.New("配对链接里没有配对码，请在桌面端重新生成配对码后再扫码")
	}
	vals, err := url.ParseQuery(u.Fragment)
	if err != nil {
		return pairLink{}, errors.New("配对链接的格式不对，请在桌面端重新生成二维码")
	}
	code := strings.TrimSpace(vals.Get("code"))
	if code == "" {
		return pairLink{}, errors.New("配对链接里没有配对码，请在桌面端重新生成配对码后再扫码")
	}
	if len(code) != 6 {
		return pairLink{}, errors.New("配对链接里的配对码不是 6 位数字，请在桌面端重新生成二维码")
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return pairLink{}, errors.New("配对链接里的配对码不是 6 位数字，请在桌面端重新生成二维码")
		}
	}
	return pairLink{
		Addr:         u.Scheme + "://" + strings.TrimSpace(u.Host),
		Code:         code,
		Fingerprint:  strings.TrimSpace(vals.Get("fp")),
		RelayURL:     strings.TrimSpace(vals.Get("relay")),
		RelayHostKey: strings.TrimSpace(vals.Get("host")),
	}, nil
}
