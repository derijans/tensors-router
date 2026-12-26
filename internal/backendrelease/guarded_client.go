package backendrelease

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	maximumRedirects     = 5
	connectTimeout       = 30 * time.Second
	answerTimeout        = 60 * time.Second
	idleConnectionExpiry = 90 * time.Second
)

var (
	ErrRefusedAddress = errors.New("downloads must not reach loopback, link-local, multicast or unspecified addresses")

	errInsecureAddress   = errors.New("downloads must use https, also after a redirect")
	errAddressWithSecret = errors.New("download addresses must not contain a user name or password")
	errTooManyRedirects  = fmt.Errorf("the download was redirected more than %d times", maximumRedirects)

	numericHostEnding = regexp.MustCompile(`(?i)(^|\.)(0x[0-9a-f]*|[0-9]+)$`)
	translatedIPv4    = netip.MustParsePrefix("64:ff9b::/96")
	thisNetwork       = netip.MustParsePrefix("0.0.0.0/8")
	limitedBroadcast  = netip.MustParseAddr("255.255.255.255")
)

func NewGuardedClient() *http.Client {
	return networkGuard{proxyFor: http.ProxyFromEnvironment, resolver: net.DefaultResolver, refuses: isInternalAddress}.client(nil)
}

type networkGuard struct {
	proxyFor func(*http.Request) (*url.URL, error)
	resolver *net.Resolver
	refuses  func(netip.AddrPort) bool
}

func (guard networkGuard) client(tlsConfig *tls.Config) *http.Client {
	direct := &net.Dialer{Timeout: connectTimeout, Resolver: guard.resolver, ControlContext: guard.checkConnection}
	toProxy := &net.Dialer{Timeout: connectTimeout, Resolver: guard.resolver}
	return &http.Client{
		CheckRedirect: checkRedirect,
		Transport: guardedTransport{
			guard:   guard,
			direct:  newTransport(direct, nil, tlsConfig),
			proxied: newTransport(toProxy, guard.proxyFor, tlsConfig),
		},
	}
}

func newTransport(dialer *net.Dialer, proxy func(*http.Request) (*url.URL, error), tlsConfig *tls.Config) *http.Transport {
	return &http.Transport{
		Proxy:                 proxy,
		DialContext:           dialer.DialContext,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   connectTimeout,
		ResponseHeaderTimeout: answerTimeout,
		IdleConnTimeout:       idleConnectionExpiry,
		ForceAttemptHTTP2:     true,
	}
}

func checkRedirect(next *http.Request, earlier []*http.Request) error {
	next.Header.Del("Referer")
	if len(earlier) > maximumRedirects {
		return errTooManyRedirects
	}
	return nil
}

type guardedTransport struct {
	guard   networkGuard
	direct  http.RoundTripper
	proxied http.RoundTripper
}

func (transport guardedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "https" {
		return nil, errInsecureAddress
	}
	if request.URL.User != nil {
		return nil, errAddressWithSecret
	}
	proxy, err := transport.guard.proxyFor(request)
	if err != nil {
		return nil, errors.New("the configured proxy address cannot be used")
	}
	if proxy == nil {
		return transport.direct.RoundTrip(request)
	}
	if err := transport.guard.checkNameForProxy(request.Context(), request.URL.Hostname()); err != nil {
		return nil, err
	}
	return transport.proxied.RoundTrip(request)
}

func (guard networkGuard) checkConnection(_ context.Context, _ string, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil || guard.refuses(target) {
		return ErrRefusedAddress
	}
	return nil
}

func (guard networkGuard) checkNameForProxy(ctx context.Context, host string) error {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if address, err := netip.ParseAddr(host); err == nil {
		return guard.checkAddresses(address)
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || numericHostEnding.MatchString(host) {
		return ErrRefusedAddress
	}
	addresses, err := guard.resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return ctx.Err()
	}
	return guard.checkAddresses(addresses...)
}

func (guard networkGuard) checkAddresses(addresses ...netip.Addr) error {
	for _, address := range addresses {
		if guard.refuses(netip.AddrPortFrom(address, 443)) {
			return ErrRefusedAddress
		}
	}
	return nil
}

func isInternalAddress(target netip.AddrPort) bool {
	address := target.Addr().Unmap().WithZone("")
	if translatedIPv4.Contains(address) {
		full := address.As16()
		address = netip.AddrFrom4([4]byte(full[12:]))
	}
	return !address.IsValid() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsMulticast() || address.IsUnspecified() ||
		thisNetwork.Contains(address) || address == limitedBroadcast
}

func WithoutAddress(err error) error {
	var requestError *url.Error
	if errors.As(err, &requestError) {
		return requestError.Err
	}
	return err
}
