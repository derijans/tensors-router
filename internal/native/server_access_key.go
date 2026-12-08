package native

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

const (
	sdServerAPIKeyFilePattern = "sd-server-api-key-*"
	serverAccessKeyBytes      = 32
	serverAccessKeyHeader     = "X-Api-Key"
)

type serverAccessKey struct {
	filePattern string

	mu    sync.RWMutex
	value string
	path  string
}

func newServerAccessKey(filePattern string) *serverAccessKey {
	return &serverAccessKey{filePattern: filePattern}
}

func (key *serverAccessKey) issue(dir string) (string, error) {
	secret := make([]byte, serverAccessKeyBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	absoluteDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	file, err := os.CreateTemp(absoluteDir, key.filePattern)
	if err != nil {
		return "", err
	}
	encoded := hex.EncodeToString(secret)
	_, writeErr := file.WriteString(encoded)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	key.mu.Lock()
	key.value, key.path = encoded, file.Name()
	key.mu.Unlock()
	return file.Name(), nil
}

func (key *serverAccessKey) current() (string, string) {
	key.mu.RLock()
	defer key.mu.RUnlock()
	return key.value, key.path
}

func (key *serverAccessKey) secrets() []string {
	value, path := key.current()
	if value == "" {
		return nil
	}
	return []string{value, path}
}

type accessKeyTransport struct {
	key  *serverAccessKey
	base http.RoundTripper
}

func (transport accessKeyTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	value, _ := transport.key.current()
	keyed := request.Clone(request.Context())
	keyed.Header.Set(serverAccessKeyHeader, value)
	return transport.base.RoundTrip(keyed)
}

func loopbackTransport() http.RoundTripper {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return transport
}
