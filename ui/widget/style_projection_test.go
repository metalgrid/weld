package widget

import (
	"math"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Compiled widget host projection", func() {
	var bindings *presentation.Bindings
	var defaults Style

	ginkgo.BeforeEach(func() {
		var err error
		bindings, err = presentation.NewSubjects([]presentation.SubjectSpec{{Key: "host", Type: "button"}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		defaults = DefaultStyle()
	})

	slotsFor := func(declarations string) presentation.Slots {
		Expect(bindings.Reload([]css.Source{{Name: "host.css", Text: "button {" + declarations + "}"}}, nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		binding, ok := frame.Lookup("host", 0)
		Expect(ok).To(BeTrue())
		return binding.Slots(presentation.Host)
	}

	ginkgo.It("overlays representable values, including transparent colors and zero lengths", func() {
		defaults.Margin = ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}
		defaults.BorderRadius = 9
		defaults.FontPath = "default-font"
		defaults.Background = &ui.NineTile{Path: "default-image"}
		defaults.Gradient = &ui.Gradient{From: defaults.BackgroundColor, To: defaults.SelectionColor}
		defaults.Shadow = &ui.Shadow{Blur: 2}
		got, err := defaults.withHostSlots(slotsFor(`
			color: transparent; background-color: #1238; selection-color: #456;
			font-size: 19px; gap: 0; indicator-size: 0; border-radius: 0;
			margin: 5px 6px 7px 8px; margin-right: 0; padding: 0;
		`))
		Expect(err).NotTo(HaveOccurred())
		want := defaults
		want.TextColor = ui.Color{}
		want.BackgroundColor = ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 0x88}
		want.SelectionColor = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
		want.FontSize = 19
		want.ItemGap, want.IndicatorSize, want.BorderRadius, want.Padding = 0, 0, 0, 0
		want.Margin = ui.Edges{Top: 5, Bottom: 7, Left: 8}
		Expect(got).To(Equal(want))
		got.Background.Path = "changed"
		got.Gradient.Direction = ui.GradientToRight
		got.Shadow.Blur = 10
		Expect(defaults.Background.Path).To(Equal("default-image"))
		Expect(defaults.Gradient.Direction).NotTo(Equal(got.Gradient.Direction))
		Expect(defaults.Shadow.Blur).To(Equal(float32(2)))
	})

	ginkgo.It("retains absent fields and permits a partial padding override matching defaults", func() {
		defaults.Margin = ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}
		want := defaults
		want.Margin.Left = 0
		Expect(defaults.withHostSlots(slotsFor(`padding-left: 8px; margin-left: 0;`))).To(Equal(want))
	})

	ginkgo.DescribeTable("rejects invalid effective styles", func(declarations, failure string) {
		Expect(defaults.withHostSlots(slotsFor(declarations))).Error().To(MatchError(ContainSubstring(failure)))
	},
		ginkgo.Entry("nonuniform shorthand padding", "padding: 0 1px", "nonuniform effective padding"),
		ginkgo.Entry("nonuniform padding after a default fills missing sides", "padding-left: 0", "nonuniform effective padding"),
		ginkgo.Entry("zero font size", "font-size: 0", "font size must be positive"),
		ginkgo.Entry("out-of-range radius", "border-radius: 65px", "invalid border radius"),
	)

	ginkgo.It("rejects nonfinite retained default dimensions", func() {
		defaults.FontSize = float32(math.NaN())
		Expect(defaults.withHostSlots(slotsFor(""))).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
	})
})
