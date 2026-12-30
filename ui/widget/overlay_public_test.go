package widget_test

import (
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Public OverlayHost", func() {
	const layerID ui.ID = "layer"
	frame := ui.Size{Width: 120, Height: 80}
	labelSize := ui.Size{Width: 24, Height: 12}
	style := widget.DefaultStyle()
	style.Padding = 0

	label := func(id ui.ID) *widget.Label {
		return widget.NewLabel(id, string(id), style)
	}
	layout := func(element ui.Element) {
		ginkgo.GinkgoHelper()
		context := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
			return labelSize, nil
		}}
		size, err := element.Layout(context, ui.Constraints{Min: frame, Max: frame})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(frame))
	}
	paintedLabel := func(host ui.Element, caption string) ui.Rect {
		ginkgo.GinkgoHelper()
		layout(host)
		paint := ui.NewPaintContext(ui.Point{})
		host.Paint(paint)
		var rects []ui.Rect
		for _, cmd := range paint.Commands() {
			if cmd.Type == ui.PaintText && cmd.Text == caption {
				rects = append(rects, cmd.Rect)
			}
		}
		Expect(rects).To(HaveLen(1), "text commands for %q", caption)
		return rects[0]
	}

	ginkgo.It("keeps declared input children in fixed order as the visible top changes", func() {
		base, lower, upper := label("base"), label("lower-content"), label("upper-content")
		host := widget.NewOverlayHost("host", base,
			widget.Overlay{ID: "lower", Content: lower},
			widget.Overlay{ID: "upper", Content: upper},
		)
		provider, ok := any(host).(ui.InputChildrenProvider)
		Expect(ok).To(BeTrue())
		children := func() ([]ui.Element, map[ui.ID]bool) {
			var elements []ui.Element
			visible := make(map[ui.ID]bool)
			provider.InputChildren(func(element ui.Element, shown bool) bool {
				elements = append(elements, element)
				visible[element.ID()] = shown
				return true
			})
			return elements, visible
		}
		layout(host)
		declared, visible := children()
		Expect(declared).To(ConsistOf(BeIdenticalTo(base), BeIdenticalTo(lower), BeIdenticalTo(upper)))
		Expect(visible).To(Equal(map[ui.ID]bool{base.ID(): true, lower.ID(): false, upper.ID(): false}))
		expectFixedChildren := func() map[ui.ID]bool {
			ginkgo.GinkgoHelper()
			layout(host)
			current, shown := children()
			Expect(current).To(HaveLen(len(declared)))
			for i, element := range declared {
				Expect(current[i]).To(BeIdenticalTo(element), "child at index %d", i)
			}
			return shown
		}

		lowerHandle, err := host.Show("lower")
		Expect(err).NotTo(HaveOccurred())
		Expect(expectFixedChildren()).To(And(HaveKeyWithValue(lower.ID(), true), HaveKeyWithValue(upper.ID(), false)))

		upperHandle, err := host.Show("upper")
		Expect(err).NotTo(HaveOccurred())
		Expect(expectFixedChildren()).To(HaveKeyWithValue(upper.ID(), true))
		Expect(lowerHandle.Open()).To(BeTrue())
		Expect(lowerHandle.Close()).To(BeFalse())

		Expect(upperHandle.Close()).To(BeTrue())
		Expect(expectFixedChildren()).To(And(HaveKeyWithValue(lower.ID(), true), HaveKeyWithValue(upper.ID(), false)))
		Expect(lowerHandle.Close()).To(BeTrue())
		Expect(expectFixedChildren()).To(Equal(visible))
	})

	ginkgo.It("rejects unknown and duplicate openings and gives a reopened layer a fresh handle", func() {
		host := widget.NewOverlayHost("host", label("base"), widget.Overlay{ID: layerID, Content: label("content")})

		_, err := host.Show("unknown")
		Expect(err).To(HaveOccurred())

		first, err := host.Show(layerID)
		Expect(err).NotTo(HaveOccurred())
		Expect(first.Open()).To(BeTrue())
		_, err = host.ShowAt(layerID, ui.Point{X: 10, Y: 10})
		Expect(err).To(HaveOccurred())
		Expect(first.Open()).To(BeTrue())
		Expect(first.Close()).To(BeTrue())

		second, err := host.ShowAt(layerID, ui.Point{X: 10, Y: 10})
		Expect(err).NotTo(HaveOccurred())
		Expect(second).NotTo(BeIdenticalTo(first))
		Expect(first.Open()).To(BeFalse())
		Expect(first.Close()).To(BeFalse())
		Expect(second.Open()).To(BeTrue())
		Expect(second.Close()).To(BeTrue())
	})

	ginkgo.It("notifies once after each explicit close and never for a stale handle", func() {
		var guardCalls, dismissals int
		var active *widget.OverlayHandle
		host := widget.NewOverlayHost("host", label("base"), widget.Overlay{
			ID:      layerID,
			Content: label("content"),
			CanDismiss: func() bool {
				guardCalls++
				return false
			},
			OnDismiss: func() {
				Expect(active.Open()).To(BeFalse(), "the handle is already closed inside OnDismiss")
				dismissals++
			},
		})
		first, err := host.Show(layerID)
		Expect(err).NotTo(HaveOccurred())
		active = first
		Expect(first.Close()).To(BeTrue())
		Expect(dismissals).To(Equal(1))

		active, err = host.Show(layerID)
		Expect(err).NotTo(HaveOccurred())
		Expect(first.Close()).To(BeFalse())
		Expect(active.Open()).To(BeTrue())
		Expect(dismissals).To(Equal(1))
		Expect(active.Close()).To(BeTrue())
		Expect(active.Close()).To(BeFalse())
		Expect(dismissals).To(Equal(2))
		Expect(guardCalls).To(BeZero())
	})

	ginkgo.It("paints an unanchored dialog at the center of the host", func() {
		host := widget.NewOverlayHost("host", label("base"), widget.Overlay{ID: layerID, Content: label("dialog")})
		_, err := host.Show(layerID)
		Expect(err).NotTo(HaveOccurred())
		Expect(paintedLabel(host, "dialog")).To(Equal(ui.Rect{X: 48, Y: 34, Width: 24, Height: 12}))
	})

	ginkgo.DescribeTable("paints point layers at the requested window-local point clamped to the host",
		func(point, origin ui.Point) {
			host := widget.NewOverlayHost("host", label("base"), widget.Overlay{ID: layerID, Content: label("menu")})
			_, err := host.ShowAt(layerID, point)
			Expect(err).NotTo(HaveOccurred())
			Expect(paintedLabel(host, "menu")).To(Equal(ui.Rect{
				X: origin.X, Y: origin.Y, Width: labelSize.Width, Height: labelSize.Height,
			}))
		},
		ginkgo.Entry("inside", ui.Point{X: 21, Y: 15}, ui.Point{X: 21, Y: 15}),
		ginkgo.Entry("past the top left", ui.Point{X: -11, Y: -7}, ui.Point{}),
		ginkgo.Entry("near the bottom right", ui.Point{X: 118, Y: 77}, ui.Point{X: 96, Y: 68}),
	)

	ginkgo.DescribeTable("consumes an outside gesture without activating the underlying button",
		func(allowDismiss bool, wantDismissals int) {
			var clicks, guardCalls, dismissals int
			base := widget.NewButton("base", "base button", style, func() { clicks++ })
			host := widget.NewOverlayHost("host", base, widget.Overlay{
				ID:      layerID,
				Content: label("menu"),
				CanDismiss: func() bool {
					guardCalls++
					return allowDismiss
				},
				OnDismiss: func() { dismissals++ },
			})
			var router ui.Router
			Expect(router.Register(host)).To(Succeed())
			Expect(router.Register(base)).To(Succeed())
			pointer := ui.Point{X: 5, Y: 5}
			route := func(kind ui.EventType, target ui.ID) bool {
				ginkgo.GinkgoHelper()
				handled, err := router.Route(ui.Event{Type: kind, Target: target, Pointer: pointer})
				Expect(err).NotTo(HaveOccurred())
				return handled
			}
			layout(host)
			Expect(route(ui.EventPointerDown, base.ID())).To(BeTrue())
			Expect(route(ui.EventPointerUp, base.ID())).To(BeTrue())
			Expect(clicks).To(Equal(1), "the button can activate at the test point")

			handle, err := host.ShowAt(layerID, ui.Point{X: 60, Y: 40})
			Expect(err).NotTo(HaveOccurred())
			layout(host)
			Expect(route(ui.EventPointerDown, host.ID())).To(BeTrue())
			// The standalone router takes explicit targets. If dismissal removed
			// the barrier on press, the same position now targets the button.
			releaseTarget := host.ID()
			if !handle.Open() {
				releaseTarget = base.ID()
			}
			route(ui.EventPointerUp, releaseTarget)
			Expect(clicks).To(Equal(1), "the outside gesture did not click through")
			Expect(guardCalls).To(Equal(1))
			Expect(dismissals).To(Equal(wantDismissals))
			Expect(handle.Open()).To(Equal(!allowDismiss))

			if handle.Open() {
				Expect(handle.Close()).To(BeTrue())
			}
			layout(host)
			Expect(route(ui.EventPointerDown, base.ID())).To(BeTrue())
			Expect(route(ui.EventPointerUp, base.ID())).To(BeTrue())
			Expect(clicks).To(Equal(2), "a fresh gesture can still activate the button")
		},
		ginkgo.Entry("when dismissal is accepted", true, 1),
		ginkgo.Entry("when dismissal is vetoed", false, 0),
	)
})
