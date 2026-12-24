package netbox2dns

import (
	"context"
	"strings"

	"github.com/shuLhan/share/lib/dns"
)

// ZoneFileDNS provides an implementation of DNS using traditional
// BIND-style zone files.
type ZoneFileDNS struct {
	zone *dns.Zone
}

// NewZoneFileDNS creates a new ZoneFileDNS object.
func NewZoneFileDNS(ctx context.Context, cz *ConfigZone) (*ZoneFileDNS, error) {
	zone, err := dns.ParseZoneFile(cz.Filename, cz.Name, uint32(cz.TTL))
	if err != nil {
		return nil, err
	}

	zfd := &ZoneFileDNS{
		zone: zone,
	}

	return zfd, nil
}

// ImportZone reads DNS entries from a zone file on disk (as specified
// as part of the zone config in the netbox2dns config file) and
// populates the ZoneFileDNS with them.
func (zfd *ZoneFileDNS) ImportZone(_ context.Context, cz *ConfigZone) (*Zone, error) {
	zone := &Zone{
		Name:          cz.Name,
		Filename:      cz.Filename,
		TTL:           cz.TTL,
		DeleteEntries: cz.DeleteEntries,
		Records:       make(map[string][]*Record),
	}

	for _, i := range zfd.zone.Records {
		for _, entry := range i {
			r := Record{
				Name: strings.TrimRight(entry.Name, ".") + ".",
				Type: dns.RecordTypeNames[entry.Type],
				TTL:  int64(entry.TTL),
			}

			// Only types whose value isn't a plain string, such
			// as MX and SRV, fail here.  netbox2dns doesn't
			// manage those, and Save writes them back unchanged.
			s, ok := entry.Value.(string)
			if !ok {
				continue
			}
			if r.Type != "A" && r.Type != "AAAA" {
				s = strings.TrimRight(s, ".") + "."
			}
			r.Rrdatas = []string{s}

			zone.AddRecord(&r)
		}
	}

	return zone, nil
}

// rrsFromRecord creates DNS ResourceRecords from a netbox2dns Record,
// one for each of its values.  Names keep their final dot, because
// without it they're relative to the zone.
func (zfd *ZoneFileDNS) rrsFromRecord(r *Record) []*dns.ResourceRecord {
	var rrs []*dns.ResourceRecord
	for _, d := range r.Rrdatas {
		rrs = append(rrs, &dns.ResourceRecord{
			Name:  r.Name,
			Type:  dns.RecordTypes[r.Type],
			Class: dns.RecordClassIN,
			TTL:   uint32(r.TTL),
			Value: d,
		})
	}
	return rrs
}

// WriteRecord writes a Record to the zonefile behind the ZoneFileDNS.
// Note that this won't actually be written until 'Save()' is called.
func (zfd *ZoneFileDNS) WriteRecord(cz *ConfigZone, r *Record) error {
	for _, rr := range zfd.rrsFromRecord(r) {
		if err := zfd.zone.Add(rr); err != nil {
			return err
		}
	}
	return nil
}

// RemoveRecord removes a Record from the zonefile behind the ZoneFileDNS.
// Note that this won't actually be written until 'Save()' is called.
func (zfd *ZoneFileDNS) RemoveRecord(cz *ConfigZone, r *Record) error {
	for _, rr := range zfd.rrsFromRecord(r) {
		if err := zfd.zone.Remove(rr); err != nil {
			return err
		}
	}
	return nil
}

// Save flushes the current zonefile to disk.  Without this, no
// changes will be written out.
func (zfd *ZoneFileDNS) Save(cz *ConfigZone) error {
	newserial, err := IncrementSerial(cz, zfd.zone.SOA.Serial)
	if err != nil {
		return err
	}
	zfd.zone.SOA.Serial = newserial

	return zfd.zone.Save()
}
