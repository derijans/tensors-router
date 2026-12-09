package proxy

import (
	"strings"
	"testing"
)

func TestObservedPeerIPKeepsOnlyRoutableAddresses(t *testing.T) {
	cases := map[string]string{
		"10.0.0.7:51234":          "10.0.0.7",
		"[2001:db8::7]:51234":     "2001:db8::7",
		"[2001:db8::7%eth0]:5123": "2001:db8::7",
		"[::ffff:10.0.0.8]:5123":  "10.0.0.8",
		"[fe80::1%eth0]:5123":     "",
		"169.254.10.1:5123":       "",
		"0.0.0.0:5123":            "",
		"[ff02::1]:5123":          "",
		"10.0.0.7":                "",
		"not-an-address":          "",
	}
	for remoteAddr, want := range cases {
		if got := observedPeerIP(remoteAddr); got != want {
			t.Errorf("observedPeerIP(%q) = %q, want %q", remoteAddr, got, want)
		}
	}
}

func TestCertificateHostAcceptsOnlyIPsAndValidDNSNames(t *testing.T) {
	cases := map[string]string{
		"master.lan:8443":                 "master.lan",
		"Master-1.example.com":            "Master-1.example.com",
		"[2001:db8::1]:8443":              "2001:db8::1",
		"10.0.0.1":                        "10.0.0.1",
		"[fe80::1]:8443":                  "",
		"-bad.example":                    "",
		"bad-.example":                    "",
		"under_score.example":             "",
		"double..dot":                     "",
		"":                                "",
		"host with space":                 "",
		strings.Repeat("a", 64) + ".lan":  "",
		strings.Repeat("a.", 127) + "lan": "",
	}
	for value, want := range cases {
		if got := certificateHost(value); got != want {
			t.Errorf("certificateHost(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestURLCertificateHostReadsHostFromURL(t *testing.T) {
	if got := urlCertificateHost("https://worker.lan:8443/router"); got != "worker.lan" {
		t.Fatalf("urlCertificateHost = %q, want worker.lan", got)
	}
	if got := urlCertificateHost("://broken"); got != "" {
		t.Fatalf("urlCertificateHost of broken URL = %q, want empty", got)
	}
}
