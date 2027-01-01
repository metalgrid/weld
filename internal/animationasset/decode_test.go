package animationasset

import (
	"image"
	"math"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestAnimationAsset(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Animation Asset Suite")
}

var _ = Describe("Decode budgets", func() {
	It("rejects dimensions whose RGBA allocation overflows without multiplying them", func() {
		limits := Limits{MaxDecodedBytes: math.MaxInt64}
		_, err := limits.canvasBytes(image.Pt(math.MaxInt, math.MaxInt))
		Expect(err).To(MatchError(ContainSubstring("decoded byte limit")))
	})

	It("rejects an overflowing frame aggregate without multiplying it", func() {
		limits := Limits{MaxDecodedBytes: math.MaxInt64, MaxFrames: 3}
		const canvasBytes = 1 << 62
		Expect(limits.checkFrames(canvasBytes, 1)).To(Succeed())
		Expect(limits.checkFrames(canvasBytes, 3)).To(MatchError(ContainSubstring("full-canvas frames exceed")))
	})
})
