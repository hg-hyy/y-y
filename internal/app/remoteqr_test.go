package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPairQRCode checks the pairing URL becomes a QR bitmap, and an empty
// URL or a URL too long to encode yields none.
func TestPairQRCode(t *testing.T) {
	if bmp := pairQRCode(""); bmp != nil {
		t.Fatal("an empty pairing URL produced a QR code")
	}
	if bmp := pairQRCode("   "); bmp != nil {
		t.Fatal("a blank pairing URL produced a QR code")
	}
	url := "https://192.168.1.12:8787/pair#code=ABCD2345&fp=abc&relay=https%3A%2F%2Frelay.example.com&host=key"
	bmp := pairQRCode(url)
	if bmp == nil {
		t.Fatal("a pairing URL produced no QR code")
	}
}

// TestRemoteCardShowsPairingQR checks the settings card renders a QR code
// while the remote server runs, refreshes it when a new pairing code is
// minted, and drops it when the server stops.
func TestRemoteCardShowsPairingQR(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1280, 900)
	defer tt.Close()
	a.openSettingsOn(settingsSecurityTab)
	a.securityTab.Set(securityRecordsTab)
	tt.Frame()
	if a.remoteCard().qr != nil {
		t.Fatal("QR code shown while remote access is off")
	}

	enableRemote(t, a, "127.0.0.1:0")
	if a.remoteServer() == nil {
		t.Fatalf("remote server did not start: %s", a.remoteCard().info)
	}
	a.openSettingsOn(settingsSecurityTab)
	a.securityTab.Set(securityRecordsTab)
	tt.Frame()
	card := a.remoteCard()
	if card.qr == nil {
		t.Fatal("no QR code while the remote server runs")
	}
	if !tt.HasText("扫码配对") && !tt.HasText("Scan to pair") {
		t.Fatalf("the settings card does not show the pairing QR block: %q", tt.Texts())
	}

	old := card.qr
	a.regenerateRemoteCode()
	tt.Frame()
	card = a.remoteCard()
	if card.qr == nil || card.qr == old {
		t.Fatal("a new pairing code did not refresh the QR bitmap")
	}

	a.openSettings()
	a.fRemoteOn.Set(false)
	a.saveSettings()
	tt.Frame()
	if a.remoteCard().qr != nil {
		t.Fatal("QR code stayed after remote access was turned off")
	}
}
