package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Slider", func() {
	var route func(*ui.Router, ui.Event) bool

	ginkgo.BeforeEach(func() {
		route = func(router *ui.Router, event ui.Event) bool {
			handled, err := router.Route(event)
			Expect(err).NotTo(HaveOccurred())
			return handled
		}
	})

	ginkgo.DescribeTable("rejects an invalid range or step",
		func(min, max, step float32, message string) {
			slider := NewSlider(ui.ID("slider"), NewSliderState(), min, max, step, DefaultStyle(), nil)
			_, err := slider.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		ginkgo.Entry("NaN minimum", float32(math.NaN()), float32(10), float32(1), "minimum must be finite"),
		ginkgo.Entry("infinite maximum", float32(0), float32(math.Inf(1)), float32(1), "maximum must be finite"),
		ginkgo.Entry("NaN step", float32(0), float32(10), float32(math.NaN()), "step must be positive and finite"),
		ginkgo.Entry("infinite step", float32(0), float32(10), float32(math.Inf(1)), "step must be positive and finite"),
		ginkgo.Entry("reversed range", float32(10), float32(0), float32(1), "minimum must be less than maximum"),
		ginkgo.Entry("empty range", float32(1), float32(1), float32(1), "minimum must be less than maximum"),
		ginkgo.Entry("zero step", float32(0), float32(10), float32(0), "step must be positive and finite"),
		ginkgo.Entry("negative step", float32(0), float32(10), float32(-1), "step must be positive and finite"),
	)

	ginkgo.It("requires external state", func() {
		slider := NewSlider(ui.ID("slider"), nil, 0, 10, 1, DefaultStyle(), nil)
		_, err := slider.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).To(MatchError(ContainSubstring("slider state is required")))
	})

	ginkgo.DescribeTable("keeps plain Slider geometry and clips paint in tight cells",
		func(mode string) {
			style := DefaultStyle()
			state := NewSliderState()
			slider := NewSlider("slider", state, 0, 10, 1, style, nil)
			trackColor, thumbColor := style.BackgroundColor, style.SelectionColor
			switch mode {
			case "resolved":
				// The attached CSS would otherwise select the surface path.
				paths := newFileThemePaths(`slider { width: 20px; }`, "", "")
				_, err := paths.load(slider)
				Expect(err).NotTo(HaveOccurred())
				Expect(slider.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 32}})).Error().NotTo(HaveOccurred())
			case "named":
				paths := newFileThemePaths(`
					slider::part(track) { background-color: #123; }
					slider::part(thumb) { background-color: #456; }
				`, "", "")
				_, err := paths.load(slider)
				Expect(err).NotTo(HaveOccurred())
				trackColor = ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
				thumbColor = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
			}
			layout := func(size ui.Size) {
				constraints := ui.Constraints{Max: size}
				if mode == "resolved" {
					Expect(slider.LayoutResolved(nil, constraints, style)).To(Equal(size))
				} else {
					Expect(slider.Layout(nil, constraints)).To(Equal(size))
				}
			}
			var router ui.Router
			Expect(router.Register(slider)).To(Succeed())

			layout(ui.Size{Width: 16, Height: 32})
			state.SetValue(5)
			clip := new(ui.Rect{Width: 16, Height: 32})
			Expect(hostPaintCommands(slider)).To(Equal([]ui.PaintCommand{
				{Rect: ui.Rect{X: 16, Y: 14, Height: 4}, Color: trackColor, Clip: clip},
				{Rect: ui.Rect{X: 8, Y: 8, Width: 16, Height: 16}, Color: thumbColor, Clip: clip},
			}))
			Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: slider.ID(), Pointer: ui.Point{X: 12, Y: 16}})).To(BeTrue())
			Expect(router.Focused()).To(Equal(slider.ID()))
			Expect(state.Value()).To(Equal(float32(0)))
			router.CancelPointer()

			layout(ui.Size{Width: 40, Height: 2})
			for _, move := range []struct {
				kind    ui.EventType
				x, want float32
			}{{ui.EventPointerDown, 16, 0}, {ui.EventPointerMove, 20, 5}} {
				Expect(route(&router, ui.Event{Type: move.kind, Target: slider.ID(), Pointer: ui.Point{X: move.x, Y: 1}})).To(BeTrue())
				Expect(state.Value()).To(Equal(move.want))
			}
			clip = new(ui.Rect{Width: 40, Height: 2})
			Expect(hostPaintCommands(slider)).To(Equal([]ui.PaintCommand{
				{Rect: ui.Rect{X: 16, Y: -1, Width: 8, Height: 4}, Color: trackColor, Clip: clip},
				{Rect: ui.Rect{X: 16, Y: -1, Width: 4, Height: 4}, Color: style.SelectionColor, Clip: clip},
				{Rect: ui.Rect{X: 12, Y: -7, Width: 16, Height: 16}, Color: thumbColor, Clip: clip},
			}))
			Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: slider.ID(), Pointer: ui.Point{X: 24, Y: 1}})).To(BeTrue())
			Expect(state.Value()).To(Equal(float32(10)))
		},
		ginkgo.Entry("unattached", "unattached"),
		ginkgo.Entry("with background-only named parts", "named"),
		ginkgo.Entry("using LayoutResolved after CSS layout", "resolved"),
	)

	ginkgo.It("uses the latest resolved track for painting and a routed drag", func() {
		defaults := DefaultStyle()
		state := NewSliderState()
		var changes []float32
		slider := NewSlider("slider", state, 0, 10, 1, defaults, func(value float32) {
			changes = append(changes, value)
		})
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		style := defaults
		style.Padding = 10
		style.IndicatorSize = 20
		style.Margin = ui.Edges{Left: 12, Right: 8, Top: 3}
		Expect(slider.LayoutResolved(nil, constraints, style)).To(Equal(ui.Size{Width: 180, Height: 43}))

		router := ui.Router{}
		Expect(router.Register(slider)).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: slider.ID(), Pointer: ui.Point{X: 56, Y: 22}})).To(BeTrue())
		Expect(router.Focused()).To(Equal(slider.ID()))
		Expect(state.Value()).To(Equal(float32(2)))

		style.Padding = 5
		style.IndicatorSize = 40
		style.Margin = ui.Edges{Left: 30, Top: 7}
		style.SelectionColor = ui.Color{R: 220, A: 255}
		Expect(slider.LayoutResolved(nil, constraints, style)).To(Equal(ui.Size{Width: 200, Height: 57}))
		Expect(route(&router, ui.Event{Type: ui.EventPointerMove, Target: slider.ID(), Pointer: ui.Point{X: 151, Y: 32}})).To(BeTrue())
		Expect(state.Value()).To(Equal(float32(8)))
		paint := ui.NewPaintContext(ui.Point{})
		slider.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(3))
		Expect(paint.Commands()[0].Rect).To(Equal(ui.Rect{X: 55, Y: 30, Width: 120, Height: 4}))
		Expect(paint.Commands()[1].Rect.Width).To(Equal(float32(96)))
		Expect(paint.Commands()[2].Rect).To(Equal(ui.Rect{X: 131, Y: 12, Width: 40, Height: 40}))
		Expect(paint.Commands()[2].Color).To(Equal(style.SelectionColor))

		router.CancelPointer()
		Expect(slider.StateMetadata().Active).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventPointerMove, Target: slider.ID(), Pointer: ui.Point{X: 175, Y: 32}})).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: slider.ID(), Pointer: ui.Point{X: 175, Y: 32}})).To(BeFalse())
		Expect(changes).To(Equal([]float32{2, 8}))
		Expect(slider.Layout(nil, constraints)).To(Equal(ui.Size{Width: 160, Height: 32}))
		Expect(state.Value()).To(Equal(float32(8)))
	})

	ginkgo.It("paints optional file theme parts without changing slider hits or drag endpoints", func() {
		style := DefaultStyle()
		style.Padding, style.IndicatorSize = 5, 10
		state := NewSliderState()
		var changes []float32
		slider := NewSlider("volume", state, 0, 4, 1, style, func(value float32) {
			changes = append(changes, value)
		})
		panel := ui.NewColumn("panel", slider)
		constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 100}}
		paths := newFileThemePaths(`
			slider#volume:hover:focus:active { selection-color: #fed; }
		`, `
			slider#volume::part(track) { background-color: #123; }
			slider#volume::part(range) { background-color: #456; padding: 80px; }
			slider#volume::part(thumb) { background-color: #789; }
			slider#volume:hover:focus:active::part(thumb) { background-color: #abc; }
		`, `
			slider#volume::part(track) { background-color: transparent; }
			slider#volume::part(range) { color: #fff; }
		`)
		theme, err := paths.load(slider)
		Expect(err).NotTo(HaveOccurred())
		size := ui.Size{Width: 160, Height: 20}
		Expect(panel.Layout(nil, constraints)).To(Equal(size))
		clip := new(ui.Rect{Width: 160, Height: 20})
		track := ui.PaintCommand{
			Rect:  ui.Rect{X: 10, Y: 8, Width: 140, Height: 4},
			Color: ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}, Clip: clip,
		}
		fill := track
		fill.Color = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
		thumb := ui.PaintCommand{
			Rect:  ui.Rect{X: 5, Y: 5, Width: 10, Height: 10},
			Color: ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}, Clip: clip,
		}
		Expect(hostPaintCommands(slider)).To(Equal([]ui.PaintCommand{track, thumb}))

		var router ui.Router
		Expect(router.Register(panel)).To(Succeed())
		Expect(router.Register(slider)).To(Succeed())
		point := ui.Point{X: 45, Y: 10}
		route(&router, ui.Event{Type: ui.EventPointerMove, Target: panel.ID(), Pointer: point})
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: panel.ID(), Pointer: point})).To(BeTrue())
		Expect(router.Focused()).To(Equal(slider.ID()))
		Expect(panel.Layout(nil, constraints)).To(Equal(size))
		fill.Rect.Width = 35
		thumb.Rect.X = 40
		thumb.Color = ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}
		active := []ui.PaintCommand{track, fill, thumb}
		Expect(hostPaintCommands(slider)).To(Equal(active))

		writeThemeCSS(paths.light, `slider { indicator-size: bogus; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("indicator-size")))
		Expect(panel.Layout(nil, constraints)).To(Equal(size))
		Expect(hostPaintCommands(slider)).To(Equal(active))
		Expect(theme.SetDark(true)).To(Succeed())
		badStyle := style
		badStyle.IndicatorSize = -1
		Expect(slider.LayoutResolved(nil, constraints, badStyle)).Error().To(HaveOccurred())
		Expect(hostPaintCommands(slider)).To(Equal(active))
		Expect(panel.Layout(nil, constraints)).To(Equal(size))
		fill.Color = ui.Color{R: 0xff, G: 0xee, B: 0xdd, A: 255}
		thumb.Color = fill.Color
		Expect(hostPaintCommands(slider)).To(Equal([]ui.PaintCommand{fill, thumb}))

		Expect(route(&router, ui.Event{Type: ui.EventPointerMove, Target: panel.ID(), Pointer: ui.Point{X: 80, Y: 10}})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: panel.ID(), Pointer: ui.Point{X: 155, Y: 10}})).To(BeTrue())
		Expect(changes).To(Equal([]float32{1, 2, 4}))
		fill.Rect.Width = track.Rect.Width
		thumb.Rect.X = 145
		Expect(hostPaintCommands(slider)).To(Equal([]ui.PaintCommand{fill, thumb}))

		Expect(slider.LayoutResolved(nil, constraints, style)).To(Equal(size))
		track.Color, fill.Color, thumb.Color = style.BackgroundColor, style.SelectionColor, style.SelectionColor
		Expect(hostPaintCommands(slider)).To(Equal([]ui.PaintCommand{track, fill, thumb}))
	})

	ginkgo.It("validates the state, range, and dimensions of resolved sliders", func() {
		style := DefaultStyle()
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		missingState := NewSlider("missing-state", nil, 0, 10, 1, style, nil)
		Expect(missingState.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("slider state is required")))
		badRange := NewSlider("bad-range", NewSliderState(), 10, 0, 0, style, nil)
		Expect(badRange.LayoutResolved(nil, constraints, style)).Error().To(MatchError(And(
			ContainSubstring("minimum must be less than maximum"),
			ContainSubstring("step must be positive and finite"),
		)))
		slider := NewSlider("slider", NewSliderState(), 0, 10, 1, style, nil)
		style.IndicatorSize = float32(math.NaN())
		Expect(slider.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
	})

	ginkgo.It("supports arrows, Home, and End with change callbacks", func() {
		state := NewSliderState()
		state.SetValue(4)
		var changes []float32
		slider := NewSlider(ui.ID("slider"), state, 0, 10, 2, DefaultStyle(), func(value float32) {
			changes = append(changes, value)
		})
		router := ui.Router{}
		Expect(router.Register(slider)).To(Succeed())

		for _, step := range []struct {
			key   ui.Key
			value float32
		}{
			{key: "ArrowRight", value: 6},
			{key: "ArrowUp", value: 8},
			{key: "ArrowLeft", value: 6},
			{key: "ArrowDown", value: 4},
			{key: "End", value: 10},
			{key: "Home", value: 0},
		} {
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: slider.ID(), Key: step.key})).To(BeTrue())
			Expect(state.Value()).To(Equal(step.value))
		}
		Expect(changes).To(Equal([]float32{6, 8, 6, 4, 10, 0}))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: slider.ID(), Key: "Enter"})).To(BeFalse())
	})

	ginkgo.It("drags, snaps to steps, clamps, and focuses the slider", func() {
		state := NewSliderState()
		var changes []float32
		slider := NewSlider(ui.ID("slider"), state, 0, 10, 3, DefaultStyle(), func(value float32) {
			changes = append(changes, value)
		})
		_, err := slider.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		router := ui.Router{}
		Expect(router.Register(slider)).To(Succeed())
		pointAt := func(fraction float32) ui.Point {
			return ui.Point{
				X: slider.track.X + slider.track.Width*fraction,
				Y: slider.track.Y + slider.track.Height/2,
			}
		}

		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: slider.ID(), Pointer: pointAt(0.25)})).To(BeTrue())
		Expect(router.Focused()).To(Equal(slider.ID()))
		Expect(state.Value()).To(Equal(float32(3)))
		Expect(route(&router, ui.Event{Type: ui.EventPointerMove, Target: slider.ID(), Pointer: pointAt(0.75)})).To(BeTrue())
		Expect(state.Value()).To(Equal(float32(9)))
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: slider.ID(), Pointer: pointAt(1.5)})).To(BeTrue())
		Expect(state.Value()).To(Equal(float32(10)))
		Expect(changes).To(Equal([]float32{3, 9, 10}))
		Expect(route(&router, ui.Event{Type: ui.EventPointerMove, Target: slider.ID(), Pointer: pointAt(0.5)})).To(BeFalse())
		Expect(state.Value()).To(Equal(float32(10)))
	})

	ginkgo.DescribeTable("ends a nested drag without moving the slider to the release point",
		func(endDrag func(*ui.Router, *ui.Container, *Slider)) {
			state := NewSliderState()
			var changes []float32
			slider := NewSlider("slider", state, 0, 10, 1, DefaultStyle(), func(value float32) {
				changes = append(changes, value)
			})
			panel := ui.NewColumn("panel", slider)
			_, err := panel.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
			Expect(err).NotTo(HaveOccurred())
			var router ui.Router
			Expect(router.Register(panel)).To(Succeed())
			Expect(router.Register(slider)).To(Succeed())
			pointAt := func(fraction float32) ui.Point {
				return ui.Point{X: slider.track.X + slider.track.Width*fraction, Y: slider.track.Y + 1}
			}

			Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: panel.ID(), Pointer: pointAt(0.2)})).To(BeTrue())
			Expect(slider.dragging).To(BeTrue())
			Expect(slider.StateMetadata().Active).To(BeTrue())
			endDrag(&router, panel, slider)
			Expect(slider.dragging).To(BeFalse())
			Expect(slider.StateMetadata().Active).To(BeFalse())
			Expect(route(&router, ui.Event{Type: ui.EventPointerMove, Target: panel.ID(), Pointer: pointAt(0.8)})).To(BeFalse())
			Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: slider.ID(), Pointer: pointAt(0.8)})).To(BeFalse())
			Expect(state.Value()).To(Equal(float32(2)))
			Expect(changes).To(Equal([]float32{2}))

			Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: panel.ID(), Pointer: pointAt(0.4)})).To(BeTrue())
			Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: slider.ID(), Pointer: pointAt(1.5)})).To(BeTrue())
			Expect(changes).To(Equal([]float32{2, 4, 10}))
		},
		ginkgo.Entry("explicit cancellation", func(router *ui.Router, _ *ui.Container, _ *Slider) {
			router.CancelPointer()
		}),
		ginkgo.Entry("slider disabled and enabled again", func(router *ui.Router, _ *ui.Container, slider *Slider) {
			Expect(router.SetDisabled(slider.ID(), true)).To(Succeed())
			Expect(router.SetDisabled(slider.ID(), false)).To(Succeed())
		}),
		ginkgo.Entry("ancestor disabled and enabled again", func(router *ui.Router, panel *ui.Container, _ *Slider) {
			Expect(router.SetDisabled(panel.ID(), true)).To(Succeed())
			Expect(router.SetDisabled(panel.ID(), false)).To(Succeed())
		}),
		ginkgo.Entry("release misses the hit-tested slider", func(router *ui.Router, panel *ui.Container, _ *Slider) {
			Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: panel.ID(), Pointer: ui.Point{X: 1000}})).To(BeFalse())
		}),
	)

	ginkgo.It("reaches exact bounds when the step does not divide the range", func() {
		state := NewSliderState()
		slider := NewSlider(ui.ID("slider"), state, 0, 10, 3, DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(slider)).To(Succeed())
		for _, step := range []struct {
			key   ui.Key
			value float32
		}{
			{key: "End", value: 10},
			{key: "ArrowLeft", value: 9},
			{key: "ArrowRight", value: 10},
			{key: "Home", value: 0},
			{key: "ArrowRight", value: 3},
		} {
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: slider.ID(), Key: step.key})).To(BeTrue())
			Expect(state.Value()).To(Equal(step.value))
		}
	})

	ginkgo.It("persists the external value when reconstructed", func() {
		state := NewSliderState()
		original := NewSlider(ui.ID("original"), state, 0, 10, 2, DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(original)).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: original.ID(), Key: "End"})).To(BeTrue())

		reconstructed := NewSlider(ui.ID("reconstructed"), state, 0, 10, 2, DefaultStyle(), nil)
		rebuiltRouter := ui.Router{}
		Expect(rebuiltRouter.Register(reconstructed)).To(Succeed())
		Expect(route(&rebuiltRouter, ui.Event{Type: ui.EventKeyDown, Target: reconstructed.ID(), Key: "ArrowLeft"})).To(BeTrue())
		Expect(state.Value()).To(Equal(float32(8)))
	})

	ginkgo.It("suppresses pointer and keyboard input while disabled", func() {
		state := NewSliderState()
		state.SetValue(5)
		var changes []float32
		slider := NewSlider(ui.ID("slider"), state, 0, 10, 1, DefaultStyle(), func(value float32) {
			changes = append(changes, value)
		})
		_, err := slider.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		router := ui.Router{}
		Expect(router.Register(slider)).To(Succeed())
		Expect(router.SetDisabled(slider.ID(), true)).To(Succeed())

		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: slider.ID(), Pointer: ui.Point{X: slider.track.X}})).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: slider.ID(), Key: "ArrowRight"})).To(BeFalse())
		Expect(state.Value()).To(Equal(float32(5)))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("paints the track and thumb at the external value", func() {
		state := NewSliderState()
		slider := NewSlider(ui.ID("slider"), state, 0, 10, 1, DefaultStyle(), nil)
		size, err := slider.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		minimumContext := ui.NewPaintContext(ui.Point{})
		slider.Paint(minimumContext)
		minimumCommands := minimumContext.Commands()
		Expect(minimumCommands).NotTo(BeEmpty())

		state.SetValue(10)
		maximumContext := ui.NewPaintContext(ui.Point{})
		slider.Paint(maximumContext)
		maximumCommands := maximumContext.Commands()
		Expect(maximumCommands).To(HaveLen(len(minimumCommands) + 1))
		Expect(maximumCommands[len(maximumCommands)-1].Rect.X).To(BeNumerically(">", minimumCommands[len(minimumCommands)-1].Rect.X))
		for _, command := range maximumCommands {
			Expect(command.Clip).NotTo(BeNil())
			Expect(command.Clip.Height).To(BeNumerically("<=", size.Height))
		}
	})
})
