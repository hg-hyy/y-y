package relayclient

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/relayproto"
	"yy/internal/seal"
)

// Identity is the desktop's relay identity: an Ed25519 key pair the relay
// files it under (the key hash of the public key). The same key across runs
// keeps the host key a phone remembers valid, so it is kept in
// ~/.yy/relay.json, signed with seal.
type Identity struct {
	Key     ed25519.PrivateKey
	KeyHash string
}

type identityFile struct {
	Version   int    `json:"version"`
	Key       string `json:"key"`
	PublicKey string `json:"public_key"`
}

// LoadIdentity reads the relay identity at path, creating a fresh one when
// the file does not exist yet. A file that fails its seal signature check
// is an error and is left untouched: silently replacing it would change the
// host key every phone was given.
func LoadIdentity(path string) (Identity, error) {
	if strings.TrimSpace(path) == "" {
		return Identity{}, errors.New("relay: no identity path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return Identity{}, fmt.Errorf("relay identity: %w", err)
		}
		return createIdentity(path)
	}
	if !seal.VerifyFile(path, data) {
		return Identity{}, errors.New("relay identity file failed its signature check; move " + path + " away to generate a new identity")
	}
	var f identityFile
	if err := json.Unmarshal(data, &f); err != nil || f.Version != 1 {
		return Identity{}, errors.New("relay identity file is not a version 1 identity")
	}
	seed, err := base64.RawURLEncoding.DecodeString(f.Key)
	if err != nil || len(seed) != ed25519.SeedSize {
		return Identity{}, errors.New("relay identity file has a bad key")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	if f.PublicKey != "" && f.PublicKey != relayproto.EncodeKey(pub) {
		return Identity{}, errors.New("relay identity file has a key that does not match its public key")
	}
	return Identity{Key: priv, KeyHash: relayproto.KeyHash(pub)}, nil
}

// createIdentity makes a new Ed25519 identity and writes it, signed, to path.
func createIdentity(path string) (Identity, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Identity{}, err
	}
	seed := priv.Seed()
	f := identityFile{
		Version:   1,
		Key:       base64.RawURLEncoding.EncodeToString(seed),
		PublicKey: relayproto.EncodeKey(pub),
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return Identity{}, err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Identity{}, fmt.Errorf("relay identity: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return Identity{}, fmt.Errorf("relay identity: %w", err)
	}
	if err := seal.SignFile(path, data); err != nil {
		return Identity{}, fmt.Errorf("relay identity: %w", err)
	}
	return Identity{Key: priv, KeyHash: relayproto.KeyHash(pub)}, nil
}
