// Package dragmeta lets the runtime construct read-only drag offers.
package dragmeta

// Metadata contains no external payload bytes or data providers.
type Metadata struct {
	Value       any
	Actions     uint8
	Files, Text bool
	MIME        map[string]bool
}

type Slot struct{ data *Metadata }

func (s *Slot) dragMetadata() *Slot                        { return s }
func Read(src interface{ dragMetadata() *Slot }) *Metadata { return src.dragMetadata().data }

// Set initializes an unpublished offer.
func Set(dst interface{ dragMetadata() *Slot }, data Metadata) { dst.dragMetadata().data = &data }
