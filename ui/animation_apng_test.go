package ui

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"math"
	"slices"
	"testing/fstest"
	"time"

	"github.com/metalgrid/weld/internal/animationasset"
	"github.com/metalgrid/weld/internal/imageasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("APNG assets", func() {
	It("skips the default image and snapshots offset frames with source, over and both disposals", func() {
		fixture := apngFixture{
			width: 3, height: 2, depth: 8, colorType: 6, plays: 3,
			fallback: apngTestRows("BBB", "BBB"),
			frames: []apngFixtureFrame{
				{bounds: image.Rect(1, 0, 3, 1), numerator: 1, denominator: 100, rows: apngTestRows("RB")},
				{bounds: image.Rect(1, 0, 3, 1), numerator: 3, blend: 1, disposal: 2, rows: apngTestRows(".H")},
				{bounds: image.Rect(0, 0, 2, 2), numerator: 1, denominator: 3, disposal: 1, rows: apngTestRows("G.", ".G")},
				{bounds: image.Rect(2, 1, 3, 2), numerator: 7, denominator: 100, rows: apngTestRows("B")},
			},
		}
		data := fixture.chunks().encode()
		a, err := LoadAnimationFS(apngTestFS(data), "asset.gif", AnimationLimits{MinFrameDuration: 23 * time.Millisecond})
		Expect(err).NotTo(HaveOccurred())
		clear(data)
		Expect(a.Size()).To(Equal(image.Pt(3, 2)))
		sequence := animationasset.Resolve(a)
		Expect(sequence.TotalPlays()).To(Equal(uint64(3)))
		Expect(sequence.FrameCount()).To(Equal(4))
		for i, want := range []struct {
			pixels string
			delay  time.Duration
		}{
			{".RB...", 23 * time.Millisecond},
			{".RP...", 30 * time.Millisecond},
			{"G.B.G.", time.Second / 3},
			{"..B..B", 70 * time.Millisecond},
		} {
			img, delay := sequence.Frame(i)
			root, region := imageasset.Resolve(img)
			Expect(region).To(Equal(image.Rect(0, 0, 3, 2)))
			Expect(root.RGBA).To(Equal(apngTestPixels(want.pixels)), "frame %d", i)
			Expect(delay).To(Equal(want.delay), "frame %d", i)
		}
	})

	It("includes the controlled default image and reuses indexed colors and tRNS on fdAT frames", func() {
		fixture := apngFixture{
			width: 3, height: 1, depth: 2, colorType: 3, included: true,
			metadata: []apngTestChunk{
				{"PLTE", []byte{255, 0, 0, 0, 255, 0, 255, 255, 255, 0, 0, 255}},
				{"tRNS", []byte{255, 128, 0}},
			},
			frames: []apngFixtureFrame{
				{bounds: image.Rect(0, 0, 3, 1), disposal: 2, rows: []byte{0, 0b00101100}},
				{bounds: image.Rect(0, 0, 2, 1), rows: []byte{0, 0b01000000}},
				{bounds: image.Rect(1, 0, 2, 1), blend: 1, rows: []byte{0, 0b10000000}},
			},
		}
		a, err := LoadAnimationFS(apngTestFS(fixture.chunks().encode()), "asset.gif")
		Expect(err).NotTo(HaveOccurred())
		sequence := animationasset.Resolve(a)
		Expect(sequence.TotalPlays()).To(BeZero())
		Expect(sequence.FrameCount()).To(Equal(3))
		for i, want := range []string{"R.B", "gR.", "gR."} {
			img, delay := sequence.Frame(i)
			root, _ := imageasset.Resolve(img)
			Expect(root.RGBA).To(Equal(apngTestPixels(want)), "frame %d", i)
			Expect(delay).To(Equal(10 * time.Millisecond))
		}
	})

	It("uses grayscale transparency and interlacing in a single-frame animation", func() {
		fixture := apngFixture{
			width: 1, height: 1, depth: 16, colorType: 0, included: true, plays: 1,
			metadata: []apngTestChunk{{"tRNS", []byte{0x12, 0x34}}},
			frames:   []apngFixtureFrame{{bounds: image.Rect(0, 0, 1, 1), rows: []byte{0, 0x12, 0x34}}},
		}
		chunks := fixture.chunks()
		chunks.first("IHDR").payload[12] = 1 // Only the first Adam7 pass has pixels at 1×1.
		a, err := LoadAnimationFS(apngTestFS(chunks.encode()), "asset.gif")
		Expect(err).NotTo(HaveOccurred())
		sequence := animationasset.Resolve(a)
		Expect(sequence.TotalPlays()).To(Equal(uint64(1)))
		Expect(sequence.FrameCount()).To(Equal(1))
		img, _ := sequence.Frame(0)
		root, _ := imageasset.Resolve(img)
		Expect(root.RGBA).To(Equal(apngTestPixels(".")))
	})

	It("rejects out-of-range palette entries in both transparency and pixels", func() {
		fixture := apngFixture{
			width: 1, height: 1, depth: 2, colorType: 3, included: true,
			metadata: []apngTestChunk{{"PLTE", []byte{255, 0, 0}}},
			frames:   []apngFixtureFrame{{bounds: image.Rect(0, 0, 1, 1), rows: []byte{0, 0b01000000}}},
		}
		a, err := LoadAnimationFS(apngTestFS(fixture.chunks().encode()), "asset.gif")
		Expect(err).To(MatchError(ContainSubstring("pixel index outside the PNG palette")))
		Expect(a).To(BeZero())

		fixture.metadata = append(fixture.metadata, apngTestChunk{"tRNS", []byte{255, 0}})
		a, err = LoadAnimationFS(apngTestFS(fixture.chunks().encode()), "asset.gif")
		Expect(err).To(MatchError(ContainSubstring("APNG preflight: invalid or misplaced tRNS")))
		Expect(a).To(BeZero())
	})

	It("bounds encoded bytes, full-canvas frames and the pass duration", func() {
		fixture := apngTestFixture()
		fixture.plays = math.MaxInt32
		data := fixture.chunks().encode()
		a, err := LoadAnimationFS(apngTestFS(data), "asset.gif", AnimationLimits{
			MaxEncodedBytes: int64(len(data)), MaxDecodedBytes: 16, MaxFrames: 2,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(animationasset.Resolve(a).TotalPlays()).To(Equal(uint64(math.MaxInt32)))
		for _, tc := range []struct {
			limit AnimationLimits
			want  string
		}{
			{AnimationLimits{MaxEncodedBytes: int64(len(data) - 1)}, "encoded byte limit"},
			{AnimationLimits{MaxDecodedBytes: 7}, "canvas dimensions"},
			{AnimationLimits{MaxDecodedBytes: 15}, "full-canvas frames exceed"},
			{AnimationLimits{MaxFrames: 1}, "1-frame limit"},
			{AnimationLimits{MinFrameDuration: math.MaxInt64}, "pass duration overflows"},
		} {
			a, err := LoadAnimationFS(apngTestFS(data), "asset.gif", tc.limit)
			Expect(err).To(MatchError(ContainSubstring(tc.want)))
			Expect(a).To(BeZero())
		}
	})

	It("rejects all truncated prefixes and malformed chunks without a still fallback", func() {
		valid := apngTestFixture().chunks().encode()
		for i := range len(valid) {
			a, err := LoadAnimationFS(apngTestFS(valid[:i]), "asset.gif")
			Expect(err).To(HaveOccurred(), "prefix of length %d", i)
			Expect(a).To(BeZero())
		}
		for _, tc := range []struct {
			mutate func(apngTestChunks) []byte
			want   string
		}{
			{func(c apngTestChunks) []byte { return c.without("acTL", "fcTL", "fdAT").encode() }, "still PNG"},
			{func(c apngTestChunks) []byte { return append(c.encode(), 0) }, "trailing data"},
			{func(c apngTestChunks) []byte { return c.set32("IHDR", 0, math.MaxUint32).encode() }, "canvas dimensions"},
			{func(c apngTestChunks) []byte { return c.set32("IHDR", 0, 1<<30).encode() }, "decoded byte limit"},
			{func(c apngTestChunks) []byte { return c.set32("acTL", 0, 0).encode() }, "no frames"},
			{func(c apngTestChunks) []byte { return c.set32("acTL", 0, 3).encode() }, "frame count differs"},
			{func(c apngTestChunks) []byte { return c.set32("acTL", 0, 1025).encode() }, "1024-frame limit"},
			{func(c apngTestChunks) []byte { return c.set32("fcTL", 0, 1).encode() }, "sequence number"},
			{func(c apngTestChunks) []byte { return c.set32("fdAT", 0, 0).encode() }, "sequence number"},
			{func(c apngTestChunks) []byte { return c.set32("fcTL", 12, math.MaxUint32).encode() }, "frame bounds"},
			{func(c apngTestChunks) []byte { return c.set32("fcTL", 4, 0).encode() }, "frame bounds"},
			{func(c apngTestChunks) []byte { c.first("fcTL").payload[24] = 3; return c.encode() }, "disposal or blend"},
			{func(c apngTestChunks) []byte { c.first("fcTL").payload[25] = 2; return c.encode() }, "disposal or blend"},
			{func(c apngTestChunks) []byte { c.first("IDAT").payload[0] = 0; return c.encode() }, "decode APNG default image"},
			{func(c apngTestChunks) []byte { c.first("fdAT").payload = []byte{0, 0, 0}; return c.encode() }, "sequence number"},
			{func(c apngTestChunks) []byte { c.first("fdAT").payload = []byte{0, 0, 0, 3}; return c.encode() }, "sequence number"},
			{func(c apngTestChunks) []byte {
				c = c.without("fdAT")
				for _, ch := range slices.Backward(c) {
					if ch.kind == "fcTL" {
						binary.BigEndian.PutUint32(ch.payload, 1)
						break
					}
				}
				return c.encode()
			}, "missing fdAT frame data"},
			{func(c apngTestChunks) []byte { return append(c[:1:1], c...).encode() }, "duplicate IHDR"},
			{func(c apngTestChunks) []byte { c.first("tEXt").kind = "TEST"; return c.encode() }, "unknown critical"},
			{func(c apngTestChunks) []byte { c.first("tEXt").kind = "tE!t"; return c.encode() }, "invalid PNG chunk type"},
			{func(c apngTestChunks) []byte { b := c.encode(); b[len(b)-1] ^= 1; return b }, "invalid IEND CRC"},
			{func(c apngTestChunks) []byte { b := c.encode(); b[8] = 0x80; return b }, "invalid PNG chunk length"},
		} {
			a, err := LoadAnimationFS(apngTestFS(tc.mutate(apngTestFixture().chunks())), "asset.gif")
			Expect(err).To(MatchError(ContainSubstring(tc.want)))
			Expect(a).To(BeZero())
		}
	})

	It("preflights the last frame before decoding a corrupt default image or frame payload", func() {
		chunks := apngTestFixture().chunks()
		chunks.first("IDAT").payload[0] = 0
		var lastControl []byte
		for _, ch := range chunks {
			if ch.kind == "fcTL" {
				lastControl = ch.payload
			}
		}
		binary.BigEndian.PutUint32(lastControl[16:], 2)
		_, err := LoadAnimationFS(apngTestFS(chunks.encode()), "asset.gif")
		Expect(err).To(MatchError(ContainSubstring("APNG preflight: frame 2: frame bounds")))

		chunks = apngTestFixture().chunks()
		for _, ch := range chunks {
			if ch.kind == "fdAT" && len(ch.payload) > 4 {
				ch.payload[4] = 0
				break
			}
		}
		a, err := LoadAnimationFS(apngTestFS(chunks.encode()), "asset.gif")
		Expect(err).To(MatchError(ContainSubstring("decode APNG frame 1")))
		Expect(a).To(BeZero())
	})

	It("requires the included default image to have full canvas bounds", func() {
		fixture := apngTestFixture()
		fixture.included = true
		_, err := LoadAnimationFS(apngTestFS(fixture.chunks().encode()), "asset.gif")
		Expect(err).To(MatchError(ContainSubstring("default image frame must cover the canvas")))
	})
})

type apngFixtureFrame struct {
	bounds                 image.Rectangle
	numerator, denominator uint16
	disposal, blend        byte
	rows                   []byte
}

type apngFixture struct {
	width, height    uint32
	depth, colorType byte
	plays            uint32
	included         bool
	fallback         []byte
	metadata         apngTestChunks
	frames           []apngFixtureFrame
}

func apngTestFixture() apngFixture {
	return apngFixture{
		width: 2, height: 1, depth: 8, colorType: 6, fallback: apngTestRows("BB"),
		frames: []apngFixtureFrame{
			{bounds: image.Rect(0, 0, 1, 1), rows: apngTestRows("R")},
			{bounds: image.Rect(1, 0, 2, 1), rows: apngTestRows("B")},
		},
	}
}

// chunks builds the container from raw scanlines, including fragmented data,
// empty data chunks, and metadata interleaved between fdAT chunks.
func (f apngFixture) chunks() apngTestChunks {
	u32 := binary.BigEndian.AppendUint32
	u16 := binary.BigEndian.AppendUint16
	header := append(u32(u32(nil, f.width), f.height), f.depth, f.colorType, 0, 0, 0)
	chunks := apngTestChunks{{"IHDR", header}, {"acTL", u32(u32(nil, uint32(len(f.frames))), f.plays)}}
	chunks = append(chunks, f.metadata...)
	idat := func(rows []byte) {
		data := apngTestCompress(rows)
		chunks = append(chunks, apngTestChunk{"IDAT", data[:1]}, apngTestChunk{"IDAT", nil}, apngTestChunk{"IDAT", data[1:]})
	}
	if !f.included {
		idat(f.fallback)
	}
	var sequence uint32
	for i, frame := range f.frames {
		control := u32(nil, sequence)
		sequence++
		for _, value := range []int{frame.bounds.Dx(), frame.bounds.Dy(), frame.bounds.Min.X, frame.bounds.Min.Y} {
			control = u32(control, uint32(value))
		}
		control = append(u16(u16(control, frame.numerator), frame.denominator), frame.disposal, frame.blend)
		chunks = append(chunks, apngTestChunk{"fcTL", control})
		if f.included && i == 0 {
			idat(frame.rows)
			continue
		}
		data := apngTestCompress(frame.rows)
		for part, payload := range [][]byte{nil, data[:1], data[1:]} {
			if part == 2 {
				chunks = append(chunks, apngTestChunk{"tEXt", []byte("note\x00metadata")})
			}
			chunks = append(chunks, apngTestChunk{"fdAT", append(u32(nil, sequence), payload...)})
			sequence++
		}
	}
	return append(chunks, apngTestChunk{"IEND", nil})
}

type apngTestChunk struct {
	kind    string
	payload []byte
}

type apngTestChunks []apngTestChunk

func (c apngTestChunks) encode() []byte {
	data := []byte("\x89PNG\r\n\x1a\n")
	for _, ch := range c {
		data = binary.BigEndian.AppendUint32(data, uint32(len(ch.payload)))
		start := len(data)
		data = append(data, ch.kind...)
		data = append(data, ch.payload...)
		data = binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data[start:]))
	}
	return data
}

func (c apngTestChunks) first(kind string) *apngTestChunk {
	for i := range c {
		if c[i].kind == kind {
			return &c[i]
		}
	}
	panic("fixture chunk not found: " + kind)
}

func (c apngTestChunks) set32(kind string, offset int, value uint32) apngTestChunks {
	binary.BigEndian.PutUint32(c.first(kind).payload[offset:], value)
	return c
}

func (c apngTestChunks) without(kinds ...string) apngTestChunks {
	var filtered apngTestChunks
	for _, ch := range c {
		if !slices.Contains(kinds, ch.kind) {
			filtered = append(filtered, ch)
		}
	}
	return filtered
}

func apngTestFS(data []byte) fstest.MapFS {
	return fstest.MapFS{"asset.gif": {Data: data}}
}

func apngTestCompress(rows []byte) []byte {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	_, err := z.Write(rows)
	Expect(err).NotTo(HaveOccurred())
	Expect(z.Close()).To(Succeed())
	return b.Bytes()
}

func apngTestRows(rows ...string) []byte {
	var data []byte
	for _, row := range rows {
		data = append(data, 0) // PNG filter None.
		for _, symbol := range row {
			if symbol == 'H' {
				data = append(data, 255, 0, 0, 128) // Straight alpha in the file.
			} else {
				data = append(data, apngTestPixels(string(symbol))...)
			}
		}
	}
	return data
}

func apngTestPixels(symbols string) []byte {
	colors := map[rune][4]byte{
		'.': {0, 0, 0, 0},
		'R': {255, 0, 0, 255},
		'G': {0, 255, 0, 255},
		'B': {0, 0, 255, 255},
		'P': {128, 0, 127, 255}, // Half red over opaque blue.
		'g': {0, 128, 0, 128},   // Premultiplied green with half alpha.
	}
	pixels := make([]byte, 0, len(symbols)*4)
	for _, symbol := range symbols {
		pixel := colors[symbol]
		pixels = append(pixels, pixel[:]...)
	}
	return pixels
}
