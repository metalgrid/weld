package animationasset

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"
	"time"

	"github.com/metalgrid/weld/internal/imageasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("WebP preflight", func() {
	// These streams have valid 1x1 headers but intentionally lack coded
	// pixels. Any preflight rejection must precede the pixel decoder.
	lossless := webpTestChunk("VP8L", []byte{0x2f, 0, 0, 0, 0})
	lossy := webpTestChunk("VP8 ", []byte{0x10, 0, 0, 0x9d, 1, 0x2a, 1, 0, 1, 0})
	alpha := webpTestChunk("ALPH", []byte{0, 255})
	extended := webpTestChunk("VP8X", []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	anim := webpTestChunk("ANIM", make([]byte, 6))
	validFrame := webpTestANMF(lossless)
	limits := Limits{MaxDecodedBytes: 32, MaxFrames: 4, MinFrameDuration: time.Millisecond}

	It("bounds the canvas, every encoded image and the frame aggregate before decoding pixels", func() {
		decode := decoder[imageasset.View]{limits: limits, wrap: func(v imageasset.View) imageasset.View { return v }}
		a, err := decode.decodeWebP(webpTestRIFF(extended, anim, validFrame))
		Expect(err).To(MatchError(ContainSubstring("decode WebP frame 1")))
		Expect(a).To(BeZero())

		wideCanvas := bytes.Clone(extended)
		wideCanvas[12] = 8 // 9x1 = 36 bytes.
		_, err = decode.decodeWebP(webpTestRIFF(wideCanvas, anim, validFrame))
		Expect(err).To(MatchError(ContainSubstring("decoded byte limit")))

		hugeLossless := bytes.Clone(lossless)
		hugeLossless[9], hugeLossless[10], hugeLossless[11], hugeLossless[12] = 0xff, 0xff, 0xff, 0x0f
		hugeLossy := bytes.Clone(lossy)
		hugeLossy[14], hugeLossy[15], hugeLossy[16], hugeLossy[17] = 0xff, 0x3f, 0xff, 0x3f
		for _, tooLarge := range [][]byte{
			webpTestANMF(hugeLossless), webpTestANMF(hugeLossy), webpTestANMF(alpha, hugeLossy),
		} {
			a, err := decode.decodeWebP(webpTestRIFF(extended, anim, validFrame, tooLarge))
			Expect(err).To(MatchError(ContainSubstring("frame 2: encoded dimensions")))
			Expect(a).To(BeZero())
		}

		wideCanvas[12] = 4 // 5x1 = 20 bytes, individually valid.
		_, err = decode.decodeWebP(webpTestRIFF(wideCanvas, anim, validFrame, validFrame))
		Expect(err).To(MatchError(ContainSubstring("full-canvas frames exceed")))
		_, err = decode.decodeWebP(webpTestRIFF(extended, anim, bytes.Repeat(validFrame, 5)))
		Expect(err).To(MatchError(ContainSubstring("4-frame limit")))
	})

	It("checks the format canvas bound in addition to the configured limits", func() {
		huge := webpTestChunk("VP8X", []byte{2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
		_, err := (Limits{MaxDecodedBytes: math.MaxInt64, MaxFrames: 1}).preflightWebP(webpTestRIFF(huge, anim, validFrame))
		Expect(err).To(MatchError(ContainSubstring("canvas dimensions exceed the format limit")))
	})

	It("rejects malformed, unordered and truncated container or frame chunks", func() {
		still := bytes.Clone(extended)
		still[8] = 0
		offset := bytes.Clone(validFrame)
		offset[8] = 1 // X=2, outside a one-pixel canvas.
		badPadding := bytes.Clone(lossless)
		badPadding[len(badPadding)-1] = 1
		badLength := bytes.Clone(lossless)
		binary.LittleEndian.PutUint32(badLength[4:], math.MaxUint32)
		interFrame := bytes.Clone(lossy)
		interFrame[8] |= 1
		for _, tc := range []struct {
			chunks [][]byte
			want   string
		}{
			{[][]byte{still, anim, validFrame}, "does not declare animation"},
			{[][]byte{extended}, "missing ANIM"},
			{[][]byte{extended, anim}, "no frames"},
			{[][]byte{extended, extended, anim, validFrame}, "unexpected top-level"},
			{[][]byte{extended, anim, anim, validFrame}, "one 6-byte ANIM"},
			{[][]byte{extended, validFrame, anim}, "ANMF frame before ANIM"},
			{[][]byte{extended, anim, lossless}, "unexpected top-level"},
			{[][]byte{extended, anim, offset}, "frame bounds"},
			{[][]byte{extended, anim, webpTestChunk("ANMF", make([]byte, 15))}, "unexpected EOF"},
			{[][]byte{extended, anim, webpTestANMF()}, "missing WebP frame bitstream"},
			{[][]byte{extended, anim, webpTestANMF(lossless, lossy)}, "multiple WebP bitstreams"},
			{[][]byte{extended, anim, webpTestANMF(interFrame)}, "expected a VP8 key frame"},
			{[][]byte{extended, anim, webpTestANMF(alpha, alpha, lossy)}, "duplicate or misplaced ALPH"},
			{[][]byte{extended, anim, webpTestANMF(lossy, alpha)}, "duplicate or misplaced ALPH"},
			{[][]byte{extended, anim, webpTestANMF(alpha, lossless)}, "ALPH requires a lossy VP8"},
			{[][]byte{extended, anim, webpTestANMF(webpTestChunk("ALPH", []byte{0}), lossy)}, "invalid ALPH"},
			{[][]byte{extended, anim, webpTestANMF(webpTestChunk("ALPH", []byte{0, 255, 255}), lossy)}, "invalid ALPH"},
			{[][]byte{extended, anim, webpTestANMF(webpTestChunk("ALPH", []byte{2, 255}), lossy)}, "invalid ALPH"},
			{[][]byte{extended, anim, webpTestANMF(badPadding)}, "nonzero RIFF chunk padding"},
			{[][]byte{extended, anim, webpTestANMF(badLength)}, "unexpected EOF"},
		} {
			_, err := limits.preflightWebP(webpTestRIFF(tc.chunks...))
			Expect(err).To(MatchError(ContainSubstring(tc.want)))
		}

		data := webpTestRIFF(extended, anim, validFrame)
		for i := range len(data) {
			_, err := limits.preflightWebP(data[:i])
			Expect(err).To(HaveOccurred(), "prefix of length %d", i)
		}
		_, err := limits.preflightWebP(append(bytes.Clone(data), 0))
		Expect(err).To(MatchError(ContainSubstring("RIFF WebP length")))
	})

	It("ignores bounded ancillary chunks and reserved fields without changing the frame geometry", func() {
		header := bytes.Clone(extended)
		header[8] |= 0xc1
		header[9] = 0xff
		frame := webpTestANMF(lossless, webpTestChunk("zZZz", []byte{1}))
		frame[23] = 0xfc
		a, err := limits.preflightWebP(webpTestRIFF(header, anim, frame, webpTestChunk("XMP ", []byte{1, 2})))
		Expect(err).NotTo(HaveOccurred())
		Expect(a.size).To(Equal(image.Pt(1, 1)))
		Expect(a.frames).To(HaveLen(1))
		Expect(a.frames[0].bounds).To(Equal(image.Rect(0, 0, 1, 1)))
	})
})

func webpTestANMF(chunks ...[]byte) []byte {
	return webpTestChunk("ANMF", append(make([]byte, 16), bytes.Join(chunks, nil)...))
}

func webpTestRIFF(chunks ...[]byte) []byte {
	return webpTestChunk("RIFF", append([]byte("WEBP"), bytes.Join(chunks, nil)...))
}

func webpTestChunk(tag string, payload []byte) []byte {
	chunk := binary.LittleEndian.AppendUint32([]byte(tag), uint32(len(payload)))
	chunk = append(chunk, payload...)
	if len(payload)%2 != 0 {
		chunk = append(chunk, 0)
	}
	return chunk
}
