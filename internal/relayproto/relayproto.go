// Package relayproto is the wire contract of yy's blind relay
// ("yy-relay/1"): a host registers and proves it holds its Ed25519 identity
// key, a phone dials the host's key hash, the host attaches with the
// one-time ticket the relay hands it, and from then on the relay forwards
// binary frames verbatim between the two ends. It depends on the standard
// library only, so the phone client, the desktop host agent and the relay
// server share one definition.
package relayproto

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// Protocol names the wire contract in /healthz and domain-separates the
// registration proof.
const Protocol = "yy-relay/1"

// Version is the only control-frame version the relay accepts.
const Version = 1

// MaxFrame bounds one WebSocket message on any relay leg: a TLS record is at
// most about 16 KiB, so a megabyte is a generous ceiling that still stops a
// peer from making the other end buffer without bound.
const MaxFrame = 1 << 20

// Message types of the text control frames.
const (
	TypeRegister   = "register"
	TypeChallenge  = "challenge"
	TypeProve      = "prove"
	TypeRegistered = "registered"
	TypeIncoming   = "incoming"
	TypeDial       = "dial"
	TypeAttach     = "attach"
	TypeReady      = "ready"
	TypePing       = "ping"
	TypePong       = "pong"
	TypeError      = "error"
)

// Error codes carried by error frames and mirrored in the close code.
const (
	CodeBadRequest    = "bad-request"
	CodeUnauthorized  = "unauthorized"
	CodeAuthFailed    = "auth-failed"
	CodeInvalidTicket = "invalid-ticket"
	CodeHostOffline   = "host-offline"
	CodeTimeout       = "timeout"
	CodeBusy          = "busy"
	CodeReplaced      = "replaced"
	CodeHeartbeat     = "heartbeat-timeout"
)

// CloseCode is the application-defined WebSocket close code sent with each
// error (4000-4999 is reserved for applications by RFC 6455).
type CloseCode int

// Close codes, one per error class.
const (
	CloseBadRequest   CloseCode = 4000
	CloseUnauthorized CloseCode = 4001
	CloseReplaced     CloseCode = 4003
	CloseHostOffline  CloseCode = 4004
	CloseTimeout      CloseCode = 4008
	CloseBusy         CloseCode = 4029
)

// CodeFor maps an error code to its WebSocket close code.
func CodeFor(code string) CloseCode {
	switch code {
	case CodeUnauthorized, CodeAuthFailed, CodeInvalidTicket:
		return CloseUnauthorized
	case CodeReplaced:
		return CloseReplaced
	case CodeHostOffline:
		return CloseHostOffline
	case CodeTimeout, CodeHeartbeat:
		return CloseTimeout
	case CodeBusy:
		return CloseBusy
	default:
		return CloseBadRequest
	}
}

// CodeFromClose maps a WebSocket close code back to the error code it
// stands for ("" when it is not one of the relay's application codes).
func CodeFromClose(c CloseCode) string {
	switch c {
	case CloseBadRequest:
		return CodeBadRequest
	case CloseUnauthorized:
		return CodeUnauthorized
	case CloseReplaced:
		return CodeReplaced
	case CloseHostOffline:
		return CodeHostOffline
	case CloseTimeout:
		return CodeTimeout
	case CloseBusy:
		return CodeBusy
	default:
		return ""
	}
}

// Message is one text control frame. Only the fields that belong to Type
// are set.
type Message struct {
	Type        string `json:"type"`
	V           int    `json:"v,omitempty"`
	PublicKey   string `json:"publicKey,omitempty"`
	Auth        string `json:"auth,omitempty"`
	Nonce       string `json:"nonce,omitempty"`
	Proof       string `json:"proof,omitempty"`
	HeartbeatMS int    `json:"heartbeatMs,omitempty"`
	StreamID    string `json:"streamId,omitempty"`
	Ticket      string `json:"ticket,omitempty"`
	Target      string `json:"target,omitempty"`
	T           int64  `json:"t,omitempty"`
	Code        string `json:"code,omitempty"`
	Message     string `json:"message,omitempty"`
}

// Encode marshals a control frame.
func Encode(m Message) ([]byte, error) { return json.Marshal(m) }

// Decode parses a control frame, rejecting empty or malformed ones.
func Decode(data []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		return Message{}, errors.New("relay: malformed control frame")
	}
	if strings.TrimSpace(m.Type) == "" {
		return Message{}, errors.New("relay: control frame has no type")
	}
	return m, nil
}

// KeyHash is base64url(SHA256(publicKey)) without padding: 43 URL-safe
// characters, the index a relay files a host under.
func KeyHash(pub []byte) string {
	sum := sha256.Sum256(pub)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ValidKeyHash reports whether s is 43 base64url characters (an unpadded
// 32-byte hash).
func ValidKeyHash(s string) bool {
	if len(s) != 43 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

// proofInput domain-separates the registration proof from any other
// signature the host key might make.
func proofInput(nonce string) []byte {
	return []byte(Protocol + ":register:" + nonce)
}

// SignProof signs the relay's nonce with the host's Ed25519 key.
func SignProof(priv ed25519.PrivateKey, nonce string) string {
	return base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, proofInput(nonce)))
}

// VerifyProof checks a host's registration proof against its public key.
func VerifyProof(pub ed25519.PublicKey, nonce, proof string) bool {
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(proof))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pub, proofInput(nonce), sig)
}

// DecodeKey decodes an unpadded base64url public key of exactly 32 bytes.
func DecodeKey(s string) (ed25519.PublicKey, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, false
	}
	return ed25519.PublicKey(raw), true
}

// EncodeKey encodes a public key as unpadded base64url.
func EncodeKey(pub ed25519.PublicKey) string {
	return base64.RawURLEncoding.EncodeToString(pub)
}

// NewNonce returns a fresh 32-byte challenge as unpadded base64url.
func NewNonce() string { return randomToken(32) }

// NewTicket returns a fresh 32-byte one-time ticket as unpadded base64url.
func NewTicket() string { return randomToken(32) }

// NewStreamID returns a fresh 16-byte stream id as unpadded base64url.
func NewStreamID() string { return randomToken(16) }

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
