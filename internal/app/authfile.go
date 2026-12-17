// auth.json: the model endpoint's secret, sealed with DPAPI and kept apart
// from config.json so the config can be read, copied or shown without it.
package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/applog"
	"yy/internal/dpapi"
	"yy/internal/yyhome"
)

// authFile is what auth.json holds: the secret the model endpoint needs,
// apart from config.json so the config can be read, copied or shown without
// it. The key is sealed with DPAPI (Protected); APIKey is the plaintext field
// older versions wrote and is read once to seal it.
type authFile struct {
	APIKey    string `json:"apiKey,omitempty"`
	Protected string `json:"dpapi,omitempty"`
}

// authPath is where the secret lives: auth.json in the person's yy folder,
// %USERPROFILE%\.yy\auth.json.
func authPath() (string, error) {
	return yyhome.Path("auth.json")
}

// loadAuthKey reads the API key from auth.json. A missing, unreadable or
// broken file means no key; the caller falls back to the legacy key in
// config.json or the environment. A plaintext key left by an older version is
// sealed on the first read.
func loadAuthKey() string {
	path, err := yyhome.Resolve("auth.json")
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("auth.json unreadable: %v", err)
		}
		return ""
	}
	var stored authFile
	if err := json.Unmarshal(data, &stored); err != nil {
		applog.Printf("auth.json is not valid JSON, ignoring it: %v", err)
		return ""
	}
	if stored.Protected != "" {
		key, err := unsealAuthKey(stored.Protected)
		if err != nil {
			applog.Printf("auth.json cannot be unlocked, ignoring it: %v", err)
			return ""
		}
		return key
	}
	key := strings.TrimSpace(stored.APIKey)
	if key != "" {
		if err := saveAuthKey(key); err != nil {
			applog.Printf("could not seal the API key in auth.json: %v", err)
		}
	}
	return key
}

// unsealAuthKey decrypts the base64 DPAPI blob auth.json holds.
func unsealAuthKey(blob string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return "", err
	}
	plain, err := dpapi.Unprotect(raw)
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(plain))
	if key == "" {
		return "", errors.New("auth.json holds an empty key")
	}
	return key, nil
}

// saveAuthKey writes auth.json with the key sealed by DPAPI, readable by its
// owner alone: 0600 in a 0700 folder. An empty key removes the file.
func saveAuthKey(key string) error {
	path, err := authPath()
	if err != nil {
		return err
	}
	key = strings.TrimSpace(key)
	if key == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	blob, err := dpapi.Protect([]byte(key))
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(authFile{Protected: base64.StdEncoding.EncodeToString(blob)}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
