package animationasset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"time"

	"golang.org/x/image/vp8"
	"golang.org/x/image/vp8l"
	"golang.org/x/image/webp"
)

const (
	webpAnimated = 1 << 1
	webpAlpha    = 1 << 4
	webpDispose  = 1 << 0
	webpNoBlend  = 1 << 1
)

type webpAnimation struct {
	size       image.Point
	fill       color.NRGBA
	totalPlays uint64
	frames     []webpFrame
}

type webpFrame struct {
	bounds    image.Rectangle
	duration  time.Duration
	flags     byte
	alpha     webpChunk
	bitstream webpChunk
}

func (d decoder[T]) decodeWebP(data []byte) (Handle[T], error) {
	a, err := d.limits.preflightWebP(data)
	if err != nil {
		return Handle[T]{}, fmt.Errorf("WebP preflight: %w", err)
	}

	c := d.compose(a.size, len(a.frames), a.totalPlays, a.fill)
	for i, frame := range a.frames {
		img, err := frame.decode()
		if err != nil {
			return Handle[T]{}, fmt.Errorf("decode WebP frame %d: %w", i+1, err)
		}
		if img.Bounds() != (image.Rectangle{Max: frame.bounds.Size()}) {
			return Handle[T]{}, fmt.Errorf("WebP frame %d dimensions differ from preflight", i+1)
		}
		blend := draw.Over
		if frame.flags&webpNoBlend != 0 {
			blend = draw.Src
		}
		dispose := keep
		if frame.flags&webpDispose != 0 {
			dispose = background
		}
		placed := placedImage{Image: img, offset: frame.bounds.Min}
		if err := c.add(placed, frame.duration, blend, dispose, a.fill); err != nil {
			return Handle[T]{}, fmt.Errorf("WebP frame %d: %w", i+1, err)
		}
	}
	return c.finish(), nil
}

func (f webpFrame) decode() (image.Image, error) {
	img, err := webp.Decode(f.reader())
	if err != nil || f.bitstream.tag != "VP8 " {
		return img, err
	}

	// The still-image decoder supplies the raw VP8 planes, but their Go
	// color models treat YCbCr as full range. Keep its alpha decoding and
	// interpret the planes as video range only for animated lossy frames.
	switch p := img.(type) {
	case *image.YCbCr:
		return &webpVideoRange{planes: p}, nil
	case *image.NYCbCrA:
		return &webpVideoRange{planes: &p.YCbCr, alpha: p.A, alphaStride: p.AStride}, nil
	default:
		return nil, fmt.Errorf("unexpected lossy WebP pixel type %T", img)
	}
}

// webpVideoRange converts decoded planes on demand, without a second frame
// buffer. Chroma sampling is unchanged from the Go VP8 decoder.
type webpVideoRange struct {
	planes      *image.YCbCr
	alpha       []byte
	alphaStride int
}

func (p *webpVideoRange) Bounds() image.Rectangle { return p.planes.Rect }
func (p *webpVideoRange) ColorModel() color.Model { return color.RGBA64Model }
func (p *webpVideoRange) At(x, y int) color.Color { return p.RGBA64At(x, y) }

func (p *webpVideoRange) RGBA64At(x, y int) color.RGBA64 {
	if !(image.Point{X: x, Y: y}).In(p.planes.Rect) {
		return color.RGBA64{}
	}
	v := p.planes.YCbCrAt(x, y)
	// BT.601 video-range conversion: luma spans 16–235 and chroma 16–240.
	// The coefficients use 16 fractional bits and fit in a 32-bit int.
	luma := (int(v.Y) - 16) * 76309
	cb, cr := int(v.Cb)-128, int(v.Cr)-128
	clip := func(c int) uint8 { return uint8(min(max((c+(1<<15))>>16, 0), 255)) }
	straight := color.NRGBA{
		R: clip(luma + 104597*cr),
		G: clip(luma - 25675*cb - 53279*cr),
		B: clip(luma + 132201*cb),
		A: 255,
	}
	if p.alpha != nil {
		origin := p.planes.Rect.Min
		straight.A = p.alpha[(y-origin.Y)*p.alphaStride+x-origin.X]
	}
	// Premultiply only after converting and clipping the straight RGB.
	r, g, b, a := straight.RGBA()
	return color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}
}

// preflightWebP checks the complete container before decoding any pixels.
func (l Limits) preflightWebP(data []byte) (webpAnimation, error) {
	var a webpAnimation
	if len(data) < 12 {
		return a, io.ErrUnexpectedEOF
	}
	if string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return a, errors.New("invalid RIFF WebP signature")
	}
	if n := binary.LittleEndian.Uint32(data[4:8]); n > math.MaxUint32-9 || n%2 != 0 || uint64(n) != uint64(len(data)-8) {
		return a, errors.New("invalid RIFF WebP length")
	}

	stream := webpChunks{data: data[12:]}
	extended, err := stream.next()
	if err != nil {
		return a, err
	}
	if extended.tag != "VP8X" || len(extended.payload) != 10 {
		return a, errors.New("expected a 10-byte VP8X chunk before animation data")
	}
	if extended.payload[0]&webpAnimated == 0 {
		return a, errors.New("VP8X does not declare animation")
	}
	a.size = image.Pt(1+webpUint24(extended.payload[4:]), 1+webpUint24(extended.payload[7:]))
	if int64(a.size.X)*int64(a.size.Y) > math.MaxUint32 {
		return a, errors.New("WebP canvas dimensions exceed the format limit")
	}
	canvasBytes, err := l.canvasBytes(a.size)
	if err != nil {
		return a, err
	}

	seenAnimation := false
	for len(stream.data) != 0 {
		chunk, err := stream.next()
		if err != nil {
			return a, err
		}
		switch chunk.tag {
		case "ANIM":
			if seenAnimation || len(chunk.payload) != 6 {
				return a, errors.New("expected one 6-byte ANIM chunk")
			}
			seenAnimation = true
			p := chunk.payload
			a.fill = color.NRGBA{B: p[0], G: p[1], R: p[2], A: p[3]}
			a.totalPlays = uint64(binary.LittleEndian.Uint16(p[4:]))
		case "ANMF":
			if !seenAnimation {
				return a, errors.New("ANMF frame before ANIM chunk")
			}
			if err := l.checkFrames(canvasBytes, len(a.frames)+1); err != nil {
				return a, err
			}
			frame, err := parseWebPFrame(chunk.payload, a.size)
			if err != nil {
				return a, fmt.Errorf("frame %d: %w", len(a.frames)+1, err)
			}
			a.frames = append(a.frames, frame)
		case "VP8X", "VP8 ", "VP8L", "ALPH":
			return a, fmt.Errorf("unexpected top-level %.4q chunk", chunk.tag)
		}
		// Profiles and metadata do not affect the shared RGBA compositor.
	}
	if !seenAnimation {
		return a, errors.New("missing ANIM chunk")
	}
	return a, l.checkFrames(canvasBytes, len(a.frames))
}

func parseWebPFrame(data []byte, canvas image.Point) (webpFrame, error) {
	var f webpFrame
	if len(data) < 16 {
		return f, io.ErrUnexpectedEOF
	}
	origin := image.Pt(2*webpUint24(data), 2*webpUint24(data[3:]))
	size := image.Pt(1+webpUint24(data[6:]), 1+webpUint24(data[9:]))
	f.bounds = image.Rectangle{Min: origin, Max: origin.Add(size)}
	if !f.bounds.In(image.Rectangle{Max: canvas}) {
		return f, errors.New("frame bounds are outside the canvas")
	}
	f.duration = time.Duration(webpUint24(data[12:])) * time.Millisecond
	f.flags = data[15]

	stream := webpChunks{data: data[16:]}
	for len(stream.data) != 0 {
		chunk, err := stream.next()
		if err != nil {
			return f, err
		}
		switch chunk.tag {
		case "ALPH":
			if f.alpha.raw != nil || f.bitstream.raw != nil {
				return f, errors.New("duplicate or misplaced ALPH chunk")
			}
			f.alpha = chunk
		case "VP8 ", "VP8L":
			if f.bitstream.raw != nil {
				return f, errors.New("multiple WebP bitstreams in one frame")
			}
			f.bitstream = chunk
		case "VP8X", "ANIM", "ANMF", "ICCP", "EXIF", "XMP ":
			return f, fmt.Errorf("unexpected frame subchunk %.4q", chunk.tag)
		}
	}
	if f.bitstream.raw == nil {
		return f, errors.New("missing WebP frame bitstream")
	}
	encoded, err := f.bitstream.dimensions()
	if err != nil {
		return f, fmt.Errorf("invalid %s frame header: %w", f.bitstream.tag, err)
	}
	if encoded != size {
		return f, fmt.Errorf("encoded dimensions %v differ from ANMF dimensions %v", encoded, size)
	}
	if f.alpha.raw != nil {
		if f.bitstream.tag != "VP8 " {
			return f, errors.New("ALPH requires a lossy VP8 bitstream")
		}
		// ALPH has no independent dimensions. Use the verified VP8 size,
		// not an unchecked VP8X header, to bound its decompression.
		p := f.alpha.payload
		if len(p) < 2 || p[0]&3 > 1 || (p[0]&3 == 0 && int64(len(p)-1) != int64(size.X)*int64(size.Y)) {
			return f, errors.New("invalid ALPH compression or payload length")
		}
	}
	return f, nil
}

// reader presents only validated frame subchunks to the still-image decoder.
// A frame-sized VP8X header lets that decoder reconstruct its ALPH plane.
func (f webpFrame) reader() io.Reader {
	const extendedSize = 18
	var header [12 + extendedSize]byte
	copy(header[:], "RIFF\x00\x00\x00\x00WEBP")
	length := 4 + uint32(len(f.alpha.raw)) + uint32(len(f.bitstream.raw))
	end := 12
	if f.alpha.raw != nil {
		length += extendedSize
		end += extendedSize
		copy(header[12:], "VP8X\x0a\x00\x00\x00")
		header[20] = webpAlpha
		w, h := uint32(f.bounds.Dx()-1), uint32(f.bounds.Dy()-1)
		header[24], header[25], header[26] = byte(w), byte(w>>8), byte(w>>16)
		header[27], header[28], header[29] = byte(h), byte(h>>8), byte(h>>16)
	}
	binary.LittleEndian.PutUint32(header[4:8], length)
	return io.MultiReader(bytes.NewReader(header[:end]), bytes.NewReader(f.alpha.raw), bytes.NewReader(f.bitstream.raw))
}

type webpChunks struct{ data []byte }

type webpChunk struct {
	tag          string
	payload, raw []byte
}

func (s *webpChunks) next() (webpChunk, error) {
	if len(s.data) < 8 {
		return webpChunk{}, io.ErrUnexpectedEOF
	}
	n := uint64(binary.LittleEndian.Uint32(s.data[4:8]))
	padded := n + n%2
	if padded > uint64(len(s.data)-8) {
		return webpChunk{}, io.ErrUnexpectedEOF
	}
	end := 8 + int(padded)
	if n%2 != 0 && s.data[end-1] != 0 {
		return webpChunk{}, errors.New("nonzero RIFF chunk padding")
	}
	chunk := webpChunk{tag: string(s.data[:4]), payload: s.data[8 : 8+int(n)], raw: s.data[:end]}
	s.data = s.data[end:]
	return chunk, nil
}

func (c webpChunk) dimensions() (image.Point, error) {
	r := bytes.NewReader(c.payload)
	if c.tag == "VP8L" {
		cfg, err := vp8l.DecodeConfig(r)
		return image.Pt(cfg.Width, cfg.Height), err
	}
	d := vp8.NewDecoder()
	d.Init(r, len(c.payload))
	h, err := d.DecodeFrameHeader()
	if err != nil {
		return image.Point{}, err
	}
	if !h.KeyFrame {
		return image.Point{}, errors.New("expected a VP8 key frame")
	}
	return image.Pt(h.Width, h.Height), nil
}

func webpUint24(p []byte) int { return int(p[0]) | int(p[1])<<8 | int(p[2])<<16 }
