package widget

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Typography controls", func() {
	type makePicker func(*SelectionState, Style, func()) resolvedTextWidget

	ginkgo.DescribeTable("restyles the live picker without losing selection or changing constructor defaults",
		func(makeControl makePicker) {
			defaults := DefaultStyle()
			state := NewSelectionState()
			changes := 0
			picker := makeControl(state, defaults, func() { changes++ })
			var measured []string
			measure := func(label, _ string, size float32) (ui.Size, error) {
				measured = append(measured, label)
				return ui.Size{Width: float32(len(label)) * size, Height: size}, nil
			}
			layout := &ui.LayoutContext{Measure: measure}
			constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
			style := defaults
			style.FontPath = "resolved-font"
			style.FontSize = 20
			style.TextColor = ui.Color{R: 220, A: 255}
			style.Padding = 3
			style.Margin = ui.Edges{Left: 5, Top: 2}
			Expect(picker.LayoutResolved(layout, constraints, style)).To(Equal(ui.Size{Width: 107, Height: 28}))
			Expect(measured).To(Equal([]string{"A", "Long"}))

			router := ui.Router{}
			Expect(router.Register(picker)).To(Succeed())
			state.Select(0)
			handled, err := router.Route(ui.Event{Type: ui.EventKeyDown, Target: picker.ID(), Key: "ArrowDown"})
			Expect(err).NotTo(HaveOccurred())
			Expect(handled).To(BeTrue())
			Expect(state.Selected()).To(Equal(1))
			Expect(changes).To(Equal(1))
			paint := ui.NewPaintContext(ui.Point{})
			picker.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(
				HaveField("Text", "Long"), HaveField("FontPath", style.FontPath),
				HaveField("FontSize", style.FontSize), HaveField("Color", style.TextColor),
				HaveField("Rect", ui.Rect{X: 8, Y: 5, Width: 80, Height: 20}),
			)))

			style.FontSize = 12
			Expect(picker.LayoutResolved(layout, constraints, style)).To(Equal(ui.Size{Width: 75, Height: 20}))
			paint = ui.NewPaintContext(ui.Point{})
			picker.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(
				HaveField("Text", "Long"), HaveField("FontSize", style.FontSize),
				HaveField("Rect", ui.Rect{X: 8, Y: 5, Width: 48, Height: 12}),
			)))
			Expect(state.Selected()).To(Equal(1))
			Expect(changes).To(Equal(1))

			Expect(picker.Layout(layout, constraints)).To(Equal(ui.Size{Width: 96, Height: 32}))
			paint = ui.NewPaintContext(ui.Point{})
			picker.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(
				HaveField("Text", "Long"), HaveField("FontSize", defaults.FontSize),
				HaveField("FontPath", defaults.FontPath), HaveField("Color", defaults.TextColor),
			)))

			failure := errors.New("test picker measurement failure")
			layout.Measure = func(string, string, float32) (ui.Size, error) { return ui.Size{}, failure }
			Expect(picker.LayoutResolved(layout, constraints, style)).Error().To(MatchError(failure))
			Expect(picker.LayoutResolved(layout, constraints, Style{})).Error().To(MatchError(ContainSubstring("font size must be positive")))
			missingState := makeControl(nil, defaults, func() {})
			Expect(missingState.LayoutResolved(layout, constraints, style)).Error().To(MatchError(ContainSubstring("selection state is required")))
		},
		ginkgo.Entry("font picker", makePicker(func(state *SelectionState, style Style, onChange func()) resolvedTextWidget {
			return NewFontPickerWithOptions("font", []FontOption{{Label: "A", Path: "a.ttf"}, {Label: "Long", Path: "b.ttf"}}, state, style, func(path string) {
				Expect(path).To(Equal("b.ttf"))
				onChange()
			})
		})),
		ginkgo.Entry("font size picker", makePicker(func(state *SelectionState, style Style, onChange func()) resolvedTextWidget {
			return NewFontSizePickerWithOptions("font-size", []FontSizeOption{{Label: "A", Value: 12}, {Label: "Long", Value: 16}}, state, style, func(size float32) {
				Expect(size).To(Equal(float32(16)))
				onChange()
			})
		})),
	)

	for _, path := range []string{"plain", "typed", "file"} {
		ginkgo.DescribeTable("keeps the caption out of the marker region using "+path+" layout",
			func(makeControl makePicker) {
				const caption = "Long caption"
				style := DefaultStyle()
				style.Padding = 3
				state := NewSelectionState()
				state.Select(1)
				picker := makeControl(state, style, nil)
				if path == "file" {
					_, err := newFileThemePaths(`font-picker, font-size-picker { padding: 3px; }`, "", "").load(picker)
					Expect(err).NotTo(HaveOccurred())
				}
				var measured []string
				layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
					measured = append(measured, text)
					return ui.Size{Width: float32(len(text)) * 5, Height: 16}, nil
				}}
				for _, tc := range []struct {
					name                  string
					maxWidth, width       float32
					markerX               float32
					parent                *ui.Rect
					hostClip, captionClip ui.Rect
				}{
					{"natural", 200, 82, 81, nil,
						ui.Rect{X: 10, Y: 20, Width: 82, Height: 22}, ui.Rect{X: 10, Y: 20, Width: 82, Height: 22}},
					{"caption fits exactly", 74, 74, 73, nil,
						ui.Rect{X: 10, Y: 20, Width: 74, Height: 22}, ui.Rect{X: 10, Y: 20, Width: 74, Height: 22}},
					{"parent clips the left", 40, 40, 39, new(ui.Rect{X: 8, Y: 2, Width: 80, Height: 17}),
						ui.Rect{X: 18, Y: 22, Width: 32, Height: 17}, ui.Rect{X: 18, Y: 22, Width: 21, Height: 17}},
					{"parent clips the right", 40, 40, 39, new(ui.Rect{Width: 34, Height: 60}),
						ui.Rect{X: 10, Y: 20, Width: 34, Height: 22}, ui.Rect{X: 10, Y: 20, Width: 29, Height: 22}},
					{"tiny width", 4, 4, 10, nil,
						ui.Rect{X: 10, Y: 20, Width: 4, Height: 22}, ui.Rect{X: 10, Y: 20, Width: 0, Height: 22}},
				} {
					ginkgo.By(tc.name)
					measured = nil
					constraints := ui.Constraints{Max: ui.Size{Width: tc.maxWidth, Height: 100}}
					var size ui.Size
					var err error
					if path == "typed" {
						size, err = picker.LayoutResolved(layout, constraints, style)
					} else {
						size, err = picker.Layout(layout, constraints)
					}
					Expect(err).NotTo(HaveOccurred())
					Expect(size).To(Equal(ui.Size{Width: tc.width, Height: 22}))
					paint := ui.NewPaintContext(ui.Point{X: 10, Y: 20})
					if tc.parent != nil {
						paint.SetClip(*tc.parent)
					}
					picker.Paint(paint)
					Expect(measured).To(Equal([]string{"Short", caption}))
					Expect(paint.Commands()).To(Equal([]ui.PaintCommand{
						{Type: ui.PaintRect, Rect: ui.Rect{X: 10, Y: 20, Width: tc.width, Height: 22}, Color: style.BackgroundColor, Clip: &tc.hostClip},
						{Type: ui.PaintText, Text: "v", Rect: ui.Rect{X: tc.markerX, Y: 23, Width: 8, Height: 16}, Color: style.TextColor, FontSize: 16, Clip: &tc.hostClip},
						{Type: ui.PaintText, Text: caption, Rect: ui.Rect{X: 13, Y: 23, Width: 60, Height: 16}, Color: style.TextColor, FontSize: 16, Clip: &tc.captionClip},
					}))
				}
			},
			ginkgo.Entry("FontPicker", makePicker(func(state *SelectionState, style Style, _ func()) resolvedTextWidget {
				return NewFontPickerWithOptions("font", []FontOption{{Label: "Short", Path: "regular.ttf"}, {Label: "Long caption", Path: "mono.ttf"}}, state, style, nil)
			})),
			ginkgo.Entry("FontSizePicker", makePicker(func(state *SelectionState, style Style, _ func()) resolvedTextWidget {
				return NewFontSizePickerWithOptions("size", []FontSizeOption{{Label: "Short", Value: 12}, {Label: "Long caption", Value: 24}}, state, style, nil)
			})),
		)
	}

	ginkgo.It("changes font and size selections", func() {
		state := NewSelectionState()
		var font string
		picker := NewFontPicker(ui.ID("font"), []string{"a.ttf", "b.ttf"}, state, DefaultStyle(), func(value string) { font = value })
		router := ui.Router{}
		Expect(router.Register(picker)).To(Succeed())
		_, err := picker.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).NotTo(HaveOccurred())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(font).To(Equal("a.ttf"))

		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(font).To(Equal("b.ttf"))

		sizeState := NewSelectionState()
		var size float32
		sizePicker := NewFontSizePicker(ui.ID("size"), []float32{12, 16}, sizeState, DefaultStyle(), func(value float32) { size = value })
		Expect(router.Register(sizePicker)).To(Succeed())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: sizePicker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(size).To(Equal(float32(12)))
	})
})
