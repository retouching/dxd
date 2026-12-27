package upload

import (
	"net/netip"
	"slices"
	"testing"
)

func TestRangesOf(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		block, address string
		inside         bool
	}{
		{"192.0.2.1", "192.0.2.1", true},
		{"192.0.2.1", "192.0.2.2", false},
		{"192.0.2.77/24", "192.0.2.1", true},
		{"0.0.0.0/0", "192.0.2.1", true},
		{"192.0.2.0/24", "::ffff:192.0.2.1", true},
		{"::ffff:192.0.2.1", "192.0.2.1", true},
		{"::/0", "192.0.2.1", false},
		{"2001:DB8::/32", "2001:db8:1::1", true},
		{"2001:db8:1::1", "2001:db8:1::1%eth0", true},
		{"2001:db8:2::/48", "2001:db8:1::1", false},
		{"::/0", "2001:db8:1::1", true},
	} {
		prefix, ok := ParseRange(tt.block)
		if !ok {
			t.Fatalf("ParseRange(%q) refused a valid range", tt.block)
		}
		if got := slices.Contains(rangesOf(netip.MustParseAddr(tt.address)), prefix.String()); got != tt.inside {
			t.Errorf("rangesOf(%q) holds %s = %v; want %v", tt.address, prefix, got, tt.inside)
		}
	}
	if got := len(rangesOf(netip.MustParseAddr("2001:db8::1"))); got != 129 {
		t.Errorf("%d ranges of an IPv6 address; want 129", got)
	}
}
