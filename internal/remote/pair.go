package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

const (
	pairTTL      = 120 * time.Second
	pairMaxFails = 5
	pairLock     = 5 * time.Minute
)

// pairState is the one-time pairing code: six digits, 120 s, five wrong
// tries lock pairing for five minutes (the desktop can regenerate the code
// to clear the lock).
type pairState struct {
	mu          sync.Mutex
	code        string
	expires     time.Time
	fails       int
	lockedUntil time.Time
	now         func() time.Time
}

func newPairState() *pairState { return &pairState{now: time.Now} }

func newPairCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "000000"
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// info returns the active code, minting one when there is none or it expired.
func (p *pairState) info() (string, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.infoLocked()
}

func (p *pairState) infoLocked() (string, time.Time) {
	now := p.now()
	if p.code == "" || !now.Before(p.expires) {
		p.code = newPairCode()
		p.expires = now.Add(pairTTL)
		p.fails = 0
	}
	return p.code, p.expires
}

// regenerate replaces the code and clears a lockout, as the desktop button
// does.
func (p *pairState) regenerate() (string, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.code = newPairCode()
	p.expires = p.now().Add(pairTTL)
	p.fails = 0
	p.lockedUntil = time.Time{}
	return p.code, p.expires
}

// check validates a code and consumes it on success. Wrong codes count
// toward the lockout.
func (p *pairState) check(code string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if now.Before(p.lockedUntil) {
		return ErrPairLocked
	}
	if p.code == "" || !now.Before(p.expires) {
		return ErrPairExpired
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(code)), []byte(p.code)) != 1 {
		p.fails++
		if p.fails >= pairMaxFails {
			p.lockedUntil = now.Add(pairLock)
			p.code = ""
			p.fails = 0
			return ErrPairLocked
		}
		return ErrPairBadCode
	}
	// A code is single use.
	p.code = ""
	p.fails = 0
	return nil
}

// pairPayload is what the phone signs when it pairs.
func pairPayload(code, name, platform, pubkey string) []byte {
	return []byte("yy-pair-v1\n" + code + "\n" + name + "\n" + platform + "\n" + pubkey)
}

// verifyPairSig checks the phone's proof of possession of its new key.
func verifyPairSig(pubkeyB64, sigB64 string, payload []byte) bool {
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pubkeyB64))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), payload, sig)
}
