package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("scrollbar geometry", func() {
	ginkgo.It("sizes and moves a proportional vertical thumb", func() {
		track := ui.Rect{X: 3.25, Y: -5.5, Width: 7.5, Height: 101}
		bar := newScrollBar(track, false, 50, 200, 50, 8)
		Expect(bar.track).To(Equal(track))
		Expect(bar.maximum).To(Equal(float32(150)))
		Expect(bar.thumb).To(Equal(ui.Rect{X: 3.25, Y: 19.75, Width: 7.5, Height: 25.25}))
		Expect(bar.dragOffset(50, 25.25)).To(Equal(float32(100)))
		Expect(bar.dragOffset(50, -25.25)).To(Equal(float32(0)))
	})

	ginkgo.It("uses the minimum on a translated fractional horizontal track and aligns both ends", func() {
		track := ui.Rect{X: 11.25, Y: -7.5, Width: 100.5, Height: 6.25}
		bar := newScrollBar(track, true, 10, 100, -20, 15.25)
		Expect(bar.thumb).To(Equal(ui.Rect{X: 11.25, Y: -7.5, Width: 15.25, Height: 6.25}))
		Expect(bar.dragOffset(0, 85.25)).To(Equal(float32(90)))
		Expect(bar.dragOffset(45, 1000)).To(Equal(float32(90)))
		Expect(bar.dragOffset(45, -1000)).To(Equal(float32(0)))

		end := newScrollBar(track, true, 10, 100, 1000, 15.25)
		Expect(end.thumb).To(Equal(ui.Rect{X: 96.5, Y: -7.5, Width: 15.25, Height: 6.25}))
		Expect(end.thumb.X + end.thumb.Width).To(Equal(track.X + track.Width))
	})

	ginkgo.It("keeps proportional sizing and drag finite for huge content", func() {
		const huge = float32(math.MaxFloat32)
		track := ui.Rect{Width: 100, Height: 8}
		bar := newScrollBar(track, true, huge/4, huge, huge/4, 0)
		Expect(bar.thumb.Width).To(Equal(float32(25)))
		Expect(bar.thumb.X).To(BeNumerically("~", 25, 0.00001))
		Expect(bar.dragOffset(0, 50)).To(Equal(huge / 2))
		Expect(bar.dragOffset(huge/2, huge)).To(Equal(bar.maximum))
	})

	ginkgo.It("fills the track and disallows scrolling when content fits", func() {
		track := ui.Rect{X: -2, Y: 3, Width: 6, Height: 40}
		bar := newScrollBar(track, false, 50, 0, 20, 5)
		Expect(bar.thumb).To(Equal(track))
		Expect(bar.maximum).To(BeZero())
		Expect(bar.dragOffset(20, 100)).To(BeZero())
	})

	ginkgo.It("preserves the clamped press offset when the thumb has no travel", func() {
		track := ui.Rect{X: -2, Y: 3, Width: 6, Height: 40}
		for _, bar := range []scrollBar{
			newScrollBar(track, false, 10, 100, 30, 50),
			newScrollBar(ui.Rect{X: -2, Y: 3, Width: 6}, false, 10, 100, 30, 50),
		} {
			Expect(bar.thumb).To(Equal(bar.track))
			Expect(bar.dragOffset(30, 100)).To(Equal(float32(30)))
			Expect(bar.dragOffset(100, -100)).To(Equal(float32(90)))
		}
	})
})
