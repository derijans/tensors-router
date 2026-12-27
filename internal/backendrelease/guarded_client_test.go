package backendrelease

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

const answerLifetimeSeconds = 60

func resolverFor(t *testing.T, names map[string]string) *net.Resolver {
	t.Helper()
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	go func() {
		buffer := make([]byte, 512)
		for {
			length, client, err := server.ReadFrom(buffer)
			if err != nil {
				return
			}
			_, _ = server.WriteTo(answerDNS(buffer[:length], names), client)
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _ string, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", server.LocalAddr().String())
	}}
}

func answerDNS(query []byte, names map[string]string) []byte {
	const headerLength, typeAndClassLength, addressRecord = 12, 4, 1
	var labels []string
	position := headerLength
	for query[position] != 0 {
		length := int(query[position])
		labels = append(labels, string(query[position+1:position+1+length]))
		position += length + 1
	}
	questionEnd := position + 1 + typeAndClassLength
	recordType := binary.BigEndian.Uint16(query[position+1:])
	address, known := names[strings.ToLower(strings.Join(labels, "."))]
	answer := append([]byte{}, query[:questionEnd]...)
	copy(answer[2:headerLength], []byte{0x81, 0x80, 0, 1, 0, 0, 0, 0, 0, 0})
	if !known {
		answer[3] |= 3
		return answer
	}
	if recordType != addressRecord {
		return answer
	}
	answer[7] = 1
	answer = append(answer, 0xc0, headerLength, 0, 1, 0, 1, 0, 0, 0, answerLifetimeSeconds, 0, 4)
	resolved := netip.MustParseAddr(address).As4()
	return append(answer, resolved[:]...)
}

func noProxy(*http.Request) (*url.URL, error) { return nil, nil }

func trustingServer(server *httptest.Server) *tls.Config {
	return server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
}

func guardExcept(server *httptest.Server) func(netip.AddrPort) bool {
	permitted := netip.MustParseAddrPort(server.Listener.Addr().String())
	return func(target netip.AddrPort) bool { return target != permitted && isInternalAddress(target) }
}

func expectContent(t *testing.T, client *http.Client, address string) {
	t.Helper()
	response, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if content, err := io.ReadAll(response.Body); err != nil || string(content) != "content" {
		t.Fatalf("content = %q (%v)", content, err)
	}
}

func TestRedirectsCannotReachInternalServices(t *testing.T) {
	var internalRequests atomic.Int32
	internal := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { internalRequests.Add(1) }))
	defer internal.Close()
	insecure := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { internalRequests.Add(1) }))
	defer insecure.Close()
	_, internalPort, err := net.SplitHostPort(internal.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	var redirects map[string]string
	download := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if target, redirected := redirects[request.URL.Path]; redirected {
			http.Redirect(writer, request, target, http.StatusFound)
			return
		}
		if request.Header.Get("Referer") != "" || request.Header.Get("Authorization") != "" {
			t.Errorf("headers = %v", request.Header)
		}
		_, _ = writer.Write([]byte("content"))
	}))
	defer download.Close()
	redirects = map[string]string{
		"/http":          insecure.URL,
		"/loopback":      internal.URL,
		"/metadata-name": "https://metadata.test/latest",
		"/loopback-name": "https://loopback.test:" + internalPort,
		"/with-secret":   strings.Replace(download.URL, "https://", "https://user:secret@", 1) + "/file",
		"/loop":          "/loop",
		"/one":           "/two", "/two": "/three", "/three": "/four", "/four": "/five", "/five": "/file",
	}
	guard := networkGuard{proxyFor: noProxy, refuses: guardExcept(download), resolver: resolverFor(t, map[string]string{"metadata.test": "169.254.169.254", "loopback.test": "127.0.0.1"})}
	client := guard.client(trustingServer(download))

	for path, want := range map[string]error{
		"/http": errInsecureAddress, "/loopback": ErrRefusedAddress, "/metadata-name": ErrRefusedAddress, "/loopback-name": ErrRefusedAddress,
		"/with-secret": errAddressWithSecret, "/loop": errTooManyRedirects,
	} {
		response, err := client.Get(download.URL + path)
		if err == nil {
			_ = response.Body.Close()
		}
		if !errors.Is(err, want) {
			t.Errorf("%s = %v, want %v", path, err, want)
		}
	}
	if internalRequests.Load() != 0 {
		t.Errorf("internal services got %d requests", internalRequests.Load())
	}
	expectContent(t, client, download.URL+"/one?token=x")
}

func TestThePublicClientRefusesLoopback(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "")
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	response, err := NewGuardedClient().Get(server.URL)
	if err == nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, ErrRefusedAddress) {
		t.Fatalf("got %v", err)
	}
}

func TestAddressesOfInternalServicesAreRefused(t *testing.T) {
	for address, refused := range map[string]bool{
		"127.0.0.1": true, "127.8.8.8": true, "::1": true, "::ffff:127.0.0.1": true, "64:ff9b::a9fe:a9fe": true,
		"169.254.169.254": true, "fe80::1": true, "224.0.0.1": true, "ff02::1": true, "0.0.0.0": true, "0.1.2.3": true, "::": true, "255.255.255.255": true,
		"192.168.1.20": false, "10.0.0.5": false, "172.16.3.4": false, "fd00::5": false, "140.82.121.4": false, "2606:50c0:8000::154": false,
	} {
		if got := isInternalAddress(netip.AddrPortFrom(netip.MustParseAddr(address), 443)); got != refused {
			t.Errorf("%s refused = %t, want %t", address, got, refused)
		}
	}
}

func TestAProxyGetsOnlyCheckedNames(t *testing.T) {
	download := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte("content")) }))
	defer download.Close()
	var tunnels atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		tunnels.Add(1)
		target, err := net.Dial("tcp", download.Listener.Addr().String())
		if err != nil {
			t.Error(err)
			return
		}
		writer.WriteHeader(http.StatusOK)
		client, buffered, err := http.NewResponseController(writer).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		go func() {
			_, _ = io.Copy(target, buffered)
			_ = target.Close()
		}()
		_, _ = io.Copy(client, target)
		_ = client.Close()
	}))
	defer proxy.Close()
	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	guard := networkGuard{
		proxyFor: func(*http.Request) (*url.URL, error) { return proxyURL, nil },
		refuses:  isInternalAddress,
		resolver: resolverFor(t, map[string]string{"metadata.test": "169.254.169.254"}),
	}
	tlsConfig := trustingServer(download)
	client := guard.client(tlsConfig)
	for _, host := range []string{"127.0.0.1", "[::1]", "localhost", "router.localhost", "localhost.", "metadata.test", "2130706433", "0x7f.1"} {
		response, err := client.Get("https://" + host + "/file")
		if err == nil {
			_ = response.Body.Close()
		}
		if !errors.Is(err, ErrRefusedAddress) {
			t.Errorf("%s = %v", host, err)
		}
	}
	if tunnels.Load() != 0 {
		t.Fatalf("the proxy was asked %d times", tunnels.Load())
	}
	expectContent(t, client, "https://example.com/file")
	if tunnels.Load() != 1 {
		t.Fatalf("the proxy was asked %d times", tunnels.Load())
	}
}
