package animationasset

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"time"

	"github.com/metalgrid/weld/internal/imageasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GIF loop metadata", func() {
	It("normalizes both recognized application extensions", func() {
		img := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black, color.White})
		var encoded bytes.Buffer
		Expect(gif.EncodeAll(&encoded, &gif.GIF{Image: []*image.Paletted{img, img}, Delay: []int{1, 1}, LoopCount: 2})).To(Succeed())
		limits := Limits{MaxDecodedBytes: 64, MaxFrames: 2, MinFrameDuration: time.Millisecond}
		original := encoded.Bytes()
		marker := bytes.Index(original, []byte("NETSCAPE2.0"))
		Expect(marker).To(BeNumerically(">=", 0))
		for _, name := range []string{"NETSCAPE2.0", "ANIMEXTS1.0"} {
			for _, tc := range []struct {
				count uint16
				plays uint64
			}{{0, 0}, {1, 2}, {2, 3}, {65535, 65536}} {
				data := bytes.Clone(original)
				copy(data[marker:], name)
				binary.LittleEndian.PutUint16(data[marker+13:], tc.count)
				h, err := Decode(data, limits, func(v imageasset.View) imageasset.View { return v })
				Expect(err).NotTo(HaveOccurred())
				Expect(Resolve(h).TotalPlays()).To(Equal(tc.plays), name)
			}
			for _, bad := range []int{marker + 11, marker + 12} {
				data := bytes.Clone(original)
				copy(data[marker:], name)
				data[bad] = 2
				_, err := Decode(data, limits, func(v imageasset.View) imageasset.View { return v })
				Expect(err).To(MatchError(ContainSubstring("loop control")))
			}
		}
		absent := append(bytes.Clone(original[:marker-3]), original[marker+16:]...)
		h, err := Decode(absent, limits, func(v imageasset.View) imageasset.View { return v })
		Expect(err).NotTo(HaveOccurred())
		Expect(Resolve(h).TotalPlays()).To(Equal(uint64(1)))
	})
})
