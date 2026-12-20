package remote

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"yy/internal/seal"
	"yy/internal/yyhome"
)

// MaxDevices bounds how many phones one desktop pairs with.
const MaxDevices = 32

// deviceStore is ~/.yy/devices.json: the paired devices, signed with seal.
// Tokens are kept only as their SHA-256 hash. An unsigned or tampered file
// is ignored and every token is refused.
type deviceStore struct {
	mu       sync.Mutex
	path     string
	devices  []Device
	byHash   map[string]int
	tampered bool
	lastSave time.Time
}

// defaultDevicesPath is ~/.yy/devices.json (yyhome, never the workspace).
func defaultDevicesPath() (string, error) { return yyhome.Path("devices.json") }

func newDeviceStore(path string) *deviceStore {
	ds := &deviceStore{path: path, byHash: map[string]int{}}
	ds.load()
	return ds
}

func (ds *deviceStore) load() {
	if ds.path == "" {
		return
	}
	data, err := os.ReadFile(ds.path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			ds.tampered = true
		}
		return
	}
	if !seal.VerifyFile(ds.path, data) {
		ds.tampered = true
		ds.devices = nil
		ds.byHash = map[string]int{}
		return
	}
	var list []Device
	if err := json.Unmarshal(data, &list); err != nil {
		ds.tampered = true
		return
	}
	ds.devices = list
	ds.reindex()
}

func (ds *deviceStore) reindex() {
	ds.byHash = make(map[string]int, len(ds.devices))
	for i, d := range ds.devices {
		ds.byHash[d.TokenHash] = i
	}
}

// Tampered reports whether the file on disk failed its signature check when
// it was loaded.
func (ds *deviceStore) Tampered() bool {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	return ds.tampered
}

func cloneDevice(d Device) Device {
	d.Scopes = append([]string(nil), d.Scopes...)
	return d
}

func (ds *deviceStore) list() []Device {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	out := make([]Device, len(ds.devices))
	for i, d := range ds.devices {
		out[i] = cloneDevice(d)
	}
	return out
}

func (ds *deviceStore) get(id string) (Device, bool) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for _, d := range ds.devices {
		if d.ID == id {
			return cloneDevice(d), true
		}
	}
	return Device{}, false
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// byToken finds the device whose stored token hash matches token.
func (ds *deviceStore) byToken(token string) (Device, bool) {
	if token == "" {
		return Device{}, false
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	i, ok := ds.byHash[hashToken(token)]
	if !ok || i < 0 || i >= len(ds.devices) {
		return Device{}, false
	}
	return cloneDevice(ds.devices[i]), true
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

// upsertPair stores a pairing. A phone that pairs again with the same public
// key keeps its device entry (same id, same scopes, paired time) and only
// gets a fresh token, name and platform, so re-pairing never leaves a second
// card behind; any other phone is a new device, within MaxDevices. It
// returns the stored device and whether an existing one was updated.
func (ds *deviceStore) upsertPair(d Device) (Device, bool, error) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i := range ds.devices {
		if ds.devices[i].PubKey != d.PubKey {
			continue
		}
		ds.devices[i].Name = d.Name
		ds.devices[i].Platform = d.Platform
		ds.devices[i].TokenHash = d.TokenHash
		ds.devices[i].LastSeen = d.PairedAt
		ds.reindex()
		if err := ds.saveLocked(); err != nil {
			return Device{}, false, err
		}
		return cloneDevice(ds.devices[i]), true, nil
	}
	if len(ds.devices) >= MaxDevices {
		return Device{}, false, ErrDeviceLimit
	}
	ds.devices = append(ds.devices, d)
	ds.reindex()
	if err := ds.saveLocked(); err != nil {
		return Device{}, false, err
	}
	return cloneDevice(d), false, nil
}

func (ds *deviceStore) revoke(id string) bool {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i, d := range ds.devices {
		if d.ID == id {
			ds.devices = append(ds.devices[:i], ds.devices[i+1:]...)
			ds.reindex()
			_ = ds.saveLocked()
			return true
		}
	}
	return false
}

func (ds *deviceStore) setScopes(id string, scopes []string) bool {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i := range ds.devices {
		if ds.devices[i].ID == id {
			ds.devices[i].Scopes = NormalizeScopes(scopes)
			_ = ds.saveLocked()
			return true
		}
	}
	return false
}

// touch records the device's last seen time; the file is rewritten at most
// once every 30 seconds, so a busy connection does not re-sign on every call.
func (ds *deviceStore) touch(id string, now time.Time) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i := range ds.devices {
		if ds.devices[i].ID == id {
			ds.devices[i].LastSeen = now
			if now.Sub(ds.lastSave) > 30*time.Second {
				_ = ds.saveLocked()
			}
			return
		}
	}
}

func (ds *deviceStore) saveLocked() error {
	if ds.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(ds.devices, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(ds.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(ds.path, data, 0o600); err != nil {
		return err
	}
	if err := seal.SignFile(ds.path, data); err != nil {
		return err
	}
	ds.lastSave = time.Now()
	return nil
}

// newToken mints a device token (returned once, only its hash is kept).
func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
