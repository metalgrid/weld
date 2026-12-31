package widget_test

import (
	"slices"
	"testing/fstest"
	"time"

	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Keyframe part paint", func() {
	const midpoint = 70 * time.Millisecond
	const complete = 120 * time.Millisecond
	limits := ui.Constraints{Max: ui.Size{Width: 160, Height: 100}}
	start := time.Unix(100, 0)

	load := func(control ui.Element, css string) func(time.Duration) ui.Size {
		ginkgo.GinkgoHelper()
		files := fstest.MapFS{"base": {Data: []byte(css)}, "light": {}, "dark": {}}
		_, err := widget.LoadThemeFS(files, "base", "light", "dark", control)
		Expect(err).NotTo(HaveOccurred())
		frame := new(motion.Frame)
		layout := new(ui.LayoutContext)
		motion.Bind(layout, frame)
		return func(offset time.Duration) ui.Size {
			ginkgo.GinkgoHelper()
			frame.Begin(start.Add(offset), false)
			size, err := control.Layout(layout, limits)
			Expect(err).NotTo(HaveOccurred())
			frame.Commit()
			return size
		}
	}

	ginkgo.DescribeTable("keeps unrelated Slider paint while rounding its thumb",
		func(rangeCSS string, radius float32, gradient bool, rangeMatcher OmegaMatcher) {
			const thumbAnimation = `
				@keyframes round { from { border-radius: 0px } to { border-radius: 8px } }
				slider::part(thumb) { animation: round 100ms linear 20ms }
			`
			style := widget.DefaultStyle()
			style.BorderRadius = radius
			if gradient {
				style.Gradient = new(ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor})
			}
			state := widget.NewSliderState()
			state.SetValue(50)
			slider := widget.NewSlider("level", state, 0, 100, 1, style, nil)
			layout := load(slider, thumbAnimation+rangeCSS)
			draw := func() []ui.PaintCommand {
				paint := ui.NewPaintContext(ui.Point{})
				slider.Paint(paint)
				return paint.Commands()
			}
			size := layout(0)
			before := draw()
			Expect(before).To(rangeMatcher)
			// The thumb is painted last and has a different box from the track and range.
			thumbRect := before[len(before)-1].Rect
			Expect(layout(midpoint)).To(Equal(size))
			active := draw()
			Expect(active[len(active)-1]).To(And(HaveField("Rect", thumbRect), HaveField("RoundedRect.Radius", float32(4))))
			unrelated := func(commands []ui.PaintCommand) []ui.PaintCommand {
				thumb := slices.IndexFunc(commands, func(cmd ui.PaintCommand) bool { return cmd.Rect == thumbRect })
				Expect(thumb).To(BeNumerically(">=", 0))
				return commands[:thumb]
			}
			Expect(unrelated(active)).To(Equal(unrelated(before)))
			Expect(layout(complete)).To(Equal(size))
			Expect(draw()).To(Equal(before))
		},
		ginkgo.Entry("square named range background", `slider::part(range) { background-color: #abc }`, float32(0), false,
			ContainElement(And(HaveField("Type", ui.PaintRect), HaveField("Color", ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255})))),
		ginkgo.Entry("transparent named range over a typed gradient", `slider::part(range) { background-color: transparent }`, float32(0), true,
			HaveLen(2)),
		ginkgo.Entry("typed gradient and radius", "", float32(5), true, HaveLen(6)),
	)

	ginkgo.It("rounds the named Slider range when the radius animation targets the range itself", func() {
		style := widget.DefaultStyle()
		style.BorderRadius = 0
		state := widget.NewSliderState()
		state.SetValue(50)
		slider := widget.NewSlider("level", state, 0, 100, 1, style, nil)
		layout := load(slider, `
			@keyframes round { from { border-radius: 0px } to { border-radius: 4px } }
			slider::part(range) { background-color: #abc; animation: round 100ms linear 20ms }
		`)
		draw := func() []ui.PaintCommand {
			paint := ui.NewPaintContext(ui.Point{})
			slider.Paint(paint)
			return paint.Commands()
		}
		size := layout(0)
		want := draw()
		Expect(want).To(HaveLen(3))
		want[1].Type = ui.PaintRoundedRect
		want[1].RoundedRect.Radius = 2
		Expect(layout(midpoint)).To(Equal(size))
		Expect(draw()).To(Equal(want))
	})

	ginkgo.It("lets an animated Slider thumb glow extend past the row but not past the inherited viewport", func() {
		style := widget.DefaultStyle()
		style.Margin = ui.Edges{Top: 2}
		state := widget.NewSliderState()
		state.SetValue(50)
		slider := widget.NewSlider("level", state, 0, 100, 1, style, nil)
		layout := load(slider, `
			@keyframes glow { from { background-color: #f00 } to { background-color: #00f } }
			slider::part(thumb-glow) { height: 10px; animation: glow 100ms linear infinite }
		`)
		draw := func(viewport ui.Rect) []ui.PaintCommand {
			root := ui.NewPaintContext(ui.Point{})
			root.SetClip(viewport)
			child := root.Child(ui.Point{X: 24, Y: 30})
			slider.Paint(child)
			return child.Commands()
		}
		size := layout(0)
		Expect(size).To(Equal(ui.Size{Width: 160, Height: 34}))
		Expect(layout(50 * time.Millisecond)).To(Equal(size))

		row := ui.Rect{X: 24, Y: 32, Width: 160, Height: 32}
		full := draw(ui.Rect{Width: 200, Height: 100})
		var glow ui.PaintCommand
		Expect(full).To(ContainElement(And(HaveField("Type", ui.PaintShadow),
			HaveField("Color", ui.Color{R: 128, B: 128, A: 255})), &glow))
		Expect(glow.Bounds()).To(Equal(ui.Rect{X: 86, Y: 30, Width: 36, Height: 36}))
		Expect(glow.RenderClip()).To(Equal(new(ui.Rect{X: 24, Y: 30, Width: 160, Height: 36})))

		// The entire row still fits, but the viewport cuts through the glow.
		edge := draw(ui.Rect{Y: 31, Width: 200, Height: 69})
		Expect(edge).To(HaveLen(3))
		Expect(edge).To(HaveEach(And(HaveField("Type", ui.PaintRect), HaveField("Clip", new(row)))))
		Expect(edge).To(Equal(slices.DeleteFunc(full, func(cmd ui.PaintCommand) bool { return cmd.Type == ui.PaintShadow })))
	})

	ginkgo.DescribeTable("omits an animated choice glow only when it crosses the inherited viewport",
		func(kind string, construct func(widget.Style) ui.Element) {
			style := widget.DefaultStyle()
			style.Margin = ui.Edges{Left: 3, Top: 2}
			choice := construct(style)
			layout := load(choice, `
				@keyframes glow { from { background-color: #f00 } to { background-color: #00f } }
				`+kind+`::part(glow) { height: 10px; animation: glow 100ms linear 20ms }
			`)
			draw := func(viewport ui.Rect) []ui.PaintCommand {
				root := ui.NewPaintContext(ui.Point{})
				root.SetClip(viewport)
				child := root.Child(ui.Point{X: 24, Y: 30})
				choice.Paint(child)
				return child.Commands()
			}
			full := ui.Rect{Width: 200, Height: 100}
			edge := ui.Rect{X: 30, Width: 170, Height: 100} // The indicator fits; its glow does not.
			shadow := HaveField("Type", ui.PaintShadow)
			size := layout(0)
			Expect(draw(full)).NotTo(ContainElement(shadow))
			Expect(layout(midpoint)).To(Equal(size))
			Expect(draw(full)).To(ContainElement(And(shadow, HaveField("Color", ui.Color{R: 128, B: 128, A: 255}))))
			Expect(draw(edge)).To(ContainElement(HaveField("Text", "Choice")))
			Expect(draw(edge)).NotTo(ContainElement(shadow))
			Expect(layout(complete)).To(Equal(size))
			Expect(draw(full)).NotTo(ContainElement(shadow))
		},
		ginkgo.Entry("checkbox", "checkbox", func(style widget.Style) ui.Element {
			return widget.NewCheckbox("choice", "Choice", widget.NewCheckboxState(), style, nil)
		}),
		ginkgo.Entry("radio", "radio", func(style widget.Style) ui.Element {
			return widget.NewRadio("choice", widget.NewRadioGroupState(), "Choice", style, nil)
		}),
	)
})
