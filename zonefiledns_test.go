package netbox2dns

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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
		for _, rr := range zfd.zone.Records["sw1.example.com."] {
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

func TestZoneFileRoundTrip(t *testing.T) {
	const header = "$TTL 300\n@ IN SOA ns1.example.com. admin.example.com. 2024010100 3600 600 86400 300\n@ IN NS ns1.example.com.\n"
	tests := []struct {
		desc, zone, extra string
		record            *Record
	}{
		{
			desc:   "A",
			zone:   "example.com",
			record: &Record{Name: "sw1.example.com.", Type: "A", TTL: 300, Rrdatas: []string{"10.0.0.2", "10.0.0.3"}},
		},
		{
			desc:   "AAAA",
			zone:   "example.com",
			record: &Record{Name: "sw1.example.com.", Type: "AAAA", TTL: 300, Rrdatas: []string{"1::2", "1::3"}},
		},
		{
			desc:   "PTR",
			zone:   "10.in-addr.arpa",
			record: &Record{Name: "2.0.0.10.in-addr.arpa.", Type: "PTR", TTL: 300, Rrdatas: []string{"sw1.example.com."}},
		},
		{
			desc:   "zone with MX",
			zone:   "example.com",
			extra:  "@ IN MX 10 mail.example.net.\n",
			record: &Record{Name: "sw1.example.com.", Type: "A", TTL: 300, Rrdatas: []string{"10.0.0.2"}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			cz := &ConfigZone{Name: tc.zone, Filename: filepath.Join(t.TempDir(), tc.zone), TTL: 300}
			if err := os.WriteFile(cz.Filename, []byte("$ORIGIN "+tc.zone+".\n"+header+tc.extra), 0o600); err != nil {
				t.Fatal(err)
			}
			open := func() *ZoneFileDNS {
				t.Helper()
				zfd, err := NewZoneFileDNS(t.Context(), cz)
				if err != nil {
					t.Fatalf("NewZoneFileDNS got error %v, want nil", err)
				}
				return zfd
			}
			// saved returns the keys of the records with tc.record's
			// name after saving zfd and reading the file back.
			saved := func(zfd *ZoneFileDNS) []string {
				t.Helper()
				if err := zfd.Save(cz); err != nil {
					t.Fatalf("Save got error %v, want nil", err)
				}
				zone, err := open().ImportZone(t.Context(), cz)
				if err != nil {
					t.Fatalf("ImportZone got error %v, want nil", err)
				}
				var got []string
				for _, r := range zone.Records[tc.record.Name] {
					got = append(got, r.key())
				}
				return got
			}

			zfd := open()
			if err := zfd.WriteRecord(cz, tc.record); err != nil {
				t.Fatalf("WriteRecord got error %v, want nil", err)
			}
			if got, want := saved(zfd), []string{tc.record.key()}; !slices.Equal(got, want) {
				t.Errorf("after WriteRecord got %v, want %v", got, want)
			}

			zfd = open()
			if err := zfd.RemoveRecord(cz, tc.record); err != nil {
				t.Fatalf("RemoveRecord got error %v, want nil", err)
			}
			if got := saved(zfd); len(got) != 0 {
				t.Errorf("after RemoveRecord got %v, want none", got)
			}

			b, err := os.ReadFile(cz.Filename)
			if err != nil {
				t.Fatal(err)
			}
			if tc.extra != "" && !strings.Contains(string(b), "MX 10 mail.example.net.") {
				t.Errorf("MX record missing after Save, got:\n%s", b)
			}
		})
	}
}
