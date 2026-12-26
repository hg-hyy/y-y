// Text decoding and encoding for the file tools: a file is read in whatever
// encoding it was written in, and an edit writes that same encoding back.

package tools

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// normalizeText makes text comparable and printable: a BOM is dropped, and
// CRLF and lone CR become LF.
func normalizeText(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// textEncoding is how a file's bytes are encoded, remembered so a write puts
// the same encoding back.
type textEncoding int

const (
	encUTF8 textEncoding = iota
	encUTF8BOM
	encGB18030
	encUTF16LE
	encUTF16BE
)

// decodeText decodes a file's bytes: UTF-16 with a BOM (what Windows tools
// such as PowerShell's Out-File write), then strict UTF-8 (a BOM is stripped
// and remembered), then GB18030 for older Chinese files. Decoding as UTF-8
// when the bytes are not UTF-8 would turn a whole Chinese file into U+FFFD,
// which is an irreversible loss. UTF-16 without a BOM is not guessed.
func decodeText(data []byte) (string, textEncoding, error) {
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16(data[2:], false, encUTF16LE)
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16(data[2:], true, encUTF16BE)
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF && utf8.Valid(data[3:]) {
		return string(data[3:]), encUTF8BOM, nil
	}
	if utf8.Valid(data) {
		return string(data), encUTF8, nil
	}
	out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil {
		return "", encUTF8, fmt.Errorf("neither UTF-8, UTF-16 nor GB18030: %w", err)
	}
	return string(out), encGB18030, nil
}

// decodeUTF16 decodes UTF-16 text after its BOM. An odd byte count cannot be
// UTF-16 and is an error; an unpaired surrogate becomes U+FFFD.
func decodeUTF16(data []byte, bigEndian bool, enc textEncoding) (string, textEncoding, error) {
	if len(data)%2 != 0 {
		return "", enc, fmt.Errorf("UTF-16 text has an odd number of bytes (%d)", len(data))
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		if bigEndian {
			units[i] = uint16(data[2*i])<<8 | uint16(data[2*i+1])
		} else {
			units[i] = uint16(data[2*i]) | uint16(data[2*i+1])<<8
		}
	}
	return string(utf16.Decode(units)), enc, nil
}

// encode turns text back into bytes in the encoding it was read in.
func (e textEncoding) encode(s string) ([]byte, error) {
	switch e {
	case encUTF8BOM:
		return append([]byte{0xEF, 0xBB, 0xBF}, []byte(s)...), nil
	case encGB18030:
		return simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(s))
	case encUTF16LE, encUTF16BE:
		return encodeUTF16(s, e == encUTF16BE), nil
	default:
		return []byte(s), nil
	}
}

// encodeUTF16 writes text as UTF-16 with a BOM, so an edited file keeps the
// encoding Windows tools wrote it in.
func encodeUTF16(s string, bigEndian bool) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 0, 2+2*len(units))
	if bigEndian {
		out = append(out, 0xFE, 0xFF)
	} else {
		out = append(out, 0xFF, 0xFE)
	}
	for _, u := range units {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

// isTextFile reports whether path has a text extension (or none).
func isTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == "" || textExtensions[ext]
}
