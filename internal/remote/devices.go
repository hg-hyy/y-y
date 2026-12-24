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
// card behind; any other phone is a new device, within MaxDevices. The new
// list is persisted before it replaces the in-memory one, so a failed write
// leaves the old pairing intact. It returns the stored device and whether an
// existing one was updated.
func (ds *deviceStore) upsertPair(d Device) (Device, bool, error) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i := range ds.devices {
		if ds.devices[i].PubKey != d.PubKey {
			continue
		}
		next := cloneDevices(ds.devices)
		next[i].Name = d.Name
		next[i].Platform = d.Platform
		next[i].TokenHash = d.TokenHash
		next[i].LastSeen = d.PairedAt
		if err := ds.persistLocked(next); err != nil {
			return Device{}, false, err
		}
		return cloneDevice(next[i]), true, nil
	}
	if len(ds.devices) >= MaxDevices {
		return Device{}, false, ErrDeviceLimit
	}
	next := append(cloneDevices(ds.devices), cloneDevice(d))
	if err := ds.persistLocked(next); err != nil {
		return Device{}, false, err
	}
	return cloneDevice(d), false, nil
}

// revoke removes a device and reports whether it existed. The removal is
// persisted first: if the write fails the device stays paired in memory too.
func (ds *deviceStore) revoke(id string) (bool, error) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i, d := range ds.devices {
		if d.ID != id {
			continue
		}
		next := make([]Device, 0, len(ds.devices)-1)
		next = append(next, cloneDevices(ds.devices[:i])...)
		next = append(next, cloneDevices(ds.devices[i+1:])...)
		if err := ds.persistLocked(next); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// setScopes replaces a device's scopes and reports whether it existed. Like
// revoke, a failed write leaves both disk and memory unchanged.
func (ds *deviceStore) setScopes(id string, scopes []string) (bool, error) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i := range ds.devices {
		if ds.devices[i].ID != id {
			continue
		}
		next := cloneDevices(ds.devices)
		next[i].Scopes = NormalizeScopes(scopes)
		if err := ds.persistLocked(next); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// touch records the device's last seen time; the file is rewritten at most
// once every 30 seconds, so a busy connection does not re-sign on every call.
// A failed write only skips that update.
func (ds *deviceStore) touch(id string, now time.Time) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i := range ds.devices {
		if ds.devices[i].ID != id {
			continue
		}
		if now.Sub(ds.lastSave) <= 30*time.Second {
			ds.devices[i].LastSeen = now
			return
		}
		next := cloneDevices(ds.devices)
		next[i].LastSeen = now
		_ = ds.persistLocked(next)
		return
	}
}

func cloneDevices(in []Device) []Device {
	out := make([]Device, len(in))
	for i, d := range in {
		out[i] = cloneDevice(d)
	}
	return out
}

// persistLocked writes list as devices.json: the data goes to a temp file,
// is fsynced and renamed over the old file, then the signature is written
// the same way. Only after both succeed does list become the in-memory
// state; if the signature write fails the previous data and signature are
// put back.
func (ds *deviceStore) persistLocked(list []Device) error {
	if ds.path == "" {
		ds.devices = list
		ds.reindex()
		return nil
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(ds.path), 0o700); err != nil {
		return err
	}
	oldData, oldDataErr := os.ReadFile(ds.path)
	oldSig, oldSigErr := os.ReadFile(seal.SigPath(ds.path))
	restore := func() {
		if oldDataErr == nil {
			_ = writeAtomicSync(ds.path, oldData, 0o600)
		}
		if oldSigErr == nil {
			_ = writeAtomicSync(seal.SigPath(ds.path), oldSig, 0o600)
		}
	}
	if err := writeAtomicSync(ds.path, data, 0o600); err != nil {
		return err
	}
	if err := seal.SignFile(ds.path, data); err != nil {
		restore()
		return err
	}
	ds.devices = list
	ds.reindex()
	ds.lastSave = time.Now()
	return nil
}

// writeAtomicSync writes data to a temp file beside path, fsyncs it and
// renames it over path, so a crash leaves either the old file or the new
// one, never a half-written file.
func writeAtomicSync(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	_ = os.Chmod(name, perm)
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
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
