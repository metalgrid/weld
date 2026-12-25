package textfit_test

import (
	"errors"
	"testing"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestTextFit(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Label fitting")
}

var _ = Describe("Label fitting", func() {
	DescribeTable("selects a drawable run without splitting UTF-8", func(text, font string, width float32, want string) {
		var fullCalls int
		measure := textfit.Measurer(func(run, fontID string, size float32) (ui.Size, error) {
			Expect(utf8.ValidString(run)).To(BeTrue())
			Expect(fontID).To(Equal(font))
			Expect(size).To(Equal(float32(17)))
			if run == text {
				fullCalls++
			}
			return ui.Size{Width: float32(10 * utf8.RuneCountInString(run)), Height: 21}, nil
		})

		got, m, err := measure.Fit(text, font, 17, width)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(want))
		if text == "" || width <= 0 {
			Expect(fullCalls).To(BeZero())
		} else {
			Expect(fullCalls).To(Equal(1))
		}
		if want == "" {
			Expect(m).To(BeZero())
		} else {
			Expect(m).To(Equal(ui.Size{Width: float32(10 * utf8.RuneCountInString(want)), Height: 21}))
		}
	},
		Entry("when the full label fits exactly", "é猫🙂", "", float32(30), "é猫🙂"),
		Entry("when the prefix includes two multibyte runes", "é猫🙂Z", "", float32(39.5), "é猫…"),
		Entry("when the prefix ends with ASCII spaces", "é  猫🙂", "", float32(40), "é…"),
		Entry("when the prefix ends with a nonbreaking space", "é\u00a0猫🙂", "", float32(30), "é\u00a0…"),
		Entry("when only the ellipsis fits", "猫🙂", "", float32(10), "…"),
		Entry("when even the ellipsis is too wide", "猫🙂", "", float32(9.5), ""),
		Entry("when a custom font fits", "猫🙂", "prism-icons", float32(20), "猫🙂"),
		Entry("when a custom font cannot be truncated", "猫🙂", "prism-icons", float32(19), ""),
		Entry("when the label is empty", "", "", float32(30), ""),
		Entry("when the available width is zero", "猫🙂", "", float32(0), ""),
	)

	It("does not remeasure a full run already measured during layout", func() {
		full := ui.Size{Width: 42, Height: 20}
		measure := textfit.Measurer(func(text, _ string, _ float32) (ui.Size, error) {
			Expect(text).NotTo(Equal("猫🙂ab"))
			return ui.Size{Width: float32(10 * utf8.RuneCountInString(text)), Height: 19}, nil
		})
		text, m, err := measure.FitMeasured("猫🙂ab", "", 17, 30, full)
		Expect(err).NotTo(HaveOccurred())
		Expect(text).To(Equal("猫🙂…"))
		Expect(m).To(Equal(ui.Size{Width: 30, Height: 19}))

		var unused textfit.Measurer
		text, m, err = unused.FitMeasured("猫🙂ab", "", 17, 42, full)
		Expect(err).NotTo(HaveOccurred())
		Expect(text).To(Equal("猫🙂ab"))
		Expect(m).To(Equal(full))
	})

	It("omits a full label whose measured width is zero", func() {
		var unused textfit.Measurer
		text, m, err := unused.FitMeasured("猫🙂", "", 17, 20, ui.Size{Height: 21})
		Expect(err).NotTo(HaveOccurred())
		Expect(text).To(BeEmpty())
		Expect(m).To(BeZero())
	})

	DescribeTable("returns measurement errors without a drawable result", func(failRun string) {
		cause := errors.New("test: cannot measure run")
		measure := textfit.Measurer(func(run, _ string, _ float32) (ui.Size, error) {
			if run == failRun {
				return ui.Size{}, cause
			}
			return ui.Size{Width: float32(10 * utf8.RuneCountInString(run)), Height: 21}, nil
		})
		text, m, err := measure.Fit("猫🙂Z", "", 17, 10)
		Expect(err).To(MatchError(cause))
		Expect(text).To(BeEmpty())
		Expect(m).To(BeZero())
	},
		Entry("from the full run", "猫🙂Z"),
		Entry("from a prefix probe", "猫🙂…"),
		Entry("from the final ellipsis", "…"),
	)

	It("does not allocate when the label already fits", func() {
		measure := textfit.Measurer(func(string, string, float32) (ui.Size, error) {
			return ui.Size{Width: 30, Height: 21}, nil
		})
		allocations := testing.AllocsPerRun(100, func() {
			_, _, _ = measure.Fit("猫🙂Z", "", 17, 30)
		})
		Expect(allocations).To(BeZero())
	})
})
