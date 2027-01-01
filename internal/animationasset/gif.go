package animationasset

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
	"time"
)

const (
	gifColorTable      = 1 << 7
	gifTransparent     = 1 << 0
	gifGraphicControl  = 0xf9
	gifImageDescriptor = 0x2c
	gifTrailer         = 0x3b
)

func (d decoder[T]) decodeGIF(data []byte) (Handle[T], error) {
	plays := uint64(1)
	size, flags, err := d.limits.preflightGIF(data, &plays)
	if err != nil {
		return Handle[T]{}, fmt.Errorf("GIF preflight: %w", err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return Handle[T]{}, fmt.Errorf("decode GIF: %w", err)
	}
	if len(decoded.Image) != len(flags) || size != image.Pt(decoded.Config.Width, decoded.Config.Height) {
		return Handle[T]{}, errors.New("GIF dimensions or frame count differ from preflight")
	}

	var logicalBackground color.Color = color.Transparent
	if palette, ok := decoded.Config.ColorModel.(color.Palette); ok && len(palette) != 0 {
		logicalBackground = palette[decoded.BackgroundIndex]
	}
	// Transparent GIF frames expose what is behind the image. An opaque frame
	// uses the logical-screen background if there is a global palette.
	backgroundFor := func(flags byte) color.Color {
		if flags&gifTransparent != 0 {
			return color.Transparent
		}
		return logicalBackground
	}

	c := d.compose(size, len(flags), plays, backgroundFor(flags[0]))
	for i, frame := range decoded.Image {
		dispose := keep
		switch gifDisposal(flags[i]) {
		case gif.DisposalBackground:
			dispose = background
		case gif.DisposalPrevious:
			dispose = previous
		}
		if err := c.add(frame, time.Duration(decoded.Delay[i])*10*time.Millisecond, draw.Over, dispose, backgroundFor(flags[i])); err != nil {
			return Handle[T]{}, fmt.Errorf("GIF frame %d: %w", i+1, err)
		}
	}
	return c.finish(), nil
}

// preflightGIF walks the container without decompressing any pixels. All
// descriptors are bounded before DecodeAll allocates its paletted frames.
func (l Limits) preflightGIF(data []byte, plays *uint64) (image.Point, []byte, error) {
	s := gifStream{data: data, plays: plays}
	header := s.take(13)
	if header == nil {
		return image.Point{}, nil, io.ErrUnexpectedEOF
	}
	size := image.Pt(gifUint16(header[6:]), gifUint16(header[8:]))
	canvasBytes, err := l.canvasBytes(size)
	if err != nil {
		return image.Point{}, nil, err
	}
	globalColors := s.colorTable(header[10])
	if s.err != nil {
		return image.Point{}, nil, s.err
	}
	if globalColors != 0 && int(header[11]) >= globalColors {
		return image.Point{}, nil, errors.New("background index is outside the global color table")
	}

	// image/gif does not reset its disposal method after a frame. Keep the
	// original per-frame flags, including zero when no graphic control exists.
	var flags []byte
	var control []byte
	for s.err == nil {
		switch block := s.byte(); block {
		case gifImageDescriptor:
			if err := l.checkFrames(canvasBytes, len(flags)+1); err != nil {
				return image.Point{}, nil, err
			}
			flag, err := s.frame(size, globalColors, control)
			if err != nil {
				return image.Point{}, nil, fmt.Errorf("frame %d: %w", len(flags)+1, err)
			}
			flags = append(flags, flag)
			control = nil
		case 0x21:
			if label := s.byte(); label == gifGraphicControl {
				if control != nil {
					return image.Point{}, nil, errors.New("multiple graphic controls for one frame")
				}
				control = s.take(6)
				if control != nil && (control[0] != 4 || control[5] != 0 || gifDisposal(control[1]) > gif.DisposalPrevious) {
					return image.Point{}, nil, errors.New("invalid graphic control block")
				}
			} else {
				s.extension(label)
			}
		case gifTrailer:
			if len(s.data) != 0 || control != nil {
				return image.Point{}, nil, errors.New("invalid GIF trailer or unused graphic control")
			}
			return size, flags, l.checkFrames(canvasBytes, len(flags))
		default:
			if s.err == nil {
				s.err = fmt.Errorf("unknown block type 0x%02x", block)
			}
		}
	}
	return image.Point{}, nil, s.err
}

type gifStream struct {
	data  []byte
	err   error
	plays *uint64
}

func (s *gifStream) take(n int) []byte {
	if s.err != nil {
		return nil
	}
	if n > len(s.data) {
		s.err = io.ErrUnexpectedEOF
		return nil
	}
	out := s.data[:n]
	s.data = s.data[n:]
	return out
}

func (s *gifStream) byte() byte {
	if b := s.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (s *gifStream) colorTable(flags byte) int {
	if flags&gifColorTable == 0 {
		return 0
	}
	colors := 2 << (flags & 7)
	s.take(3 * colors)
	return colors
}

func (s *gifStream) subBlocks() {
	for size := s.byte(); size != 0; size = s.byte() {
		s.take(int(size))
	}
}

func (s *gifStream) extension(label byte) {
	if s.err != nil {
		return
	}
	switch label {
	case 0xfe: // Comment.
	case 0xff: // Application.
		size := s.byte()
		if s.err != nil {
			return
		}
		// The Go decoder also accepts the 10-byte Adobe variant.
		if size != 11 && size != 10 {
			s.err = errors.New("invalid application extension block size")
			return
		}
		name := string(s.take(int(size)))
		if name == "NETSCAPE2.0" || name == "ANIMEXTS1.0" {
			loop := s.take(4)
			if loop == nil {
				return
			}
			if loop[0] != 3 || loop[1] != 1 {
				s.err = errors.New("invalid GIF loop control block")
				return
			}
			count := binary.LittleEndian.Uint16(loop[2:])
			*s.plays = 0
			if count != 0 {
				*s.plays = uint64(count) + 1
			}
		}
	case 0x01:
		// Plain Text renders pixels but image/gif skips it, which could also
		// apply its graphic control to the wrong graphic.
		s.err = errors.New("unsupported GIF Plain Text extension")
	default:
		s.err = fmt.Errorf("unknown GIF extension 0x%02x", label)
	}
	s.subBlocks()
}

func (s *gifStream) frame(canvas image.Point, globalColors int, control []byte) (byte, error) {
	descriptor := s.take(9)
	if descriptor == nil {
		return 0, s.err
	}
	x, y := gifUint16(descriptor), gifUint16(descriptor[2:])
	w, h := gifUint16(descriptor[4:]), gifUint16(descriptor[6:])
	if w == 0 || h == 0 || x+w > canvas.X || y+h > canvas.Y {
		return 0, errors.New("frame bounds are empty or outside the canvas")
	}
	colors := cmp.Or(s.colorTable(descriptor[8]), globalColors)
	if s.err != nil {
		return 0, s.err
	}
	if colors == 0 {
		return 0, errors.New("missing frame color table")
	}
	var flags byte
	if control != nil {
		flags = control[1]
		if flags&gifTransparent != 0 && int(control[4]) >= colors {
			return 0, errors.New("transparent index is outside the frame color table")
		}
	}
	width := s.byte()
	if s.err != nil {
		return 0, s.err
	}
	if width < 2 || width > 8 {
		return 0, errors.New("invalid GIF LZW code size")
	}
	s.subBlocks()
	return flags, s.err
}

func gifUint16(data []byte) int   { return int(binary.LittleEndian.Uint16(data)) }
func gifDisposal(flags byte) byte { return (flags >> 2) & 7 }
