package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("ProgressBar", func() {
	ginkgo.It("clamps every construction value without exposing mutable state", func() {
		cases := []struct {
			value float32
			want  float32
		}{
			{value: -1, want: 0},
			{value: 2, want: 1},
			{value: float32(math.NaN()), want: 0},
			{value: float32(math.Inf(-1)), want: 0},
			{value: float32(math.Inf(1)), want: 1},
			{value: 0.25, want: 0.25},
		}
		for _, testCase := range cases {
			progress := NewProgressBar(ui.ID("progress"), testCase.value, DefaultStyle())
			Expect(progress.Value()).To(Equal(testCase.want))
			Expect(progress.HandleEvent(nil, ui.Event{Type: ui.EventPointerUp})).To(BeFalse())
			Expect(progress.Value()).To(Equal(testCase.want))
		}
	})

	ginkgo.It("paints clipped fills at value boundaries", func() {
		style := DefaultStyle()
		style.Padding = 0
		style.IndicatorSize = 10
		constraints := ui.Constraints{
			Min: ui.Size{Width: 100, Height: 10},
			Max: ui.Size{Width: 100, Height: 10},
		}
		for _, testCase := range []struct {
			value        float32
			commandCount int
			fillWidth    float32
		}{
			{value: 0, commandCount: 1},
			{value: 0.25, commandCount: 2, fillWidth: 25},
			{value: 1, commandCount: 2, fillWidth: 100},
		} {
			progress := NewProgressBar(ui.ID("progress"), testCase.value, style)
			size, err := progress.Layout(nil, constraints)
			Expect(err).NotTo(HaveOccurred())
			Expect(size).To(Equal(ui.Size{Width: 100, Height: 10}))
			context := ui.NewPaintContext(ui.Point{})
			progress.Paint(context)
			commands := context.Commands()
			Expect(commands).To(HaveLen(testCase.commandCount))
			for _, command := range commands {
				Expect(command.Clip).NotTo(BeNil())
			}
			if testCase.commandCount == 2 {
				Expect(commands[1].Rect.Width).To(Equal(testCase.fillWidth))
				Expect(commands[1].Rect.Height).To(Equal(float32(10)))
			}
		}
	})

	ginkgo.It("rejects invalid layout dimensions", func() {
		cases := []ui.Constraints{
			{Max: ui.Size{Width: -1, Height: 10}},
			{Min: ui.Size{Width: float32(math.NaN())}, Max: ui.Size{Width: 10, Height: 10}},
			{Min: ui.Size{Width: 20, Height: 10}, Max: ui.Size{Width: 10, Height: 10}},
			{Max: ui.Size{Width: float32(math.Inf(1)), Height: 10}},
		}
		for _, constraints := range cases {
			progress := NewProgressBar(ui.ID("progress"), 0.5, DefaultStyle())
			_, err := progress.Layout(nil, constraints)
			Expect(err).To(HaveOccurred())
		}
	})
})
