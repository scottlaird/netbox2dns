package netbox2dns

import (
	"fmt"
	"slices"
	"strings"
)

// Record describes a DNS record, like 'foo.example.com IN AAAA 1:2::3:4'.
// It holds every value for its name and type.
type Record struct {
	Name    string
	Type    string
	TTL     int64
	Rrdatas []string
}

// NameNoDot returns the name of a record with no trailing dot.
func (r *Record) NameNoDot() string {
	return strings.TrimRight(r.Name, ".")
}

// key returns a string that is the same for any two records that
// would be identical in DNS.  The order of Rrdatas isn't significant.
func (r *Record) key() string {
	rrdatas := slices.Sorted(slices.Values(r.Rrdatas))
	return fmt.Sprintf("%s %s %d %q", r.Name, r.Type, r.TTL, rrdatas)
}
