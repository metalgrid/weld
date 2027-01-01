package ui

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"math"
	"reflect"
	"strings"

	"github.com/metalgrid/weld/internal/imageasset"
	"golang.org/x/image/webp"
)

type imageView = imageasset.View

// Image is an immutable, comparable handle to a rectangular region of an image.
// Its zero value is invalid. Create images with LoadImageFS or NewImage.
type Image struct{ imageView }

// Size returns the visible width and height in pixels, or zero for an invalid image.
func (i Image) Size() image.Point {
	_, region := imageasset.Resolve(i)
	return region.Size()
}

// Region returns a view into the same pixels without copying them. The half-open
// rectangle is relative to this image's origin and must be nonempty and entirely
// inside this image.
func (i Image) Region(src image.Rectangle) (Image, error) {
	if i == (Image{}) {
		return Image{}, errors.New("ui: cannot take a region of an invalid image")
	}
	view, ok := i.imageView.Region(src)
	if !ok {
		return Image{}, fmt.Errorf("ui: image region %v is empty or outside image size %v", src, i.Size())
	}
	return Image{imageView: view}, nil
}

const (
	defaultMaxEncodedImageBytes = 16 << 20
	defaultMaxDecodedImageBytes = 64 << 20
)

// ImageLimits bounds the encoded input and the tightly packed, decoded RGBA
// pixels of one image. Zero selects 16 MiB encoded or 64 MiB decoded. Negative
// limits are invalid. The decoded limit does not include decoder working memory.
type ImageLimits struct {
	MaxEncodedBytes int64
	MaxDecodedBytes int64
}

// LoadImageFS loads a trusted PNG or static WebP from an application file system.
// It checks the file contents, not the extension. Use a slash-separated file name
// without a colon, backslash, NUL, empty component, "." or "..". Weld opens and
// closes the file once and does not retain the file system. Pass at most one limit set.
func LoadImageFS(assets fs.FS, name string, limits ...ImageLimits) (Image, error) {
	limit, err := imageLimits(limits)
	if err != nil {
		return Image{}, err
	}
	data, err := encodedAssetLimit(limit.MaxEncodedBytes).read(assets, name, "image")
	if err != nil {
		return Image{}, err
	}
	img, err := limit.decode(data)
	if err != nil {
		return Image{}, fmt.Errorf("ui: load image %q: %w", name, err)
	}
	return img, nil
}

// NewImage copies the visible pixels from a premultiplied RGBA image. It accepts
// nonzero origins and padded rows but does not keep any part of the caller's
// pixel buffer. Pass at most one limit set; only the decoded limit bounds the copy.
func NewImage(src *image.RGBA, limits ...ImageLimits) (Image, error) {
	limit, err := imageLimits(limits)
	if err != nil {
		return Image{}, err
	}
	if src == nil {
		return Image{}, errors.New("ui: nil RGBA image")
	}
	// Subtract unsigned after checking endpoint order so even a span across
	// the whole int range cannot wrap to what looks like a small dimension.
	width := uint(src.Rect.Max.X) - uint(src.Rect.Min.X)
	height := uint(src.Rect.Max.Y) - uint(src.Rect.Min.Y)
	if src.Rect.Empty() || width > math.MaxInt || height > math.MaxInt {
		return Image{}, errors.New("ui: invalid RGBA image dimensions")
	}
	w, h := int(width), int(height)
	stride, size, err := limit.rgbaLayout(w, h)
	if err != nil {
		return Image{}, fmt.Errorf("ui: new image: %w", err)
	}
	if src.Stride < stride {
		return Image{}, errors.New("ui: RGBA stride is shorter than a visible row")
	}
	// The last row need not have trailing padding. Check by division to
	// avoid overflow in the last row offset, even with a malformed stride.
	if len(src.Pix) < stride || h-1 > (len(src.Pix)-stride)/src.Stride {
		return Image{}, errors.New("ui: RGBA pixel buffer does not contain all visible rows")
	}
	for y := range h {
		start := y * src.Stride
		row := src.Pix[start : start+stride]
		for x := 0; x < stride; x += 4 {
			if max(row[x], row[x+1], row[x+2]) > row[x+3] {
				return Image{}, errors.New("ui: RGBA image contains a pixel that is not premultiplied")
			}
		}
	}
	pixels := make([]byte, size)
	for y := range h {
		dst, start := y*stride, y*src.Stride
		copy(pixels[dst:dst+stride], src.Pix[start:start+stride])
	}
	return Image{imageView: imageasset.New(w, h, pixels)}, nil
}

func imageLimits(limits []ImageLimits) (ImageLimits, error) {
	var limit ImageLimits
	if len(limits) > 1 {
		return limit, errors.New("ui: expected at most one image limit set")
	}
	if len(limits) == 1 {
		limit = limits[0]
	}
	if limit.MaxEncodedBytes < 0 || limit.MaxDecodedBytes < 0 {
		return ImageLimits{}, errors.New("ui: image limits must not be negative")
	}
	limit.MaxEncodedBytes = cmp.Or(limit.MaxEncodedBytes, defaultMaxEncodedImageBytes)
	limit.MaxDecodedBytes = cmp.Or(limit.MaxDecodedBytes, defaultMaxDecodedImageBytes)
	return limit, nil
}

type encodedAssetLimit int64

func (l encodedAssetLimit) read(assets fs.FS, name, kind string) ([]byte, error) {
	value := reflect.ValueOf(assets)
	if assets == nil || (value.Kind() == reflect.Pointer && value.IsNil()) {
		return nil, fmt.Errorf("ui: missing %s file system: %w", kind, fs.ErrInvalid)
	}
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, ":\\\x00") {
		return nil, fmt.Errorf("ui: invalid %s file name: %w", kind, fs.ErrInvalid)
	}
	data, err := l.readRegular(assets, name)
	if err != nil {
		return nil, fmt.Errorf("ui: read %s %q: %w", kind, name, err)
	}
	return data, nil
}

func (l encodedAssetLimit) readRegular(assets fs.FS, name string) (_ []byte, err error) {
	file, err := assets.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	// Make room for one sentinel byte without overflowing the slice length
	// or the reader's limit, even with an explicit MaxInt64 budget.
	maxBytes := min(int64(l), math.MaxInt-1)
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("exceeds the %d-byte encoded byte limit", maxBytes)
	}
	return data, nil
}

func (l ImageLimits) rgbaLayout(width, height int) (stride, size int, err error) {
	if width <= 0 || height <= 0 {
		return 0, 0, errors.New("invalid image dimensions")
	}
	maxBytes := min(l.MaxDecodedBytes, math.MaxInt)
	if int64(width) > maxBytes/4/int64(height) {
		return 0, 0, fmt.Errorf("image dimensions %dx%d exceed the %d-byte decoded byte limit", width, height, maxBytes)
	}
	stride = width * 4
	return stride, stride * height, nil
}

func (l ImageLimits) decode(data []byte) (Image, error) {
	var format string
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		format, config, decode = "PNG", png.DecodeConfig, png.Decode
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		// Check chunk extents before running the decoder: the VP8 decoder
		// can allocate using a declared chunk length before reading its data.
		if !completeWebP(data) {
			return Image{}, errors.New("invalid WebP container size or chunk length")
		}
		format, config, decode = "WebP", webp.DecodeConfig, webp.Decode
	default:
		return Image{}, errors.New("unsupported image format: expected PNG or WebP")
	}
	reader := bytes.NewReader(data)
	cfg, err := config(reader)
	if err != nil {
		return Image{}, fmt.Errorf("read %s image configuration: %w", format, err)
	}
	stride, size, err := l.rgbaLayout(cfg.Width, cfg.Height)
	if err != nil {
		return Image{}, err
	}
	reader.Reset(data)
	decoded, err := decode(reader)
	if err != nil {
		return Image{}, fmt.Errorf("decode %s image: %w", format, err)
	}
	bounds := decoded.Bounds()
	if bounds.Size() != image.Pt(cfg.Width, cfg.Height) {
		return Image{}, fmt.Errorf("%s image dimensions differ from its configuration", format)
	}
	pixels := make([]byte, size)
	dst := image.RGBA{Pix: pixels, Stride: stride, Rect: image.Rect(0, 0, cfg.Width, cfg.Height)}
	draw.Draw(&dst, dst.Rect, decoded, bounds.Min, draw.Src)
	return Image{imageView: imageasset.New(cfg.Width, cfg.Height, pixels)}, nil
}

// completeWebP checks RIFF framing only. The WebP decoder owns payload interpretation.
func completeWebP(data []byte) bool {
	size := uint64(binary.LittleEndian.Uint32(data[4:8])) + 8
	if size < 12 || size > uint64(len(data)) {
		return false
	}
	for chunks := data[12:int(size)]; len(chunks) != 0; {
		if len(chunks) < 8 {
			return false
		}
		length := uint64(binary.LittleEndian.Uint32(chunks[4:8]))
		end := 8 + length + length%2 // Each RIFF chunk ends on an even boundary.
		if end > uint64(len(chunks)) {
			return false
		}
		chunks = chunks[int(end):]
	}
	return true
}
