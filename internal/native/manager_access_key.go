package native

import (
	"net/http"
	"os"
)

func (manager *Manager) protectWithAccessKey(key *serverAccessKey) {
	manager.accessKey = key
	manager.client.Transport = accessKeyTransport{key: key, base: loopbackTransport()}
	manager.backendClient = &http.Client{
		Transport:     accessKeyTransport{key: key, base: loopbackTransport()},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (manager *Manager) HTTPClient() *http.Client {
	return manager.backendClient
}

func (manager *Manager) withLaunchAccessKey(args []string) ([]string, func(), error) {
	if manager.accessKey == nil {
		return args, func() {}, nil
	}
	path, err := manager.accessKey.issue(manager.config.DataDir)
	if err != nil {
		return nil, nil, err
	}
	revoke := func() { _ = os.Remove(path) }
	return append(append([]string{}, args...), "--api-key-file", path), revoke, nil
}

func (manager *Manager) loadCaptureSecrets() []string {
	if manager.accessKey == nil {
		return nil
	}
	return manager.accessKey.secrets()
}
