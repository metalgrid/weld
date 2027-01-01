package animationasset

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"strings"
	"time"
)

const apngSignature = "\x89PNG\r\n\x1a\n"
const apngEnd = "\x00\x00\x00\x00IEND\xae\x42\x60\x82"

type apngFrame struct {
	bounds   image.Rectangle
	duration time.Duration
	dispose  disposal
	blend    draw.Op
	blocks   []byte
}

type apng struct {
	size            image.Point
	plays           uint64
	header          []byte
	palette         []byte
	transparency    []byte
	defaultBlocks   []byte
	defaultIncluded bool
	frames          []apngFrame
}

func (d decoder[T]) decodeAPNG(data []byte) (Handle[T], error) {
	a, err := d.limits.preflightAPNG(data)
	if err != nil {
		return Handle[T]{}, fmt.Errorf("APNG preflight: %w", err)
	}
	if !a.defaultIncluded {
		// Check the fallback's compressed data without using its pixels or
		// charging them to the retained-frame budget.
		if _, err := a.decodePNG(a.size, bytes.NewReader(a.defaultBlocks)); err != nil {
			return Handle[T]{}, fmt.Errorf("decode APNG default image: %w", err)
		}
	}
	c := d.compose(a.size, len(a.frames), a.plays, color.Transparent)
	for i, frame := range a.frames {
		var blocks io.Reader = &apngIDAT{blocks: frame.blocks}
		if i == 0 && a.defaultIncluded {
			blocks = bytes.NewReader(a.defaultBlocks)
		}
		img, err := a.decodePNG(frame.bounds.Size(), blocks)
		if err != nil {
			return Handle[T]{}, fmt.Errorf("decode APNG frame %d: %w", i+1, err)
		}
		if frame.bounds.Min != (image.Point{}) {
			img = placedImage{Image: img, offset: frame.bounds.Min}
		}
		if err := c.add(img, frame.duration, frame.blend, frame.dispose, color.Transparent); err != nil {
			return Handle[T]{}, fmt.Errorf("APNG frame %d: %w", i+1, err)
		}
	}
	return c.finish(), nil
}

// preflightAPNG checks the complete container before png.Decode can allocate
// pixel buffers. Each frame keeps one range in the original encoded input, not
// one allocation per data chunk.
func (l Limits) preflightAPNG(data []byte) (apng, error) {
	data, ok := bytes.CutPrefix(data, []byte(apngSignature))
	if !ok {
		return apng{}, errors.New("invalid PNG signature")
	}
	header, n, err := readAPNGChunk(data)
	if err != nil {
		return apng{}, err
	}
	if string(data[4:8]) != "IHDR" || !validAPNGHeader(header) {
		return apng{}, errors.New("invalid IHDR")
	}
	width, height := binary.BigEndian.Uint32(header), binary.BigEndian.Uint32(header[4:])
	if width == 0 || height == 0 || width > math.MaxInt32 || height > math.MaxInt32 {
		return apng{}, errors.New("invalid canvas dimensions")
	}
	a := apng{size: image.Pt(int(width), int(height)), header: header}
	canvasBytes, err := l.canvasBytes(a.size)
	if err != nil {
		return apng{}, err
	}
	// image/png checks that up to eight bytes per pixel fit in an int.
	if canvasBytes > math.MaxInt/2 {
		return apng{}, errors.New("canvas dimensions exceed PNG decoder allocation bounds")
	}

	var count int
	var sequence uint64
	var defaultStart, frameStart int
	var hasDefaultData, defaultClosed bool
	for offset := n; ; {
		payload, n, err := readAPNGChunk(data[offset:])
		if err != nil {
			return apng{}, err
		}
		end := offset + n
		kind := string(data[offset+4 : offset+8])
		if kind != "IDAT" && a.defaultBlocks != nil {
			defaultClosed = true
		}
		if kind == "fcTL" || kind == "fdAT" {
			if len(payload) < 4 || uint64(binary.BigEndian.Uint32(payload)) != sequence || sequence > math.MaxInt32 {
				return apng{}, errors.New("invalid APNG sequence number")
			}
			sequence++
		}
		switch kind {
		case "IHDR":
			return apng{}, errors.New("duplicate IHDR")
		case "acTL":
			if len(payload) != 8 || count != 0 || a.defaultBlocks != nil {
				return apng{}, errors.New("invalid, duplicate or late acTL")
			}
			numFrames := binary.BigEndian.Uint32(payload)
			if numFrames > math.MaxInt32 {
				return apng{}, errors.New("invalid acTL frame count")
			}
			count = int(numFrames)
			if err := l.checkFrames(canvasBytes, count); err != nil {
				return apng{}, err
			}
			plays := binary.BigEndian.Uint32(payload[4:])
			if plays > math.MaxInt32 {
				return apng{}, errors.New("invalid acTL play count")
			}
			a.plays = uint64(plays)
		case "PLTE":
			if a.defaultBlocks != nil || a.palette != nil || a.transparency != nil || !validAPNGPalette(header, payload) {
				return apng{}, errors.New("invalid or misplaced PLTE")
			}
			a.palette = data[offset:end]
		case "tRNS":
			if a.defaultBlocks != nil || a.transparency != nil || !a.validTransparency(payload) {
				return apng{}, errors.New("invalid or misplaced tRNS")
			}
			a.transparency = data[offset:end]
		case "IDAT":
			if count == 0 {
				return apng{}, errors.New("missing acTL before IDAT; still PNG is not an animation")
			}
			if defaultClosed || (header[9] == 3 && a.palette == nil) {
				return apng{}, errors.New("nonconsecutive IDAT or missing palette")
			}
			if a.defaultBlocks == nil {
				defaultStart = offset
				a.defaultIncluded = len(a.frames) != 0
			}
			a.defaultBlocks = data[defaultStart:end]
			hasDefaultData = hasDefaultData || len(payload) != 0
		case "fcTL":
			if a.defaultBlocks == nil && len(a.frames) != 0 {
				return apng{}, errors.New("multiple fcTL chunks before IDAT")
			}
			if count != 0 && len(a.frames) >= count {
				return apng{}, errors.New("more frames than declared in acTL")
			}
			if !a.lastFrameHasData() {
				return apng{}, errors.New("missing fdAT frame data")
			}
			frame, err := parseAPNGFrame(payload, a.size)
			if err != nil {
				return apng{}, fmt.Errorf("frame %d: %w", len(a.frames)+1, err)
			}
			if a.defaultBlocks == nil && frame.bounds != (image.Rectangle{Max: a.size}) {
				return apng{}, errors.New("default image frame must cover the canvas")
			}
			if len(a.frames) == 0 && frame.dispose == previous {
				frame.dispose = background
			}
			a.frames = append(a.frames, frame)
			frameStart = 0
		case "fdAT":
			if a.defaultBlocks == nil || len(a.frames) == 0 || (a.defaultIncluded && len(a.frames) == 1) {
				return apng{}, errors.New("fdAT without a nondefault frame control after IDAT")
			}
			if len(payload) > 4 {
				if frameStart == 0 {
					frameStart = offset
				}
				a.frames[len(a.frames)-1].blocks = data[frameStart:end]
			}
		case "IEND":
			if len(payload) != 0 || end != len(data) || !hasDefaultData {
				return apng{}, errors.New("invalid IEND, trailing data or missing default image data")
			}
			if count != len(a.frames) {
				return apng{}, errors.New("frame count differs from acTL")
			}
			if !a.lastFrameHasData() {
				return apng{}, errors.New("missing fdAT frame data")
			}
			return a, nil
		default:
			if kind[0]&0x20 == 0 {
				return apng{}, fmt.Errorf("unknown critical PNG chunk %q", kind)
			}
		}
		offset = end
	}
}

func (a apng) lastFrameHasData() bool {
	n := len(a.frames)
	return n == 0 || (n == 1 && a.defaultIncluded) || a.frames[n-1].blocks != nil
}

func readAPNGChunk(data []byte) (payload []byte, size int, err error) {
	if len(data) < 12 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	n := binary.BigEndian.Uint32(data)
	if n > math.MaxInt32 {
		return nil, 0, errors.New("invalid PNG chunk length")
	}
	if int(n) > len(data)-12 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	for _, c := range data[4:8] {
		if (c|0x20) < 'a' || (c|0x20) > 'z' {
			return nil, 0, errors.New("invalid PNG chunk type")
		}
	}
	end := 8 + int(n)
	if crc32.ChecksumIEEE(data[4:end]) != binary.BigEndian.Uint32(data[end:]) {
		return nil, 0, fmt.Errorf("invalid %s CRC", data[4:8])
	}
	return data[8:end], end + 4, nil
}

func validAPNGHeader(p []byte) bool {
	if len(p) != 13 || p[10] != 0 || p[11] != 0 || p[12] > 1 {
		return false
	}
	depth := p[8]
	switch p[9] {
	case 0:
		return depth == 1 || depth == 2 || depth == 4 || depth == 8 || depth == 16
	case 3:
		return depth == 1 || depth == 2 || depth == 4 || depth == 8
	case 2, 4, 6:
		return depth == 8 || depth == 16
	default:
		return false
	}
}

func validAPNGPalette(header, p []byte) bool {
	return header[9] != 0 && header[9] != 4 && len(p) > 0 && len(p)%3 == 0 && len(p)/3 <= min(256, 1<<header[8])
}

func (a apng) validTransparency(p []byte) bool {
	switch a.header[9] {
	case 0, 2:
		if (a.header[9] == 0 && len(p) != 2) || (a.header[9] == 2 && len(p) != 6) {
			return false
		}
		for i := 0; i < len(p); i += 2 {
			if uint32(binary.BigEndian.Uint16(p[i:])) >= uint32(1)<<a.header[8] {
				return false
			}
		}
		return true
	case 3:
		return a.palette != nil && len(p) <= (len(a.palette)-12)/3
	default:
		return false
	}
}

func parseAPNGFrame(p []byte, canvas image.Point) (apngFrame, error) {
	if len(p) != 26 || p[24] > 2 || p[25] > 1 {
		return apngFrame{}, errors.New("invalid fcTL length, disposal or blend")
	}
	w, h := binary.BigEndian.Uint32(p[4:]), binary.BigEndian.Uint32(p[8:])
	x, y := binary.BigEndian.Uint32(p[12:]), binary.BigEndian.Uint32(p[16:])
	if w == 0 || h == 0 || uint64(x)+uint64(w) > uint64(canvas.X) || uint64(y)+uint64(h) > uint64(canvas.Y) {
		return apngFrame{}, errors.New("frame bounds are empty or outside the canvas")
	}
	blend := draw.Src
	if p[25] == 1 {
		blend = draw.Over
	}
	num, den := binary.BigEndian.Uint16(p[20:]), cmp.Or(binary.BigEndian.Uint16(p[22:]), 100)
	return apngFrame{
		bounds:   image.Rect(int(x), int(y), int(x+w), int(y+h)),
		duration: time.Duration(num) * time.Second / time.Duration(den),
		dispose:  disposal(p[24]),
		blend:    blend,
	}, nil
}

func (a apng) decodePNG(size image.Point, blocks io.Reader) (image.Image, error) {
	// Only metadata used by image/png is replayed. The only copied bytes are
	// fixed-size chunk headers and checksums, never compressed frame data.
	var header [33]byte
	copy(header[:], apngSignature+"\x00\x00\x00\x0dIHDR")
	copy(header[16:], a.header)
	binary.BigEndian.PutUint32(header[16:], uint32(size.X))
	binary.BigEndian.PutUint32(header[20:], uint32(size.Y))
	binary.BigEndian.PutUint32(header[29:], crc32.ChecksumIEEE(header[12:29]))
	img, err := png.Decode(io.MultiReader(bytes.NewReader(header[:]), bytes.NewReader(a.palette),
		bytes.NewReader(a.transparency), blocks, strings.NewReader(apngEnd)))
	if err != nil {
		return nil, err
	}
	if indexed, ok := img.(*image.Paletted); ok && len(indexed.Palette) > (len(a.palette)-12)/3 {
		return nil, errors.New("pixel index outside the PNG palette")
	}
	return img, nil
}

// apngIDAT exposes preflighted fdAT chunks as consecutive PNG IDAT chunks
// with constant scratch space. Ancillary chunks between fdATs are not needed.
type apngIDAT struct {
	blocks  []byte
	pending [3][]byte
	header  [8]byte
	crc     [4]byte
}

func (r *apngIDAT) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	for {
		for i, part := range r.pending {
			if len(part) != 0 {
				n := copy(dst, part)
				r.pending[i] = part[n:]
				return n, nil
			}
		}
		if len(r.blocks) == 0 {
			return 0, io.EOF
		}
		n := int(binary.BigEndian.Uint32(r.blocks))
		chunk := r.blocks[:n+12]
		r.blocks = r.blocks[len(chunk):]
		if n <= 4 || string(chunk[4:8]) != "fdAT" {
			continue
		}
		payload := chunk[12 : n+8]
		binary.BigEndian.PutUint32(r.header[:], uint32(len(payload)))
		copy(r.header[4:], "IDAT")
		crc := crc32.Update(crc32.ChecksumIEEE(r.header[4:]), crc32.IEEETable, payload)
		binary.BigEndian.PutUint32(r.crc[:], crc)
		r.pending = [3][]byte{r.header[:], payload, r.crc[:]}
	}
}
