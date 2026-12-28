package main

import (
	"errors"
	"testing"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDrawing(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Harbor Signal")
}

var _ = Describe("Harbor Signal", func() {
	It("stacks the same chart and flow when the window narrows", func() {
		var demo dashboard
		wide := demo.layoutText(ui.Size{Width: 1120, Height: 550})
		Expect(wide).To(HaveKey("Tide height"))
		Expect(wide).To(HaveKey("Buoy to bulletin"))
		Expect(wide["Tide height"].Y).To(Equal(wide["Buoy to bulletin"].Y))
		Expect(wide["Tide height"].X).To(BeNumerically("<", wide["Buoy to bulletin"].X))

		narrow := demo.layoutText(ui.Size{Width: 328, Height: 450})
		Expect(narrow["Tide height"].X).To(Equal(narrow["Buoy to bulletin"].X))
		Expect(narrow["Tide height"].Y).To(BeNumerically("<", narrow["Buoy to bulletin"].Y))
		for _, key := range []string{"06:00", "12:00", "2.7 m", "Read buoy", "Valid?", "Publish", "Resample"} {
			Expect(narrow).To(HaveKey(key))
		}
	})

	It("replaces both panels with a resize hint when neither layout fits", func() {
		var demo dashboard
		demo.layoutText(ui.Size{Width: 1120, Height: 550})
		text := demo.layoutText(ui.Size{Width: 325, Height: 250})
		Expect(text).To(HaveKey("Enlarge to see both views."))
		Expect(text).NotTo(HaveKey("Tide height"))
		Expect(text).NotTo(HaveKey("Buoy to bulletin"))
		Expect(demo.layoutText(ui.Size{Width: 100, Height: 50})).To(BeEmpty())
	})

	It("returns a measurement error without publishing a partial frame", func() {
		var demo dashboard
		boom := errors.New("test font unavailable")
		text := &ui.LayoutContext{Measure: func(text, face string, size float32) (ui.Size, error) {
			if text == "Valid?" {
				return ui.Size{}, boom
			}
			return (*ui.LayoutContext)(nil).MeasureText(text, face, size)
		}}
		window := ui.Size{Width: 1120, Height: 550}
		_, err := demo.Layout(text, ui.Constraints{Min: window, Max: window})
		Expect(err).To(MatchError(boom))
		Expect(err.Error()).To(ContainSubstring(`drawing: reporting flow: measure "Valid?"`))
		frame := ui.NewPaintContext(ui.Point{})
		demo.Paint(frame)
		Expect(frame.Commands()).To(BeEmpty())
	})
})

func (d *dashboard) layoutText(window ui.Size) map[string]ui.Rect {
	got, err := d.Layout(nil, ui.Constraints{Min: window, Max: window})
	Expect(err).NotTo(HaveOccurred())
	Expect(got).To(Equal(window))
	frame := ui.NewPaintContext(ui.Point{})
	d.Paint(frame)
	labels := make(map[string]ui.Rect)
	for _, op := range frame.Commands() {
		if op.Type != ui.PaintText {
			continue
		}
		Expect(op.Clip).NotTo(BeNil())
		Expect(op.Rect.X).To(BeNumerically(">=", op.Clip.X))
		Expect(op.Rect.Y).To(BeNumerically(">=", op.Clip.Y))
		Expect(op.Rect.X + op.Rect.Width).To(BeNumerically("<=", op.Clip.X+op.Clip.Width))
		Expect(op.Rect.Y + op.Rect.Height).To(BeNumerically("<=", op.Clip.Y+op.Clip.Height))
		labels[op.Text] = op.Rect
	}
	return labels
}
