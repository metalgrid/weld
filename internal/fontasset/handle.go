// Package fontasset bridges immutable font data to Weld's internal consumers.
// It does not own renderer resources or cache lifetimes.
package fontasset

import "crypto/sha256"

// Data contains the original font bytes and their SHA-256 digest.
// Consumers must treat the struct and its byte slice as read-only.
type Data struct {
	ID    [sha256.Size]byte
	Bytes []byte
}

// Handle is a comparable reference to immutable font data. Its zero value is invalid.
type Handle struct {
	data *Data
}

// New takes ownership of a validated font buffer. The caller must not mutate
// the buffer after transferring ownership.
func New(data []byte) Handle {
	return Handle{data: new(Data{ID: sha256.Sum256(data), Bytes: data})}
}

func (h Handle) fontAssetHandle() Handle { return h }

type source interface{ fontAssetHandle() Handle }

// Resolve returns the read-only font data, or nil for an invalid font.
func Resolve(font source) *Data {
	if font == nil {
		return nil
	}
	return font.fontAssetHandle().data
}
