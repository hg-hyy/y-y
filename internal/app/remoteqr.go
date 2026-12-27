package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

// pairQRCode renders a pairing URL as a QR bitmap the settings card shows
// for the phone to scan. The code is always black on white so it scans in
// either theme. It returns nil when the URL is empty or cannot be encoded.
func pairQRCode(url string) *ui.Bitmap {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil
	}
	data, err := qrcode.Encode(url, qrcode.Medium, 512)
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	return bmp
}
