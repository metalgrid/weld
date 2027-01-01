package ui

import (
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
	// The independently decoded lossy fixture has Y=235, Cb=Cr=128.
	// Go's YCbCr conversion gives gray 235; RGB below is premultiplied.
	palette := map[rune][4]byte{
		'.': {0, 0, 0, 0},
		'B': {0, 0, 128, 128},
		'R': {255, 0, 0, 255},
		'M': {127, 128, 0, 255},
		'W': {235, 235, 235, 255},
		'H': {118, 118, 118, 128},
		'Q': {59, 59, 59, 64},
		'S': {74, 74, 74, 80},
	}
	data := make([]byte, 0, len(symbols)*4)
	for _, symbol := range symbols {
		p := palette[symbol]
		data = append(data, p[:]...)
	}
	return data
}
