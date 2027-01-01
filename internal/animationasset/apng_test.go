package animationasset

import (
	"encoding/binary"
	"hash/crc32"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func apngTestChunk(kind string, data []byte) []byte {
	b := make([]byte, 12+len(data))
	binary.BigEndian.PutUint32(b, uint32(len(data)))
	copy(b[4:], kind)
	copy(b[8:], data)
	binary.BigEndian.PutUint32(b[8+len(data):], crc32.ChecksumIEEE(b[4:8+len(data)]))
	return b
}

var _ = Describe("APNG transparency", func() {
	It("accepts exact sample boundaries and rejects out-of-range channels", func() {
		for _, depth := range []byte{1, 2, 4, 8, 16} {
			header := make([]byte, 13)
			header[8] = depth
			maxSample := uint16((uint32(1) << depth) - 1)
			sample := make([]byte, 2)
			binary.BigEndian.PutUint16(sample, maxSample)
			a := apng{header: header}
			Expect(a.validTransparency(sample)).To(BeTrue())
			if depth < 16 {
				binary.BigEndian.PutUint16(sample, maxSample+1)
				Expect(a.validTransparency(sample)).To(BeFalse())
			}
		}
		for _, depth := range []byte{8, 16} {
			header := make([]byte, 13)
			header[8], header[9] = depth, 2
			a := apng{header: header}
			sample := make([]byte, 6)
			maxSample := uint16((uint32(1) << depth) - 1)
			for i := 0; i < 6; i += 2 {
				binary.BigEndian.PutUint16(sample[i:], maxSample)
			}
			Expect(a.validTransparency(sample)).To(BeTrue())
			if depth == 8 {
				for i := 0; i < 6; i += 2 {
					sample[i] = 1
					Expect(a.validTransparency(sample)).To(BeFalse())
					sample[i] = 0
				}
			}
		}
	})
	It("rejects samples outside the declared bit depth before decoding", func() {
		for _, tc := range []struct {
			depth, color byte
			sample       []byte
		}{
			{1, 0, []byte{0, 2}}, {2, 0, []byte{0, 4}}, {4, 0, []byte{0, 16}}, {8, 0, []byte{1, 0}},
			{8, 2, []byte{0, 0, 1, 0, 0, 0}},
		} {
			header := make([]byte, 13)
			binary.BigEndian.PutUint32(header, 1)
			binary.BigEndian.PutUint32(header[4:], 1)
			header[8], header[9] = tc.depth, tc.color
			data := append([]byte(apngSignature), apngTestChunk("IHDR", header)...)
			data = append(data, apngTestChunk("tRNS", tc.sample)...)
			_, err := (Limits{MaxDecodedBytes: 64, MaxFrames: 1}).preflightAPNG(data)
			Expect(err).To(MatchError(ContainSubstring("tRNS")))
		}
	})
})
