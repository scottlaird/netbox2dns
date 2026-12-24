package netbox2dns

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const testZoneFile = `$ORIGIN example.com.
$TTL 300
@ IN SOA ns1.example.com. admin.example.com. 2024010100 3600 600 86400 300
@ IN NS ns1.example.com.
ns1 IN A 10.0.0.1
`

func TestZoneFileSharedName(t *testing.T) {
	cz := &ConfigZone{Name: "example.com", Filename: filepath.Join(t.TempDir(), "example.com"), TTL: 300}
	if err := os.WriteFile(cz.Filename, []byte(testZoneFile), 0o600); err != nil {
		t.Fatal(err)
	}
	zfd, err := NewZoneFileDNS(t.Context(), cz)
	if err != nil {
		t.Fatalf("NewZoneFileDNS got error %v, want nil", err)
	}
	values := func() []string {
		var got []string
		for _, rr := range zfd.zone.Records["sw1.example.com"] {
			got = append(got, rr.Value.(string))
		}
		return got
	}

	r := &Record{Name: "sw1.example.com.", Type: "A", TTL: 300, Rrdatas: []string{"10.0.0.2", "10.0.0.3"}}
	if err := zfd.WriteRecord(cz, r); err != nil {
		t.Fatalf("WriteRecord got error %v, want nil", err)
	}
	if got := values(); !slices.Equal(got, r.Rrdatas) {
		t.Errorf("after WriteRecord got %v, want %v", got, r.Rrdatas)
	}
	if err := zfd.RemoveRecord(cz, r); err != nil {
		t.Fatalf("RemoveRecord got error %v, want nil", err)
	}
	if got := values(); len(got) != 0 {
		t.Errorf("after RemoveRecord got %v, want none", got)
	}
}
