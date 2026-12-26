package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"os"
	"strings"
)

func normalizedSHA256(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func hashMatches(actual hash.Hash, expected []byte) bool {
	return bytes.Equal(actual.Sum(nil), expected)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func fileMatchesSHA256(path string, expected string) bool {
	expectedHash, err := hex.DecodeString(strings.TrimSpace(expected))
	if err != nil || len(expectedHash) != sha256.Size {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	actual := sha256.New()
	if _, err := io.Copy(actual, file); err != nil {
		return false
	}
	return hashMatches(actual, expectedHash)
}

func fileSHA256Hex(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	actual := sha256.New()
	if _, err := io.Copy(actual, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(actual.Sum(nil)), nil
}
