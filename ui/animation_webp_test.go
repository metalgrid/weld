package ui

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image"
	"math"
	"time"

	"github.com/metalgrid/weld/internal/animationasset"
	"github.com/metalgrid/weld/internal/imageasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Animated WebP assets", func() {
	It("composes lossless offset frames with source-over, replacement and background disposal", func() {
		data := animationWebP(4, 4, 3, [4]byte{255, 0, 0, 128},
			webpFixtureFrame{rect: image.Rect(2, 2, 4, 4), flags: 2, chunks: webpStillChunk("VP8L", webpRed)},
			webpFixtureFrame{rect: image.Rect(2, 2, 3, 3), flags: 1, delay: 31, chunks: webpStillChunk("VP8L", webpHalfGreen)},
			webpFixtureFrame{rect: image.Rect(0, 0, 1, 1), flags: 2, delay: 70_003, chunks: webpStillChunk("VP8L", webpClear)},
		)
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png", AnimationLimits{MinFrameDuration: 21 * time.Millisecond})
		Expect(err).NotTo(HaveOccurred())
		clear(data)
		Expect(animation.Size()).To(Equal(image.Pt(4, 4)))
		sequence := animationasset.Resolve(animation)
		Expect(sequence.FrameCount()).To(Equal(3))
		Expect(sequence.TotalPlays()).To(Equal(uint64(3)))

		for i, want := range []struct {
			pixels string
			delay  time.Duration
		}{
			{"BBBB" + "BBBB" + "BBRR" + "BBRR", 21 * time.Millisecond},
			{"BBBB" + "BBBB" + "BBMR" + "BBRR", 31 * time.Millisecond},
			{".BBB" + "BBBB" + "BBBR" + "BBRR", 70_003 * time.Millisecond},
		} {
			frame, delay := sequence.Frame(i)
			root, region := imageasset.Resolve(frame)
			Expect(region).To(Equal(image.Rect(0, 0, 4, 4)))
			Expect(root.RGBA).To(Equal(webpExpectedPixels(want.pixels)), "frame %d", i)
			Expect(delay).To(Equal(want.delay), "frame %d", i)
		}
	})

	It("decodes lossy VP8 with filtered raw, compressed and absent alpha", func() {
		raw := webpFixtureChunk("ALPH", []byte{4, 128, 128, 127, 65}) // Horizontal filter: 128, 0, 255, 64.
		compressed := webpStillChunk("ALPH", webpCompressedAlpha)
		white := webpStillChunk("VP8 ", webpWhite)
		data := animationWebP(4, 4, 0, [4]byte{},
			webpFixtureFrame{rect: image.Rect(2, 2, 4, 4), flags: 3, chunks: append(raw, white...)},
			webpFixtureFrame{rect: image.Rect(0, 2, 2, 4), flags: 2, chunks: append(compressed, white...)},
			webpFixtureFrame{rect: image.Rect(2, 0, 4, 2), chunks: white},
		)
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png")
		Expect(err).NotTo(HaveOccurred())
		sequence := animationasset.Resolve(animation)
		Expect(sequence.TotalPlays()).To(BeZero())
		for i, pixels := range []string{
			"...." + "...." + "..H." + "..WQ",
			"...." + "...." + "SS.." + "SS..",
			"..WW" + "..WW" + "SS.." + "SS..",
		} {
			frame, delay := sequence.Frame(i)
			root, _ := imageasset.Resolve(frame)
			Expect(root.RGBA).To(Equal(webpExpectedPixels(pixels)), "frame %d", i)
			Expect(delay).To(Equal(10 * time.Millisecond))
		}
	})

	It("expands VP8 black and white and blends corrected color through lossy alpha", func() {
		rect := image.Rect(0, 0, 3, 3)
		data := animationWebP(3, 3, 0, [4]byte{},
			webpFixtureFrame{rect: rect, chunks: webpStillChunk("VP8 ", webpBlack3x3)},
			webpFixtureFrame{rect: rect, chunks: webpStillChunk("VP8 ", webpWhite3x3)},
			webpFixtureFrame{rect: rect, chunks: append(webpStillChunk("ALPH", webpColorAlpha3x3), webpStillChunk("VP8 ", webpColor3x3)...)},
		)
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png")
		Expect(err).NotTo(HaveOccurred())
		sequence := animationasset.Resolve(animation)
		for i, level := range []byte{0, 255} {
			frame, _ := sequence.Frame(i)
			root, _ := imageasset.Resolve(frame)
			Expect(root.RGBA).To(Equal(bytes.Repeat([]byte{level, level, level, 255}, 9)), "frame %d", i)
		}

		// These RGB values come from Pillow's alpha_composite over white
		// using the decoded libwebp color (28, 165, 232) as the foreground.
		white, solid := [3]byte{255, 255, 255}, [3]byte{28, 165, 232}
		half, quarter := [3]byte{141, 210, 243}, [3]byte{198, 232, 249}
		want := [][3]byte{half, white, solid, quarter, half, solid, white, solid, quarter}
		frame, _ := sequence.Frame(2)
		root, _ := imageasset.Resolve(frame)
		Expect(root.RGBA).To(HaveLen(4 * len(want)))
		for i, channels := range want {
			for j, channel := range channels {
				// The compositor's 8-bit rounding may differ by one level.
				Expect(int(root.RGBA[4*i+j])).To(BeNumerically("~", int(channel), 1), "pixel %d channel %d", i, j)
			}
			Expect(root.RGBA[4*i+3]).To(Equal(byte(255)), "pixel %d alpha", i)
		}
	})

	It("enforces inclusive file and aggregate frame limits and never falls back to a still WebP", func() {
		red := webpFixtureFrame{rect: image.Rect(0, 0, 2, 2), chunks: webpStillChunk("VP8L", webpRed)}
		data := animationWebP(2, 2, math.MaxUint16, [4]byte{}, red, red)
		animation, err := LoadAnimationFS(animationFiles(data), "asset.png", AnimationLimits{
			MaxEncodedBytes: int64(len(data)), MaxDecodedBytes: 32, MaxFrames: 2,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(animationasset.Resolve(animation).TotalPlays()).To(Equal(uint64(math.MaxUint16)))

		for _, tc := range []struct {
			data   []byte
			limits AnimationLimits
			want   string
		}{
			{data, AnimationLimits{MaxEncodedBytes: int64(len(data) - 1)}, "encoded byte limit"},
			{data, AnimationLimits{MaxDecodedBytes: 31}, "full-canvas frames exceed"},
			{data, AnimationLimits{MaxFrames: 1}, "1-frame limit"},
			{data, AnimationLimits{MinFrameDuration: math.MaxInt64}, "pass duration overflows"},
			{data[:len(data)-1], AnimationLimits{}, "invalid RIFF WebP length"},
			{webpFixtureRIFF(red.chunks), AnimationLimits{}, "expected a 10-byte VP8X"},
		} {
			animation, err := LoadAnimationFS(animationFiles(tc.data), "asset.png", tc.limits)
			Expect(err).To(MatchError(ContainSubstring(tc.want)))
			Expect(animation).To(BeZero())
		}
	})
})

// The VP8(L) payloads were generated with Pillow/libwebp from solid RGBA
// pixels at quality 100, selecting lossless for red, green and transparent.
// The compressed alpha is a lossless 2x2 solid (0, 80, 0, 255) VP8L payload
// without the five-byte dimensions header, prefixed with compression method 1.
const (
	webpRed             = "2f014000000710fd8ffe0722a2ff01" // Opaque 2x2 red.
	webpHalfGreen       = "2f0000001007d0ff88020622a2ff01" // 1x1 green, alpha 128.
	webpClear           = "2f00000010071011118888fe07"     // Transparent 1x1.
	webpWhite           = "3001009d012a0200020000000025a400037000feffdedcf00000"
	webpCompressedAlpha = "010750a888fe0722a2ff01"

	// Pillow 13.0.0/libwebp 1.6.0 at quality 100, with exact=True for
	// 3x3 RGBA input (28, 165, 233) and the nine alpha values below.
	webpBlack3x3      = "3001009d012a0300030000000025a400037000feffdf6ed40000"
	webpWhite3x3      = "3001009d012a0300030000000025a400037000feffdedcf00000"
	webpColor3x3      = "5002009d012a0300030000000025a00274ba01f801fa01fc000c3c009bfff73dc52baa37ffee7bbfff4790e3584b07ffd1bb0000"
	webpColorAlpha3x3 = "008000ff4080ff00ff40"
)

type webpFixtureFrame struct {
	rect   image.Rectangle
	delay  int
	flags  byte
	chunks []byte
}

func animationWebP(width, height int, loops uint16, bgra [4]byte, frames ...webpFixtureFrame) []byte {
	vp8x := []byte{0x12, 0, 0, 0}
	vp8x = appendWebp24(vp8x, width-1)
	vp8x = appendWebp24(vp8x, height-1)
	data := webpFixtureChunk("VP8X", vp8x)
	data = append(data, webpFixtureChunk("ANIM", binary.LittleEndian.AppendUint16(bgra[:], loops))...)
	for _, f := range frames {
		var payload []byte
		for _, n := range []int{f.rect.Min.X / 2, f.rect.Min.Y / 2, f.rect.Dx() - 1, f.rect.Dy() - 1, f.delay} {
			payload = appendWebp24(payload, n)
		}
		payload = append(append(payload, f.flags), f.chunks...)
		data = append(data, webpFixtureChunk("ANMF", payload)...)
	}
	return webpFixtureRIFF(data)
}

func webpFixtureRIFF(chunks []byte) []byte {
	data := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(chunks)+4))
	return append(append(data, "WEBP"...), chunks...)
}

func webpStillChunk(tag, payload string) []byte {
	data, err := hex.DecodeString(payload)
	Expect(err).NotTo(HaveOccurred())
	return webpFixtureChunk(tag, data)
}

func webpFixtureChunk(tag string, payload []byte) []byte {
	chunk := binary.LittleEndian.AppendUint32([]byte(tag), uint32(len(payload)))
	chunk = append(chunk, payload...)
	if len(payload)%2 != 0 {
		chunk = append(chunk, 0)
	}
	return chunk
}

func appendWebp24(data []byte, n int) []byte { return append(data, byte(n), byte(n>>8), byte(n>>16)) }

func webpExpectedPixels(symbols string) []byte {
	// Libwebp decodes the lossy white fixture as RGB 255 before alpha.
	// The compositor stores premultiplied RGB.
	palette := map[rune][4]byte{
		'.': {0, 0, 0, 0},
		'B': {0, 0, 128, 128},
		'R': {255, 0, 0, 255},
		'M': {127, 128, 0, 255},
		'W': {255, 255, 255, 255},
		'H': {128, 128, 128, 128},
		'Q': {64, 64, 64, 64},
		'S': {80, 80, 80, 80},
	}
	data := make([]byte, 0, len(symbols)*4)
	for _, symbol := range symbols {
		p := palette[symbol]
		data = append(data, p[:]...)
	}
	return data
}
