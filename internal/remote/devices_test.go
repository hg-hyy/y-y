package remote

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"yy/internal/seal"
)

// breakStorePath makes every write to the device store fail: its parent
// directory is replaced by a regular file, so creating the temp file fails
// on every platform.
func breakStorePath(t *testing.T, ds *deviceStore) string {
	t.Helper()
	orig := ds.path
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ds.mu.Lock()
	ds.path = filepath.Join(blocker, "devices.json")
	ds.mu.Unlock()
	return orig
}

func restoreStorePath(ds *deviceStore, path string) {
	ds.mu.Lock()
	ds.path = path
	ds.mu.Unlock()
}

// TestDeviceStoreWriteFailureKeepsState checks that a failed write leaves
// both memory and disk unchanged: revoke and setScopes report the error and
// the device stays paired and usable.
func TestDeviceStoreWriteFailureKeepsState(t *testing.T) {
	s, _, rt := newTestServer(t, &fakeHost{}, nil)
	dev, token, _ := pairDevice(t, s, rt, s.Listening(), "phone")
	raw, err := os.ReadFile(s.devices.path)
	if err != nil {
		t.Fatal(err)
	}

	orig := breakStorePath(t, s.devices)
	if ok, err := s.SetScopes(dev.ID, []string{"read", "chat", "write", "desktop"}); err == nil || ok {
		t.Fatalf("SetScopes with unwritable store = %v, %v; want false, error", ok, err)
	}
	if got, _ := s.devices.get(dev.ID); got.HasScope(ScopeWrite) || got.HasScope(ScopeDesktop) {
		t.Fatalf("scopes changed after failed write: %v", got.Scopes)
	}
	if ok, err := s.Revoke(dev.ID); err == nil || ok {
		t.Fatalf("Revoke with unwritable store = %v, %v; want false, error", ok, err)
	}
	if got, ok := s.devices.get(dev.ID); !ok {
		t.Fatal("device removed from memory after failed write")
	} else if len(got.Scopes) != len(dev.Scopes) {
		t.Fatalf("device scopes changed after failed revoke: %v", got.Scopes)
	}
	if _, ok := s.devices.byToken(token); !ok {
		t.Fatal("token refused after failed revoke")
	}
	restoreStorePath(s.devices, orig)

	if ok, err := s.SetScopes(dev.ID, []string{"read", "chat", "write"}); err != nil || !ok {
		t.Fatalf("SetScopes after restore = %v, %v", ok, err)
	}
	if ok, err := s.Revoke(dev.ID); err != nil || !ok {
		t.Fatalf("Revoke after restore = %v, %v", ok, err)
	}
	after, err := os.ReadFile(orig)
	if err != nil {
		t.Fatal(err)
	}
	if !seal.VerifyFile(orig, after) {
		t.Fatal("devices.json after retry is not signed")
	}
	if bytes.Equal(raw, after) {
		t.Fatal("devices.json did not change after revoke")
	}
}

// TestDeviceStoreSignatureFailureRollsBack checks that when the signature
// cannot be written the previous data file is put back, so the store is not
// left with new data and an old signature.
func TestDeviceStoreSignatureFailureRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	ds := newDeviceStore(path)
	dev, _, err := ds.upsertPair(Device{
		ID: "dev_1", Name: "phone", Platform: "android",
		PubKey:    base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize)),
		TokenHash: hashToken("tok"), Scopes: DefaultScopes(), PairedAt: time.Unix(1700000000, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	oldData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// A directory where the signature file belongs makes SignFile fail after
	// the data file has already been replaced.
	sigPath := seal.SigPath(path)
	if err := os.Remove(sigPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(sigPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if ok, err := ds.setScopes(dev.ID, []string{"read", "chat", "write"}); err == nil || ok {
		t.Fatalf("setScopes with failing signature = %v, %v; want false, error", ok, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, oldData) {
		t.Fatalf("data file not restored after signature failure:\n got %s\nwant %s", got, oldData)
	}
	if d, _ := ds.get(dev.ID); d.HasScope(ScopeWrite) {
		t.Fatalf("scopes changed in memory after signature failure: %v", d.Scopes)
	}
	if err := os.RemoveAll(sigPath); err != nil {
		t.Fatal(err)
	}
	if ok, err := ds.setScopes(dev.ID, []string{"read", "chat", "write"}); err != nil || !ok {
		t.Fatalf("setScopes after repair = %v, %v", ok, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !seal.VerifyFile(path, data) {
		t.Fatal("devices.json not signed after repaired write")
	}
	reloaded := newDeviceStore(path)
	if reloaded.Tampered() {
		t.Fatal("reloaded store reports tampering")
	}
	if d, ok := reloaded.get(dev.ID); !ok || !d.HasScope(ScopeWrite) {
		t.Fatalf("reloaded device = %+v, %v", d, ok)
	}
}

func postPair(t *testing.T, s *Server, addr, code, name string) int {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	payload := pairPayload(code, name, "android", pubB64)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload))
	body, _ := json.Marshal(pairRequest{Code: code, Name: name, Platform: "android", PubKey: pubB64, Sig: sig})
	res, err := http.Post("http://"+addr+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("pair: %v", err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

// TestPairWriteFailureDoesNotBurnCode checks that a storage error during
// pairing answers 503 and leaves the one-time code usable for a retry.
func TestPairWriteFailureDoesNotBurnCode(t *testing.T) {
	s, _, _ := newTestServer(t, &fakeHost{}, nil)
	code, _, _ := s.PairingInfo()
	orig := breakStorePath(t, s.devices)
	if got := postPair(t, s, s.Listening(), code, "phone"); got != http.StatusServiceUnavailable {
		t.Fatalf("pair with unwritable store = %d, want 503", got)
	}
	if len(s.Devices()) != 0 {
		t.Fatalf("device stored in memory despite failed write: %v", s.Devices())
	}
	restoreStorePath(s.devices, orig)
	if got := postPair(t, s, s.Listening(), code, "phone"); got != http.StatusOK {
		t.Fatalf("pair retry with same code = %d, want 200", got)
	}
	if len(s.Devices()) != 1 {
		t.Fatalf("devices after retry = %v, want 1", s.Devices())
	}
	// The code is consumed once pairing succeeded.
	if got := postPair(t, s, s.Listening(), code, "phone2"); got != http.StatusForbidden {
		t.Fatalf("pair after success = %d, want 403", got)
	}
}

// TestPairStateSingleFlight checks the reservation state machine: only one
// pairing may be in flight, a release keeps the code and a consume burns it.
func TestPairStateSingleFlight(t *testing.T) {
	base := time.Unix(1700000000, 0)
	p := newPairState()
	p.now = func() time.Time { return base }
	code, _ := p.info()
	wrong := "000000"
	if code == wrong {
		wrong = "000001"
	}
	if err := p.reserve(wrong); !errors.Is(err, ErrPairBadCode) {
		t.Fatalf("wrong code = %v, want ErrPairBadCode", err)
	}
	if err := p.reserve(code); err != nil {
		t.Fatalf("reserve valid code: %v", err)
	}
	if err := p.reserve(code); !errors.Is(err, ErrPairBusy) {
		t.Fatalf("second reserve = %v, want ErrPairBusy", err)
	}
	// Regenerating the code does not drop the in-flight reservation.
	newCode, _ := p.regenerate()
	if err := p.reserve(newCode); !errors.Is(err, ErrPairBusy) {
		t.Fatalf("reserve after regenerate = %v, want ErrPairBusy", err)
	}
	p.release()
	if err := p.reserve(newCode); err != nil {
		t.Fatalf("reserve after release: %v", err)
	}
	p.consume()
	if err := p.reserve(newCode); !errors.Is(err, ErrPairExpired) {
		t.Fatalf("reserve after consume = %v, want ErrPairExpired", err)
	}
}

// TestLoopbackManagementNeedsAdminToken checks that the loopback management
// endpoints refuse a local caller without the per-process admin token, so a
// sandboxed local process cannot list or revoke devices through 127.0.0.1.
func TestLoopbackManagementNeedsAdminToken(t *testing.T) {
	s, _, rt := newTestServer(t, &fakeHost{}, nil)
	dev, token, _ := pairDevice(t, s, rt, s.Listening(), "phone")
	base := "http://" + s.Listening()
	hc := &http.Client{Transport: rt}

	do := func(method, path, tok string) int {
		req, err := http.NewRequest(method, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tok != "" {
			req.Header.Set("X-YY-Admin", tok)
		}
		res, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		return res.StatusCode
	}

	if got := do(http.MethodGet, "/devices", ""); got != http.StatusForbidden {
		t.Fatalf("loopback GET /devices without token = %d, want 403", got)
	}
	if got := do(http.MethodGet, "/devices", "wrong"); got != http.StatusForbidden {
		t.Fatalf("loopback GET /devices with wrong token = %d, want 403", got)
	}
	if got := do(http.MethodGet, "/devices", s.AdminToken()); got != http.StatusOK {
		t.Fatalf("loopback GET /devices with admin token = %d, want 200", got)
	}
	if got := do(http.MethodDelete, "/devices/"+dev.ID, ""); got != http.StatusForbidden {
		t.Fatalf("loopback DELETE without token = %d, want 403", got)
	}
	if got := do(http.MethodDelete, "/devices/"+dev.ID, "wrong"); got != http.StatusForbidden {
		t.Fatalf("loopback DELETE with wrong token = %d, want 403", got)
	}
	if _, ok := s.devices.byToken(token); !ok {
		t.Fatal("device token was revoked by an unauthenticated loopback DELETE")
	}
	if got := do(http.MethodDelete, "/devices/"+dev.ID, s.AdminToken()); got != http.StatusOK {
		t.Fatalf("loopback DELETE with admin token = %d, want 200", got)
	}
	if _, ok := s.devices.byToken(token); ok {
		t.Fatal("device token still valid after admin DELETE")
	}
}
