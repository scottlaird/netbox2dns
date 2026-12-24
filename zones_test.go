package netbox2dns

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/scottlaird/netboxlib/netbox"
)

func TestAddZonesSorted(t *testing.T) {
	z := NewZones()

	if z.Zones == nil {
		t.Errorf("z.Zones is nil, want map[string]*Zone")
	}

	a := &Zone{
		Name: "a.com",
	}
	b := &Zone{
		Name: "bb.com",
	}
	c := &Zone{
		Name: "ccc.com",
	}

	z.AddZone(b)
	z.AddZone(a)
	z.AddZone(c)

	if len(z.Zones) != 3 {
		t.Fatalf("len(z.Zones) got %d, want 3", len(z.Zones))
	}
	if z.Zones["a.com"] == nil {
		t.Error("z.Zones[\"a.com\"] got nil, want !nil")
	}
	if z.Zones["bb.com"] == nil {
		t.Error("z.Zones[\"bb.com\"] got nil, want !nil")
	}
	if z.Zones["ccc.com"] == nil {
		t.Error("z.Zones[\"ccc.com\"] got nil, want !nil")
	}

	if len(z.sortedZones) != 3 {
		t.Errorf("len(z.sortedZones) got %d, want 3", len(z.sortedZones))
	}
	if z.sortedZones[0].Name != "ccc.com" {
		t.Errorf("z.sortedZones[0].Name: got %q want %q", z.sortedZones[0].Name, "ccc.com")
	}
	if z.sortedZones[1].Name != "bb.com" {
		t.Errorf("z.sortedZones[1].Name: got %q want %q", z.sortedZones[1].Name, "bb.com")
	}
	if z.sortedZones[2].Name != "a.com" {
		t.Errorf("z.sortedZones[2].Name: got %q want %q", z.sortedZones[2].Name, "a.com")
	}
}

func TestReverseName4(t *testing.T) {
	addr := netip.MustParseAddr("1.2.3.4")
	want := "4.3.2.1.in-addr.arpa."

	got := reverseName4(addr)
	if got != want {
		t.Errorf("reverseName4(%s) wrong, got %q want %q", addr.String(), got, want)
	}

	got = ReverseName(addr)
	if got != want {
		t.Errorf("ReverseName(%s) wrong, got %q want %q", addr.String(), got, want)
	}
}

func TestReverseName6(t *testing.T) {
	addr := netip.MustParseAddr("1:2::3:4")
	want := "4.0.0.0.3.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.2.0.0.0.1.0.0.0.ip6.arpa."

	got := reverseName6(addr)
	if got != want {
		t.Errorf("reverseName6(%s) wrong, got %q want %q", addr.String(), got, want)
	}

	got = ReverseName(addr)
	if got != want {
		t.Errorf("ReverseName(%s) wrong, got %q want %q", addr.String(), got, want)
	}
}

// testZones returns Zones holding a DNS name for each address.
func testZones(t *testing.T, name string, addrs ...string) *Zones {
	t.Helper()
	z := NewZones()
	z.NewZone(&ConfigZone{Name: "example.com", TTL: 300})
	z.NewZone(&ConfigZone{Name: "10.in-addr.arpa", TTL: 300, DeleteEntries: true})
	z.NewZone(&ConfigZone{Name: "ip6.arpa", TTL: 300, DeleteEntries: true})

	var ips netbox.IPAddrs
	for _, a := range addrs {
		ips = append(ips, &netbox.IPAddr{Address: netip.MustParsePrefix(a), DNSName: name, Status: "active"})
	}
	if err := z.AddAddrs(ips); err != nil {
		t.Fatalf("AddAddrs(%v) got error %v, want nil", addrs, err)
	}
	return z
}

func TestAddAddrsSharedName(t *testing.T) {
	z := testZones(t, "sw1.example.com", "10.0.0.1/31", "1::1/127", "10.0.0.3/31", "1::3/127", "10.0.0.3/24")

	got := make(map[string][]string)
	for _, r := range z.Zones["example.com"].Records["sw1.example.com."] {
		if got[r.Type] != nil {
			t.Errorf("got more than one %s record, want 1", r.Type)
		}
		got[r.Type] = r.Rrdatas
	}
	if want := []string{"10.0.0.1", "10.0.0.3"}; !slices.Equal(got["A"], want) {
		t.Errorf("A record got %v, want %v", got["A"], want)
	}
	if want := []string{"1::1", "1::3"}; !slices.Equal(got["AAAA"], want) {
		t.Errorf("AAAA record got %v, want %v", got["AAAA"], want)
	}
	if got := len(z.Zones["10.in-addr.arpa"].Records); got != 2 {
		t.Errorf("got %d PTR records, want 2", got)
	}
}

func TestCompareSharedName(t *testing.T) {
	const name = "sw1.example.com"
	tests := []struct {
		desc         string
		older, newer []string
		remove, add  []string
	}{
		{desc: "unchanged", older: []string{"10.0.0.1/31", "10.0.0.3/31"}, newer: []string{"10.0.0.1/31", "10.0.0.3/31"}},
		{desc: "reordered", older: []string{"10.0.0.1/31", "10.0.0.3/31"}, newer: []string{"10.0.0.3/31", "10.0.0.1/31"}},
		{
			desc:   "address added",
			older:  []string{"10.0.0.1/31"},
			newer:  []string{"10.0.0.1/31", "10.0.0.3/31"},
			remove: []string{"10.0.0.1"},
			add:    []string{"10.0.0.1", "10.0.0.3"},
		},
		{
			desc:   "address removed",
			older:  []string{"10.0.0.1/31", "10.0.0.3/31"},
			newer:  []string{"10.0.0.3/31"},
			remove: []string{"10.0.0.1", "10.0.0.3"},
			add:    []string{"10.0.0.3"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			var remove, add []string
			for _, zd := range testZones(t, name, tc.older...).Compare(testZones(t, name, tc.newer...)) {
				if zd.Name != "example.com" {
					continue
				}
				if n := len(zd.RemoveRecords[name+"."]); n > 1 {
					t.Errorf("got %d removals, want at most 1", n)
				}
				if n := len(zd.AddRecords[name+"."]); n > 1 {
					t.Errorf("got %d additions, want at most 1", n)
				}
				for _, r := range zd.RemoveRecords[name+"."] {
					remove = r.Rrdatas
				}
				for _, r := range zd.AddRecords[name+"."] {
					add = r.Rrdatas
				}
			}
			if !slices.Equal(remove, tc.remove) {
				t.Errorf("removals got %v, want %v", remove, tc.remove)
			}
			if !slices.Equal(add, tc.add) {
				t.Errorf("additions got %v, want %v", add, tc.add)
			}
		})
	}
}
