package window

import (
	"errors"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Internal drag gestures", func() {
	type row struct{ ID int }
	var w *window
	var result []ui.DragResult
	var calls []string
	var accept bool
	var fail error
	var primary sdl3.PointerButton
	BeforeEach(func() {
		result = nil
		calls = nil
		accept = true
		fail = nil
		primary = sdl3.PointerButton{Device: 3, Button: uint8(sdl.ButtonLeft)}
		button := widget.NewButton("item", "Drag this row", widget.DefaultStyle(), func() { calls = append(calls, "click") })
		source := widget.NewDragSource("source", button, widget.DragOptions{
			Begin: func(p ui.Point) (ui.DragData, bool) {
				Expect(p).To(Equal(ui.Point{X: 5, Y: 5}))
				calls = append(calls, "begin")
				return ui.DragData{Value: row{42}, Actions: ui.DragMove}, true
			},
			End: func(r ui.DragResult) { calls = append(calls, "end"); result = append(result, r) },
		})
		target := widget.NewDropTarget("target", source, widget.DropOptions{
			Accept: func(o ui.DragOffer, p ui.Point) ui.DropChoice {
				v, ok := ui.DragValue[row](o)
				Expect(ok).To(BeTrue())
				Expect(v.ID).To(Equal(42))
				if !accept {
					return ui.DropChoice{}
				}
				return ui.DropChoice{Action: ui.DragMove}
			},
			Feedback: func(p ui.Point, c ui.DropChoice) {
				if c.Action == 0 {
					calls = append(calls, "clear")
				} else {
					calls = append(calls, "show")
				}
			},
			Drop: func(d ui.Drop) error {
				Expect(d.At).To(Equal(ui.Point{X: 11, Y: 5}))
				Expect(d.Choice.Action).To(Equal(ui.DragMove))
				calls = append(calls, "drop")
				return fail
			},
		})
		var err error
		w, err = newWindow(&fakePlatform{size: testViewport, focus: true}, widget.NewOverlayHost("host", widget.NewAnchor("anchor", target)))
		Expect(err).NotTo(HaveOccurred())
	})
	send := func(kind ui.EventType, x float32) {
		GinkgoHelper()
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: kind, Pointer: ui.Point{X: x, Y: 5}}, PointerButton: primary})).To(Succeed())
	}
	start := func() { send(ui.EventPointerDown, 5); send(ui.EventPointerMove, 11) }
	It("keeps clicks below six logical pixels", func() {
		send(ui.EventPointerDown, 5)
		send(ui.EventPointerMove, 10.99)
		send(ui.EventPointerUp, 10.99)
		Expect(calls).To(Equal([]string{"click"}))
	})
	It("commits once at the threshold without clicking the wrapped control", func() {
		start()
		send(ui.EventPointerUp, 11)
		send(ui.EventPointerUp, 11)
		Expect(calls).To(Equal([]string{"begin", "show", "clear", "drop", "end"}))
		Expect(result).To(Equal([]ui.DragResult{{Action: ui.DragMove, Status: ui.DragCompleted}}))
	})
	It("updates feedback when the local point changes within one target", func() {
		start()
		send(ui.EventPointerMove, 11)
		send(ui.EventPointerMove, 12)
		send(ui.EventPointerMove, 12)
		send(ui.EventPointerUp, 11)
		Expect(calls).To(Equal([]string{"begin", "show", "show", "clear", "drop", "end"}))
	})
	It("ignores motion and release from another device", func() {
		send(ui.EventPointerDown, 5)
		primary.Device++
		send(ui.EventPointerMove, 11)
		send(ui.EventPointerUp, 11)
		Expect(calls).To(BeEmpty())
		primary.Device--
		send(ui.EventPointerMove, 11)
		send(ui.EventPointerUp, 11)
		Expect(calls).To(Equal([]string{"begin", "show", "clear", "drop", "end"}))
	})
	It("scrolls under a stationary drag and retests the translated point without replaying missed steps", func() {
		size := ui.Size{Width: 200, Height: 100}
		doc := &testElement{id: "doc", layout: func(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
			return ui.Size{Width: 160, Height: 500}.Constrain(c), nil
		}}
		src := widget.NewDragSource("source", doc, widget.DragOptions{Begin: func(ui.Point) (ui.DragData, bool) { return ui.DragData{Value: row{42}}, true }})
		var points []float32
		target := widget.NewDropTarget("target", src, widget.DropOptions{
			Accept: func(o ui.DragOffer, p ui.Point) ui.DropChoice {
				points = append(points, p.Y)
				return ui.DropChoice{Action: ui.DragCopy}
			},
			Drop: func(d ui.Drop) error { calls = append(calls, "drop"); return nil },
		})
		s := widget.DefaultStyle()
		s.Padding = 0
		view := widget.NewScrollView("view", target, s)
		var err error
		w, err = newWindow(&fakePlatform{size: size, focus: true}, view)
		Expect(err).NotTo(HaveOccurred())
		pointer := func(kind ui.EventType, y float32) {
			GinkgoHelper()
			Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: kind, Pointer: ui.Point{X: 35, Y: y}}, PointerButton: primary})).To(Succeed())
		}
		pointer(ui.EventPointerDown, 50)
		pointer(ui.EventPointerMove, 97)
		Expect(points).To(HaveLen(1))
		due := w.deadlines.Next()
		Expect(due).NotTo(BeZero())
		late := due.Add(time.Second)
		Expect(w.deadlines.RunDue(late)).To(Succeed())
		Expect(view.Offset().Y).To(BeNumerically(">", 0))
		Expect(points).To(HaveLen(2))
		Expect(points[1] - points[0]).To(BeNumerically("~", view.Offset().Y, 0.001))
		Expect(w.deadlines.Next().After(late)).To(BeTrue())
		pointer(ui.EventPointerUp, 97)
		Expect(calls).To(Equal([]string{"drop"}))
		Expect(w.deadlines.Next()).To(BeZero())
	})
	It("checks acceptance again before release", func() {
		start()
		accept = false
		send(ui.EventPointerUp, 11)
		Expect(calls).To(Equal([]string{"begin", "show", "clear", "end"}))
		Expect(result).To(HaveLen(1))
		Expect(result[0].Status).To(Equal(ui.DragCancelled))
	})
	It("reports a rejected commit without a successful move", func() {
		fail = errors.New("changed")
		start()
		send(ui.EventPointerUp, 11)
		Expect(result).To(HaveLen(1))
		Expect(result[0].Status).To(Equal(ui.DragFailed))
		Expect(result[0].Err).To(MatchError(fail))
	})
	DescribeTable("cancels the press and clears feedback", func(stop func()) {
		start()
		stop()
		send(ui.EventPointerUp, 11)
		Expect(calls).To(Equal([]string{"begin", "show", "clear", "end"}))
		Expect(result).To(HaveLen(1))
		Expect(result[0].Status).To(Equal(ui.DragCancelled))
	}, Entry("Escape", func() {
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Escape"}})).To(Succeed())
	}),
		Entry("capture loss", func() { Expect(w.routeNative(sdl3.EventResult{CancelPointer: true})).To(Succeed()) }),
		Entry("root replacement", func() {
			Expect(w.replaceRoot(widget.NewButton("other", "New", widget.DefaultStyle(), nil))).To(Succeed())
		}))
})
