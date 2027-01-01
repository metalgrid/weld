package ui

import (
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"image"
	"io/fs"
	"math"
	"testing/fstest"
	"time"

	"github.com/metalgrid/weld/internal/animationasset"
	"github.com/metalgrid/weld/internal/imageasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Animation assets", func() {
	It("snapshots offset frames before disposal, preserving transparent and unrestored pixels", func() {
		data := animationGIF(3, 2, 3, 2,
			gifFixtureFrame{rect: image.Rect(1, 0, 3, 1), flags: 1, pixels: []byte{1, 0}},
			gifFixtureFrame{rect: image.Rect(0, 0, 2, 2), flags: 2<<2 | 1, delay: 3, pixels: []byte{2, 0, 0, 2}},
			gifFixtureFrame{rect: image.Rect(1, 0, 3, 1), flags: 3 << 2, delay: 7, pixels: []byte{3, 1}},
			gifFixtureFrame{rect: image.Rect(0, 1, 1, 2), flags: -1, pixels: []byte{2}},
			gifFixtureFrame{rect: image.Rect(2, 1, 3, 2), flags: -1, pixels: []byte{3}},
		)
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png")
		Expect(err).NotTo(HaveOccurred())
		clear(data)
		Expect(animation.Size()).To(Equal(image.Pt(3, 2)))
		sequence := animationasset.Resolve(animation)
		Expect(sequence.FrameCount()).To(Equal(5))
		Expect(sequence.TotalPlays()).To(Equal(uint64(3)))

		for i, want := range []struct {
			pixels string
			delay  time.Duration
		}{
			{".R....", 10 * time.Millisecond},
			{"GR..G.", 30 * time.Millisecond},
			{".BR...", 70 * time.Millisecond},
			{"...G..", 10 * time.Millisecond},
			{"...G.B", 10 * time.Millisecond},
		} {
			img, delay := sequence.Frame(i)
			root, region := imageasset.Resolve(img)
			Expect(region).To(Equal(image.Rect(0, 0, 3, 2)))
			Expect(root.RGBA).To(Equal(animationPixels(want.pixels)), "frame %d", i)
			Expect(delay).To(Equal(want.delay), "frame %d", i)
			cached, _ := sequence.Frame(i)
			Expect(cached).To(Equal(img))
		}
	})

	It("uses the logical-screen background for opaque frames with a global table", func() {
		data := animationGIF(3, 1, 3, -1,
			gifFixtureFrame{rect: image.Rect(1, 0, 2, 1), flags: 2 << 2, pixels: []byte{1}},
			gifFixtureFrame{rect: image.Rect(2, 0, 3, 1), flags: -1, pixels: []byte{2}},
		)
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png")
		Expect(err).NotTo(HaveOccurred())
		a := animationasset.Resolve(animation)
		Expect(a.TotalPlays()).To(Equal(uint64(1)))
		for i, want := range []string{"BRB", "BBG"} {
			img, _ := a.Frame(i)
			root, _ := imageasset.Resolve(img)
			Expect(root.RGBA).To(Equal(animationPixels(want)))
		}
	})

	It("decodes GIF87a with only a local color table and no opaque background", func() {
		frame := gifFixtureFrame{rect: image.Rect(1, 0, 2, 1), flags: -1, pixels: []byte{2}}
		global := animationGIF(2, 1, 0, -1, frame)
		data := bytes.Clone(global[:13])
		copy(data, "GIF87a")
		data[10] = 0
		data = append(data, global[25:35]...) // Image separator and descriptor.
		data[len(data)-1] = 0x81
		data = append(data, global[13:25]...) // Move the palette to this descriptor.
		data = append(data, global[35:]...)

		animation, err := LoadAnimationFS(animationFiles(data), "asset.png")
		Expect(err).NotTo(HaveOccurred())
		img, _ := animationasset.Resolve(animation).Frame(0)
		root, _ := imageasset.Resolve(img)
		Expect(root.RGBA).To(Equal(animationPixels(".G")))
	})

	It("keeps infinite playback and applies only the configured duration floor", func() {
		data := animationGIF(1, 1, 0, 0,
			gifFixtureFrame{rect: image.Rect(0, 0, 1, 1), flags: 0, pixels: []byte{1}},
			gifFixtureFrame{rect: image.Rect(0, 0, 1, 1), flags: 0, delay: 6, pixels: []byte{1}},
		)
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png", AnimationLimits{MinFrameDuration: 23 * time.Millisecond})
		Expect(err).NotTo(HaveOccurred())
		a := animationasset.Resolve(animation)
		Expect(a.TotalPlays()).To(BeZero())
		first, short := a.Frame(0)
		second, long := a.Frame(1)
		Expect(short).To(Equal(23 * time.Millisecond))
		Expect(long).To(Equal(60 * time.Millisecond))
		x, _ := imageasset.Resolve(first)
		y, _ := imageasset.Resolve(second)
		Expect(x.ID).To(Equal(y.ID), "identical frame pixels reuse the existing texture identity")
	})

	It("returns a zero animation on a bad limit set or file name", func() {
		for _, limits := range [][]AnimationLimits{
			{{}, {}}, {{MaxEncodedBytes: -1}}, {{MaxDecodedBytes: -1}}, {{MaxFrames: -1}}, {{MinFrameDuration: -1}},
		} {
			animation, err := LoadAnimationFS(nil, "asset.png", limits...)
			Expect(err).To(MatchError(ContainSubstring("limit")))
			Expect(animation).To(BeZero())
		}
		for _, name := range []string{".", "../asset", "a//b", "a:b", "a\\b", "a\x00b"} {
			animation, err := LoadAnimationFS(fstest.MapFS{}, name)
			Expect(err).To(MatchError(fs.ErrInvalid))
			Expect(animation).To(BeZero())
		}
		animation, err := LoadAnimationFS(fstest.MapFS{}, "asset.png")
		Expect(err).To(MatchError(fs.ErrNotExist))
		Expect(animation.Size()).To(BeZero())
		sequence := animationasset.Resolve(animation)
		Expect(sequence.FrameCount()).To(BeZero())
		frame, duration := sequence.Frame(0)
		Expect(frame).To(BeZero())
		Expect(duration).To(BeZero())
	})

	It("applies inclusive encoded, aggregate canvas and frame budgets", func() {
		frame := gifFixtureFrame{rect: image.Rect(0, 0, 1, 1), flags: -1, pixels: []byte{1}}
		data := animationGIF(4, 3, 0, 65535, frame, frame)
		limits := AnimationLimits{MaxEncodedBytes: int64(len(data)), MaxDecodedBytes: 96, MaxFrames: 2}
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png", limits)
		Expect(err).NotTo(HaveOccurred())
		sequence := animationasset.Resolve(animation)
		Expect(sequence.TotalPlays()).To(Equal(uint64(65536)))
		for _, index := range []int{-1, 2} {
			img, delay := sequence.Frame(index)
			Expect(img).To(BeZero())
			Expect(delay).To(BeZero())
		}

		for _, tc := range []struct {
			limit AnimationLimits
			want  string
		}{
			{AnimationLimits{MaxEncodedBytes: int64(len(data) - 1)}, "encoded byte limit"},
			{AnimationLimits{MaxDecodedBytes: 95}, "full-canvas frames exceed"},
			{AnimationLimits{MaxFrames: 1}, "1-frame limit"},
			{AnimationLimits{MinFrameDuration: math.MaxInt64}, "pass duration overflows"},
		} {
			img, err := LoadAnimationFS(animationFiles(data), "asset.png", tc.limit)
			Expect(err).To(MatchError(ContainSubstring(tc.want)))
			Expect(img).To(BeZero())
		}
	})

	It("checks default budgets before attempting to decode malformed LZW data", func() {
		frame := gifFixtureFrame{rect: image.Rect(0, 0, 1, 1), flags: -1, badLZW: true}
		wide := animationGIF(65535, 65535, 0, -1, frame)
		_, err := LoadAnimationFS(animationFiles(wide), "asset.png")
		Expect(err).To(MatchError(ContainSubstring("67108864-byte decoded byte limit")))

		one := animationGIF(1, 1, 0, -1, frame)
		const header = 13 + 12
		many := bytes.Clone(one[:header])
		many = append(many, bytes.Repeat(one[header:len(one)-1], 1025)...)
		many = append(many, 0x3b)
		_, err = LoadAnimationFS(animationFiles(many), "asset.png")
		Expect(err).To(MatchError(ContainSubstring("1024-frame limit")))
		_, err = LoadAnimationFS(animationFiles(one), "asset.png")
		Expect(err).To(MatchError(ContainSubstring("decode GIF")))
	})

	It("rejects malformed or unsupported streams instead of returning a partial animation", func() {
		frame := gifFixtureFrame{rect: image.Rect(0, 0, 1, 1), flags: -1, pixels: []byte{1}}
		data := animationGIF(1, 1, 0, -1, frame)
		for i := 6; i < len(data); i++ {
			animation, err := LoadAnimationFS(animationFiles(data[:i]), "asset.png")
			Expect(err).To(HaveOccurred(), "prefix of length %d", i)
			Expect(animation).To(BeZero())
		}
		outside := frame
		outside.rect = image.Rect(1, 0, 2, 1)
		empty := frame
		empty.rect = image.Rect(0, 0, 0, 1)
		reserved := frame
		reserved.flags = 7 << 2
		for _, tc := range []struct {
			data []byte
			want string
		}{
			{[]byte("not a GIF"), "unsupported animation format"},
			{animationGIF(0, 1, 0, -1, frame), "invalid canvas dimensions"},
			{animationGIF(1, 1, 0, -1), "no frames"},
			{animationGIF(1, 1, 0, -1, outside), "frame bounds"},
			{animationGIF(1, 1, 0, -1, empty), "frame bounds"},
			{animationGIF(1, 1, 0, -1, reserved), "invalid graphic control"},
			{animationGIF(1, 1, 7, -1, frame), "background index"},
			{append(bytes.Clone(data), 0x00), "invalid GIF trailer"},
		} {
			animation, err := LoadAnimationFS(animationFiles(tc.data), "asset.png")
			Expect(err).To(MatchError(ContainSubstring(tc.want)))
			Expect(animation).To(BeZero())
		}
	})
})

func animationFiles(data []byte) fstest.MapFS {
	return fstest.MapFS{"asset.png": {Data: data}}
}

type gifFixtureFrame struct {
	rect   image.Rectangle
	flags  int // Negative omits the graphic control extension.
	delay  uint16
	pixels []byte
	badLZW bool
}

// animationGIF writes the container directly to control missing extensions,
// partial frames and malformed data independently of image/gif's encoder.
func animationGIF(width, height uint16, background byte, repeats int, frames ...gifFixtureFrame) []byte {
	append16 := binary.LittleEndian.AppendUint16
	data := append16(append16([]byte("GIF89a"), width), height)
	data = append(data, 0x81, background, 0,
		0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255)
	if repeats >= 0 {
		data = append(data, "\x21\xff\x0bNETSCAPE2.0\x03\x01"...)
		data = append(append16(data, uint16(repeats)), 0)
	}
	for _, frame := range frames {
		if frame.flags >= 0 {
			data = append(data, 0x21, 0xf9, 4, byte(frame.flags))
			data = append(append16(data, frame.delay), 0, 0)
		}
		data = append(data, 0x2c)
		for _, v := range []int{frame.rect.Min.X, frame.rect.Min.Y, frame.rect.Dx(), frame.rect.Dy()} {
			data = append16(data, uint16(v))
		}
		data = append(data, 0, 2)
		if frame.badLZW {
			data = append(data, 1, 0xff, 0)
			continue
		}
		var compressed bytes.Buffer
		writer := lzw.NewWriter(&compressed, lzw.LSB, 2)
		_, err := writer.Write(frame.pixels)
		Expect(err).NotTo(HaveOccurred())
		Expect(writer.Close()).To(Succeed())
		Expect(compressed.Len()).To(BeNumerically("<=", 255))
		data = append(data, byte(compressed.Len()))
		data = append(data, compressed.Bytes()...)
		data = append(data, 0)
	}
	return append(data, 0x3b)
}

func animationPixels(symbols string) []byte {
	colors := map[rune][4]byte{
		'.': {0, 0, 0, 0},
		'R': {255, 0, 0, 255},
		'G': {0, 255, 0, 255},
		'B': {0, 0, 255, 255},
	}
	pixels := make([]byte, 0, len(symbols)*4)
	for _, symbol := range symbols {
		color := colors[symbol]
		pixels = append(pixels, color[:]...)
	}
	return pixels
}
