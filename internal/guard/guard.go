// Package guard stores the person's signed guard lists in ~/.yy: the program
// blacklist, the command rules and the network rules. Each file is signed
// with yy's seal key, so a list written outside yy is shown in Settings but
// not applied until the person confirms it.
package guard

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"yy/internal/seal"
	"yy/internal/yyhome"
)

// filePath returns the path of a guard file in the person's yy folder.
func filePath(name string) (string, error) {
	dir, err := yyhome.Dir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", errors.New("the yy folder is unavailable")
	}
	return filepath.Join(dir, name), nil
}

// loadFile reads and parses one guard file. A missing file is empty and
// signed; an unsigned file is returned for the settings page to show but is
// not applied.
func loadFile[T any](name string) (value T, signed bool, err error) {
	path, err := filePath(name)
	if err != nil {
		return value, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return value, true, nil
	}
	if err != nil {
		return value, false, err
	}
	signed = seal.VerifyFile(path, data)
	if err := json.Unmarshal(data, &value); err != nil {
		return value, signed, fmt.Errorf("%s is not valid: %w", name, err)
	}
	return value, signed, nil
}

// saveFile writes one guard file and signs it.
func saveFile(name string, value any) error {
	path, err := filePath(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, data)
}

// confirmFile signs a guard file yy did not sign after the person saw it.
func confirmFile(name string) error {
	path, err := filePath(name)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !json.Valid(data) {
		return fmt.Errorf("%s is not valid", name)
	}
	return seal.SignFile(path, data)
}

// clearFile removes a guard file and its signature.
func clearFile(name string) error {
	path, err := filePath(name)
	if err != nil {
		return err
	}
	return seal.RemoveFile(path)
}
