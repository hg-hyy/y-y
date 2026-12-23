package library

import "yy/internal/charset"

// decodePage turns page bytes into a UTF-8 string using the charset from the
// response header, then a <meta> tag, then UTF-8 (see internal/charset).
func decodePage(body []byte, contentType string) string {
	return charset.Decode(body, contentType)
}
