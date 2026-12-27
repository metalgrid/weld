// Package imageasset bridges immutable image data to Weld's internal consumers.
// It does not own renderer resources or cache lifetimes.
package imageasset

import (
	"crypto/sha256"
	"encoding/binary"
	"image"
)

// Pixels contains the root image's tightly packed, premultiplied RGBA pixels.
// Consumers must treat the struct and its byte slice as read-only.
type Pixels struct {
	ID            [sha256.Size]byte
	Width, Height int
	RGBA          []byte
}

// View is a comparable reference to a region of an immutable image root. Its
// zero value does not reference any pixels.
type View struct {
	root   *Pixels
	region image.Rectangle
}

// New takes ownership of a validated, tightly packed RGBA buffer. The caller
// must not mutate it after transferring ownership.
func New(width, height int, rgba []byte) View {
	var dimensions [16]byte
	binary.BigEndian.PutUint64(dimensions[:8], uint64(width))
	binary.BigEndian.PutUint64(dimensions[8:], uint64(height))
	hash := sha256.New()
	hash.Write(dimensions[:])
	hash.Write(rgba)
	var id [sha256.Size]byte
	hash.Sum(id[:0])
	return View{root: &Pixels{ID: id, Width: width, Height: height, RGBA: rgba}, region: image.Rectangle{Max: image.Pt(width, height)}}
}

// Region returns a view into the same root. The input coordinates are relative
// to the view, not to the underlying pixels.
func (v View) Region(src image.Rectangle) (View, bool) {
	if v.root == nil || src.Empty() || !src.In(image.Rectangle{Max: v.region.Size()}) {
		return View{}, false
	}
	v.region = src.Add(v.region.Min)
	return v, true
}

func (v View) imageAssetView() View { return v }

type source interface{ imageAssetView() View }

// Resolve returns the read-only root and the absolute source region of an
// image value. An invalid image has no root and an empty region.
func Resolve(img source) (*Pixels, image.Rectangle) {
	if img == nil {
		return nil, image.Rectangle{}
	}
	v := img.imageAssetView()
	return v.root, v.region
}
