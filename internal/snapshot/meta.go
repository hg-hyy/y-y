package snapshot

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"yy/internal/seal"
)

func writeMeta(dir string, m Meta) error {
	if err := signMeta(&m); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "meta.json"), append(data, '\n'), 0o600)
}

// signMeta fills m.Sig with the HMAC of the meta without it.
func signMeta(m *Meta) error {
	sig := m.Sig
	m.Sig = ""
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	m.Sig = sig
	sig, err = seal.Sign(raw)
	if err != nil {
		return err
	}
	m.Sig = sig
	return nil
}

// verifyMeta reports whether m carries the signature yy writes.
func verifyMeta(m Meta) bool {
	sig := m.Sig
	m.Sig = ""
	raw, err := json.Marshal(m)
	if err != nil {
		return false
	}
	return seal.Verify(raw, sig)
}

func readMeta(dir string) (Meta, error) {
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return Meta{}, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return Meta{}, err
	}
	if !verifyMeta(m) {
		return Meta{}, errors.New("snapshot meta.json is not signed by yy")
	}
	if m.Turn <= 0 || m.Session == "" || m.Root == "" {
		return Meta{}, errors.New("snapshot meta.json is incomplete")
	}
	return m, nil
}
