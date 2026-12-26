package sdl3_test

import (
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/testdata/runtimemeasure"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU layout text scale", func() {
	It("shares the drawable scale through the single-window measurement wrapper", func() {
		native, drawableQueries := sdl3.NewLayoutTextTestPlatform()
		p := runtimemeasure.New(native, runtimemeasure.ChildOptions{})
		Expect(sdl3.WithLayoutText(p, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
			// These sizes use the computed scale but fail before opening a native font.
			Expect(measure("one", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			Expect(shape("two", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			return nil
		})).To(Succeed())
		Expect(drawableQueries()).To(Equal(1))
	})
})
