package mcp

import (
	"net/netip"
	"testing"
)

func TestAllowedDialAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		addr         string
		allowPrivate bool
		want         bool
	}{
		{"8.8.8.8", false, true},
		{"8.8.8.8", true, true},
		{"93.184.216.34", false, true},
		{"10.0.0.1", false, false},
		{"10.0.0.1", true, true},
		{"172.16.5.4", false, false},
		{"172.16.5.4", true, true},
		{"192.168.1.1", false, false},
		{"192.168.1.1", true, true},
		{"127.0.0.1", false, false},
		{"127.0.0.1", true, true},
		{"::1", false, false},
		{"::1", true, true},
		{"fc00::1", false, false},
		{"fc00::1", true, true},
		{"169.254.169.254", false, false},
		{"169.254.169.254", true, false},
		{"fe80::1", false, false},
		{"fe80::1", true, false},
		{"100.64.0.1", false, false},
		{"100.64.0.1", true, false},
		{"0.0.0.0", false, false},
		{"0.0.0.0", true, false},
		{"::", false, false},
		{"224.0.0.1", false, false},
		{"ff02::1", false, false},
		{"192.0.2.10", false, false},
		{"198.18.0.1", false, false},
		{"240.0.0.1", false, false},
		{"2001:db8::1", false, false},
		{"::ffff:127.0.0.1", false, false},
		{"::ffff:127.0.0.1", true, true},
		{"::ffff:169.254.169.254", true, false},
	}

	for _, tc := range tests {
		addr := netip.MustParseAddr(tc.addr)
		if got := allowedDialAddr(addr, tc.allowPrivate); got != tc.want {
			t.Errorf("allowedDialAddr(%s, allowPrivate=%v) = %v, want %v", tc.addr, tc.allowPrivate, got, tc.want)
		}
	}
	if allowedDialAddr(netip.Addr{}, true) {
		t.Error("allowedDialAddr(invalid, true) = true, want false")
	}
}
