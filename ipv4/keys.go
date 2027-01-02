// Package ipv4 manages offline WireGuard enrollment for owner-operated devices.
// It does not create network interfaces, bind sockets, change routes, edit
// firewall rules or provide a WireGuard implementation.
package ipv4

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
)

var (
	ErrPublicKey  = errors.New("expected a WireGuard public key")
	ErrPrivateKey = errors.New("expected the matching local WireGuard private key")
)

func decodeKey(raw []byte) ([]byte, bool) {
	if len(raw) != 44 {
		return nil, false
	}
	dst := make([]byte, 33)
	n, err := base64.StdEncoding.Strict().Decode(dst, raw)
	if err != nil || n != 32 || bytes.Equal(dst[:n], make([]byte, 32)) {
		clear(dst)
		return nil, false
	}
	return dst[:n], true
}

func validPublicKey(key string) bool {
	b, ok := decodeKey([]byte(key))
	if !ok || b[31]&0x80 != 0 {
		return false
	}
	_, err := ecdh.X25519().NewPublicKey(b)
	return err == nil
}

// KeyFile accepts the one-line public output from wg pubkey.
func KeyFile(data []byte) (string, error) {
	key := string(oneLine(data))
	if !validPublicKey(key) {
		return "", ErrPublicKey
	}
	return key, nil
}

func oneLine(b []byte) []byte {
	if bytes.HasSuffix(b, []byte("\r\n")) {
		return b[:len(b)-2]
	}
	return bytes.TrimSuffix(b, []byte("\n"))
}

// PublicKey derives the public half using Go's X25519 library. Only call it on
// the device that owns the key. Use wg genkey or the official app for keygen.
func PublicKey(private []byte) (string, error) {
	key, ok := decodeKey(oneLine(private))
	if !ok {
		return "", ErrPrivateKey
	}
	defer clear(key)
	local, err := ecdh.X25519().NewPrivateKey(key)
	if err != nil {
		return "", ErrPrivateKey
	}
	return base64.StdEncoding.EncodeToString(local.PublicKey().Bytes()), nil
}
