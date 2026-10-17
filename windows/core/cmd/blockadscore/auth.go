package main

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
)

func newAPIToken(dir string) (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes)
	if err := os.WriteFile(filepath.Join(dir, "api.token"), []byte(token), 0600); err != nil {
		return "", err
	}
	return token, nil
}
