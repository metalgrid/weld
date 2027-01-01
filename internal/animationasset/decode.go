package animationasset

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"time"

	"github.com/metalgrid/weld/internal/imageasset"
)

// Limits holds the positive, effective decode limits selected by the loader.
type Limits struct {
	MaxDecodedBytes  int64
	MaxFrames        int
	MinFrameDuration time.Duration
}

// Decode checks the format signature and wraps each immutable image view in
// the caller's image handle. The caller has already bounded the encoded data.
func Decode[T any](data []byte, limits Limits, wrap func(imageasset.View) T) (Handle[T], error) {
	d := decoder[T]{limits: limits, wrap: wrap}
	switch {
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return d.decodeGIF(data)
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return d.decodeWebP(data)
	case bytes.HasPrefix(data, []byte(apngSignature)):
		return d.decodeAPNG(data)
	default:
		return Handle[T]{}, errors.New("unsupported animation format: expected GIF, animated WebP or APNG")
	}
}

type decoder[T any] struct {
	limits Limits
	wrap   func(imageasset.View) T
}

// canvasBytes verifies that a single RGBA canvas fits both the budget and an
// int-sized slice. Check it before reading frame data, even for sparse frames.
func (l Limits) canvasBytes(size image.Point) (int64, error) {
	if size.X <= 0 || size.Y <= 0 {
		return 0, errors.New("invalid canvas dimensions")
	}
	limit := min(l.MaxDecodedBytes, math.MaxInt)
	if int64(size.X) > limit/4/int64(size.Y) {
		return 0, fmt.Errorf("canvas dimensions %v exceed the %d-byte decoded byte limit", size, limit)
	}
	return int64(size.X) * int64(size.Y) * 4, nil
}

// checkFrames bounds the full-canvas aggregate by division so the product
// cannot overflow. Call this before bulk decode or allocating frame metadata
// from counts declared in the file.
func (l Limits) checkFrames(canvasBytes int64, count int) error {
	switch {
	case count < 1:
		return errors.New("animation has no frames")
	case count > l.MaxFrames:
		return fmt.Errorf("exceeds the %d-frame limit", l.MaxFrames)
	case int64(count) > l.MaxDecodedBytes/canvasBytes:
		return fmt.Errorf("full-canvas frames exceed the %d-byte decoded byte limit", l.MaxDecodedBytes)
	default:
		return nil
	}
}

type placedImage struct {
	image.Image
	offset image.Point
}

func (p placedImage) Bounds() image.Rectangle { return p.Image.Bounds().Add(p.offset) }

func (p placedImage) At(x, y int) color.Color {
	return p.Image.At(x-p.offset.X, y-p.offset.Y)
}

func (p placedImage) RGBA64At(x, y int) color.RGBA64 {
	if img, ok := p.Image.(image.RGBA64Image); ok {
		return img.RGBA64At(x-p.offset.X, y-p.offset.Y)
	}
	r, g, b, a := p.At(x, y).RGBA()
	return color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}
}

type disposal uint8

const (
	keep disposal = iota
	background
	previous
)

type compositor[T any] struct {
	canvas      *image.RGBA
	sequence    *Sequence[T]
	wrap        func(imageasset.View) T
	minDuration time.Duration
	passTime    time.Duration
}

// compose starts a sequence after format-specific preflight has checked the
// canvas, frame count and every frame's bounds.
func (d decoder[T]) compose(size image.Point, count int, totalPlays uint64, initial color.Color) compositor[T] {
	canvas := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(initial), image.Point{}, draw.Src)
	return compositor[T]{
		canvas: canvas,
		sequence: &Sequence[T]{
			size:       size,
			frames:     make([]frame[T], 0, count),
			totalPlays: totalPlays,
		},
		wrap:        d.wrap,
		minDuration: d.limits.MinFrameDuration,
	}
}

func (c *compositor[T]) add(src image.Image, duration time.Duration, blend draw.Op, dispose disposal, fill color.Color) error {
	bounds := src.Bounds()
	if bounds.Empty() || !bounds.In(c.canvas.Rect) {
		return errors.New("frame bounds are empty or outside the canvas")
	}
	duration = max(duration, c.minDuration)
	if duration > math.MaxInt64-c.passTime {
		return errors.New("animation pass duration overflows time.Duration")
	}
	c.passTime += duration

	snapshot := image.NewRGBA(c.canvas.Rect)
	copy(snapshot.Pix, c.canvas.Pix)
	draw.Draw(snapshot, bounds, src, bounds.Min, blend)

	// A restore-previous frame never changes the working canvas. For other
	// frames only the drawn rectangle can change, regardless of its blend mode.
	switch dispose {
	case keep:
		draw.Draw(c.canvas, bounds, snapshot, bounds.Min, draw.Src)
	case background:
		draw.Draw(c.canvas, bounds, image.NewUniform(fill), image.Point{}, draw.Src)
	}

	view := imageasset.New(snapshot.Rect.Dx(), snapshot.Rect.Dy(), snapshot.Pix)
	c.sequence.frames = append(c.sequence.frames, frame[T]{image: c.wrap(view), duration: duration})
	return nil
}

func (c *compositor[T]) finish() Handle[T] {
	return Handle[T]{sequence: c.sequence}
}
