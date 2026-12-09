package certgen

import (
	"net"
	"slices"
	"testing"
)

func TestInterfaceHostsSkipLinkLocalAddresses(t *testing.T) {
	addresses := []net.Addr{
		&net.IPNet{IP: net.ParseIP("192.168.1.20"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("169.254.3.4"), Mask: net.CIDRMask(16, 32)},
		&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)},
		&net.IPAddr{IP: net.ParseIP("2001:db8::20")},
		&net.IPAddr{},
	}
	if hosts := interfaceHosts(addresses); !slices.Equal(hosts, []string{"192.168.1.20", "2001:db8::20"}) {
		t.Fatalf("interface hosts %v", hosts)
	}
}

func TestMergeHostsKeepsFirstSpellingAndOrder(t *testing.T) {
	merged := MergeHosts([]string{"Worker.LAN", "", "0.0.0.0", "10.0.0.7"}, []string{"worker.lan", "[2001:db8::1]", "::", "10.0.0.7", "master.lan"})
	if !slices.Equal(merged, []string{"Worker.LAN", "10.0.0.7", "2001:db8::1", "master.lan"}) {
		t.Fatalf("merged hosts %v", merged)
	}
}
