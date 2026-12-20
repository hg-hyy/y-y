// auth.json: the model endpoint's secret and the optional speech-to-text
// key, sealed with DPAPI and kept apart from config.json so the config can
// be read, copied or shown without them.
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

// authFile is what auth.json holds: the secret the model endpoint needs and
// the optional separate speech-to-text key, apart from config.json so the
// config can be read, copied or shown without them. Both keys are sealed
// with DPAPI (Protected, STTProtected); APIKey is the plaintext field older
// versions wrote and is read once to seal it.
type authFile struct {
	APIKey       string `json:"apiKey,omitempty"`
	Protected    string `json:"dpapi,omitempty"`
	STTProtected string `json:"sttDpapi,omitempty"`
}

// authPath is where the secrets live: auth.json in the person's yy folder,
// %USERPROFILE%\.yy\auth.json.
func authPath() (string, error) {
	return yyhome.Path("auth.json")
}

// readAuthFile reads and parses auth.json. A missing or unreadable file
// means no secrets; a broken one is logged and ignored.
func readAuthFile() (authFile, bool) {
	path, err := yyhome.Resolve("auth.json")
	if err != nil {
		return authFile{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("auth.json unreadable: %v", err)
		}
		return authFile{}, false
	}
	var stored authFile
	if err := json.Unmarshal(data, &stored); err != nil {
		applog.Printf("auth.json is not valid JSON, ignoring it: %v", err)
		return authFile{}, false
	}
	return stored, true
}

// loadAuthSecrets reads the model key and the speech-to-text key from
// auth.json. A missing, unreadable or broken file means no keys; the caller
// falls back to the legacy key in config.json or the environment for the
// model key. A plaintext key left by an older version is sealed on the first
// read.
func loadAuthSecrets() (apiKey, sttKey string) {
	stored, ok := readAuthFile()
	if !ok {
		return "", ""
	}
	legacy := false
	if stored.Protected != "" {
		key, err := unsealAuthKey(stored.Protected)
		if err != nil {
			applog.Printf("auth.json cannot be unlocked, ignoring it: %v", err)
		} else {
			apiKey = key
		}
	} else if key := strings.TrimSpace(stored.APIKey); key != "" {
		apiKey = key
		legacy = true
	}
	if stored.STTProtected != "" {
		key, err := unsealAuthKey(stored.STTProtected)
		if err != nil {
			applog.Printf("auth.json speech-to-text key cannot be unlocked, ignoring it: %v", err)
		} else {
			sttKey = key
		}
	}
	if legacy {
		if err := saveAuthKeys(apiKey, sttKey); err != nil {
			applog.Printf("could not seal the API key in auth.json: %v", err)
		}
	}
	return apiKey, sttKey
}

// loadAuthKey reads the model API key from auth.json.
func loadAuthKey() string {
	key, _ := loadAuthSecrets()
	return key
}

// loadSTTKey reads the separate speech-to-text key from auth.json.
func loadSTTKey() string {
	_, key := loadAuthSecrets()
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

// sealAuthKey seals one key into the base64 DPAPI blob auth.json stores.
func sealAuthKey(key string) (string, error) {
	blob, err := dpapi.Protect([]byte(key))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(blob), nil
}

// saveAuthKey writes auth.json with the model key sealed by DPAPI, keeping
// any speech-to-text key. An empty model key with no speech-to-text key
// removes the file.
func saveAuthKey(key string) error {
	return saveAuthKeys(key, loadSTTKey())
}

// saveAuthKeys writes auth.json with both keys sealed by DPAPI, readable by
// its owner alone: 0600 in a 0700 folder. When both keys are empty the file
// is removed.
func saveAuthKeys(apiKey, sttKey string) error {
	path, err := authPath()
	if err != nil {
		return err
	}
	apiKey = strings.TrimSpace(apiKey)
	sttKey = strings.TrimSpace(sttKey)
	if apiKey == "" && sttKey == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var stored authFile
	if apiKey != "" {
		if stored.Protected, err = sealAuthKey(apiKey); err != nil {
			return err
		}
	}
	if sttKey != "" {
		if stored.STTProtected, err = sealAuthKey(sttKey); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return err
	}
	return writeAuthAtomic(path, append(data, '\n'))
}

// writeAuthAtomic writes auth.json beside itself and renames it over, so a
// crash leaves the old key file or the new one, never a truncated one.
func writeAuthAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".auth-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	_ = os.Chmod(name, 0o600)
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
