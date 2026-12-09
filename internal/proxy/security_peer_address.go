package proxy

import (
	"net"
	"net/netip"
	"net/url"
	"strings"

	"tensors-router/internal/certgen"
)

const (
	maxDNSNameLength  = 253
	maxDNSLabelLength = 63
)

func observedPeerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		return ""
	}
	return certificateIP(host)
}

func certificateHost(value string) string {
	host := certgen.BindHost(value)
	if ip := certificateIP(host); ip != "" {
		return ip
	}
	if validDNSName(host) {
		return host
	}
	return ""
}

func urlCertificateHost(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return certificateHost(parsed.Host)
}

func certificateIP(value string) string {
	address, err := netip.ParseAddr(certgen.UnbracketHost(value))
	if err != nil {
		return ""
	}
	address = address.WithZone("").Unmap()
	if address.IsUnspecified() || address.IsMulticast() || address.IsLinkLocalUnicast() {
		return ""
	}
	return address.String()
}

func validDNSName(name string) bool {
	if name == "" || len(name) > maxDNSNameLength {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if !validDNSLabel(label) {
			return false
		}
	}
	return true
}

func validDNSLabel(label string) bool {
	if label == "" || len(label) > maxDNSLabelLength || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
		return false
	}
	for _, character := range label {
		if !isDNSLabelCharacter(character) {
			return false
		}
	}
	return true
}

func isDNSLabelCharacter(character rune) bool {
	return character == '-' || character >= '0' && character <= '9' || character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
}
