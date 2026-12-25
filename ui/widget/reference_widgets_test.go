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
		state := NewThemeState()
		context := &ui.LayoutContext{}
		constraints := ui.Constraints{Max: ui.Size{Width: 1000, Height: 1000}}

		for _, theme := range []*Theme{PrismLightTheme(), PrismDarkTheme()} {
			Expect(state.SetTheme(theme)).To(Succeed())
			for _, element := range []ui.Element{slider, switchControl, progress, table} {
				_, err := element.Layout(state.LayoutContext(context), constraints)
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(context.StyleSheet).To(BeIdenticalTo(theme.Stylesheet))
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
