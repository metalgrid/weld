package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Reference widget themes", func() {
	ginkgo.It("resolves new widgets in both themes on reused elements", func() {
		sliderState := NewSliderState()
		sliderState.SetValue(0.5)
		slider := NewSlider(ui.ID("slider"), sliderState, 0, 1, 0.25, DefaultStyle(), nil)
		switchState := NewSwitchState()
		switchState.SetChecked(true)
		switchControl := NewSwitch(ui.ID("switch"), "Enabled", switchState, DefaultStyle(), nil)
		progress := NewProgressBar(ui.ID("progress"), 0.5, DefaultStyle())
		table := NewDataTable(ui.ID("table"), []string{"Name"}, [][]string{{"Alpha"}}, DefaultStyle())
		controls := []ui.Element{slider, switchControl, progress, table}
		theme, err := newFileThemePaths("", testPrismLightCSS, testPrismDarkCSS).load(controls...)
		Expect(err).NotTo(HaveOccurred())
		constraints := ui.Constraints{Max: ui.Size{Width: 1000, Height: 1000}}

		for _, variant := range []struct {
			dark bool
			ink  ui.Color
		}{
			{false, ui.Color{R: 24, G: 32, B: 48, A: 255}},
			{true, ui.Color{R: 238, G: 242, B: 255, A: 255}},
			{false, ui.Color{R: 24, G: 32, B: 48, A: 255}},
		} {
			Expect(theme.SetDark(variant.dark)).To(Succeed())
			for _, element := range controls {
				Expect(element.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
				style, err := theme.HostStyle(element)
				Expect(err).NotTo(HaveOccurred())
				Expect(style.TextColor).To(Equal(variant.ink), "%s host ink (dark=%t)", element.ID(), variant.dark)
			}
		}

		Expect(sliderState.Value()).To(Equal(float32(0.5)))
		Expect(switchState.Checked()).To(BeTrue())
		Expect(progress.Value()).To(Equal(float32(0.5)))
		Expect(table.Rows()).To(Equal([][]string{{"Alpha"}}))
		Expect(slider.StyleMetadata().Type).To(Equal("slider"))
		Expect(switchControl.StyleMetadata().Type).To(Equal("switch"))
		Expect(progress.StyleMetadata().Type).To(Equal("progress-bar"))
		Expect(table.StyleMetadata().Type).To(Equal("data-table"))
	})
})
