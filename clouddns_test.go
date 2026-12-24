package netbox2dns

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"

	"google.golang.org/api/dns/v1"
	"google.golang.org/api/option"
)

func TestCloudDNSImportZone(t *testing.T) {
	record := func(name, addr string) *dns.ResourceRecordSet {
		return &dns.ResourceRecordSet{Name: name, Type: "A", Ttl: 300, Rrdatas: []string{addr}}
	}
	a := record("a.example.com.", "10.0.0.1")
	b := record("b.example.com.", "10.0.0.2")
	c := record("c.example.com.", "10.0.0.3")

	tests := []struct {
		name string
		// pages is keyed by the pageToken that requests each page.
		pages   map[string]*dns.ResourceRecordSetsListResponse
		want    []string
		wantErr bool
	}{
		{
			name: "single page",
			pages: map[string]*dns.ResourceRecordSetsListResponse{
				"": {Rrsets: []*dns.ResourceRecordSet{a, b}},
			},
			want: []string{"a.example.com.", "b.example.com."},
		},
		{
			name: "multiple pages",
			pages: map[string]*dns.ResourceRecordSetsListResponse{
				"":   {Rrsets: []*dns.ResourceRecordSet{a}, NextPageToken: "p2"},
				"p2": {Rrsets: []*dns.ResourceRecordSet{b}, NextPageToken: "p3"},
				"p3": {Rrsets: []*dns.ResourceRecordSet{c}},
			},
			want: []string{"a.example.com.", "b.example.com.", "c.example.com."},
		},
		{
			name: "error on a later page",
			pages: map[string]*dns.ResourceRecordSetsListResponse{
				"": {Rrsets: []*dns.ResourceRecordSet{a}, NextPageToken: "missing"},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				page, ok := tc.pages[r.URL.Query().Get("pageToken")]
				if !ok {
					http.Error(w, "unknown page token", http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(page); err != nil {
					t.Errorf("Encode() returned error: %v", err)
				}
			}))
			defer srv.Close()

			ctx := context.Background()
			cd, err := NewCloudDNS(ctx, &ConfigZone{}, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			if err != nil {
				t.Fatalf("NewCloudDNS() returned error: %v", err)
			}

			zone, err := cd.ImportZone(ctx, &ConfigZone{Name: "example.com", ZoneName: "example-com", Project: "p"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("ImportZone() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}

			got := []string{}
			for name := range zone.Records {
				got = append(got, name)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ImportZone() records = %v, want %v", got, tc.want)
			}
		})
	}
}
