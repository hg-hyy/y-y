package relayproto

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
)

func TestKeyHashFormat(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	h := KeyHash(pub)
	if len(h) != 43 || !ValidKeyHash(h) {
		t.Fatalf("key hash %q (len %d) is not 43 base64url chars", h, len(h))
	}
	for _, bad := range []string{"", "short", strings.Repeat("a", 42), strings.Repeat("a", 44), strings.Repeat("+", 43), strings.Repeat("=", 43)} {
		if ValidKeyHash(bad) {
			t.Errorf("ValidKeyHash(%q) = true", bad)
		}
	}
	// The hash is deterministic and URL safe.
	if KeyHash(pub) != h || strings.ContainsAny(h, "+/=") {
		t.Errorf("key hash is not stable unpadded base64url: %q", h)
	}
}

func TestKeyEncoding(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := EncodeKey(pub)
	got, ok := DecodeKey(enc)
	if !ok || !bytesEqual(got, pub) {
		t.Fatalf("DecodeKey(%q) = %v, %v", enc, got, ok)
	}
	for _, bad := range []string{"", "AAAA", enc + "="} {
		if _, ok := DecodeKey(bad); ok {
			t.Errorf("DecodeKey(%q) = true", bad)
		}
	}
	_ = priv
}

func TestProofRoundTrip(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	nonce := NewNonce()
	proof := SignProof(priv, nonce)
	if !VerifyProof(pub, nonce, proof) {
		t.Fatal("valid proof rejected")
	}
	if VerifyProof(pub, "another-nonce", proof) {
		t.Fatal("proof accepted for a different nonce")
	}
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	if VerifyProof(otherPub, nonce, proof) {
		t.Fatal("proof accepted for a different key")
	}
	if VerifyProof(pub, nonce, "not-a-signature") {
		t.Fatal("malformed proof accepted")
	}
}

func TestControlFrames(t *testing.T) {
	data, err := Encode(Message{Type: TypeDial, V: 1, Target: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(data)
	if err != nil || m.Type != TypeDial || m.V != 1 || m.Target != "abc" {
		t.Fatalf("decode = %+v, %v", m, err)
	}
	if _, err := Decode([]byte("not json")); err == nil {
		t.Error("malformed frame accepted")
	}
	if _, err := Decode([]byte(`{"v":1}`)); err == nil {
		t.Error("frame without type accepted")
	}
}

func TestRandomTokensAndCodes(t *testing.T) {
	if a, b := NewNonce(), NewNonce(); a == b || len(a) < 40 {
		t.Errorf("nonces not distinct 32-byte tokens: %q %q", a, b)
	}
	if a, b := NewTicket(), NewTicket(); a == b || len(a) < 40 {
		t.Errorf("tickets not distinct 32-byte tokens: %q %q", a, b)
	}
	if id := NewStreamID(); len(id) < 20 {
		t.Errorf("stream id too short: %q", id)
	}
	for code, want := range map[string]CloseCode{
		CodeUnauthorized: CloseUnauthorized, CodeAuthFailed: CloseUnauthorized,
		CodeInvalidTicket: CloseUnauthorized, CodeReplaced: CloseReplaced,
		CodeHostOffline: CloseHostOffline, CodeTimeout: CloseTimeout,
		CodeHeartbeat: CloseTimeout, CodeBusy: CloseBusy,
		CodeBadRequest: CloseBadRequest, "unknown": CloseBadRequest,
	} {
		if got := CodeFor(code); got != want {
			t.Errorf("CodeFor(%q) = %d, want %d", code, got, want)
		}
	}
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
