//go:build !windows

// Package dpapi encrypts small secrets with the Windows Data Protection API
// so that copying a file away from the current Windows account does not
// carry a usable secret. On other systems it passes bytes through and the
// file's 0600 mode is the protection.
package dpapi

import "errors"

// Protect returns data unchanged outside Windows.
func Protect(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("dpapi: empty secret")
	}
	return append([]byte(nil), data...), nil
}

// Unprotect returns blob unchanged outside Windows.
func Unprotect(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, errors.New("dpapi: empty blob")
	}
	return append([]byte(nil), blob...), nil
}
