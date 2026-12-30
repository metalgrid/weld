package widget_test

import (
	"context"
	"io"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var (
	_ func(ui.ID, ui.Element, widget.DragOptions) *widget.DragSource = widget.NewDragSource
	_ func(ui.ID, ui.Element, widget.DropOptions) *widget.DropTarget = widget.NewDropTarget
	_ ui.Element                                                     = (*widget.DragSource)(nil)
	_ ui.Element                                                     = (*widget.DropTarget)(nil)
	_ ui.InputChildrenProvider                                       = (*widget.DragSource)(nil)
	_ ui.InputChildrenProvider                                       = (*widget.DropTarget)(nil)
	_ interface {
		Actions() ui.DragAction
		HasFiles() bool
		HasText() bool
		HasMIME(string) bool
	} = ui.DragOffer{}

	_ ui.Point      = ui.Drop{}.At
	_ ui.DragOffer  = ui.Drop{}.Offer
	_ ui.DropChoice = ui.Drop{}.Choice
	_ []string      = ui.Drop{}.Files
	_ string        = ui.Drop{}.Text
	_ []byte        = ui.Drop{}.Bytes
	_ ui.DragAction = ui.DragResult{}.Action
	_ ui.DragStatus = ui.DragResult{}.Status
	_ error         = ui.DragResult{}.Err
	_               = [...]ui.DragStatus{ui.DragCancelled, ui.DragCompleted, ui.DragFailed, ui.DragUnconfirmed}
)

var _ = ginkgo.Describe("Public drag and drop", func() {
	ginkgo.It("provides distinct choices for no action, copy, move, files, and text", func() {
		Expect([]ui.DragAction{ui.DragNone, ui.DragCopy, ui.DragMove}).To(Equal([]ui.DragAction{0, 1, 2}))
		Expect(ui.DropChoice{Action: ui.DragCopy, Format: ui.DropFiles}.Format).NotTo(BeEmpty())
		Expect(ui.DropChoice{Action: ui.DragCopy, Format: ui.DropText}.Format).NotTo(BeEmpty())
		Expect(ui.DropFiles).NotTo(Equal(ui.DropText))
	})

	ginkgo.It("reports no representations or typed value in a zero offer", func() {
		var offer ui.DragOffer
		Expect(offer.Actions()).To(Equal(ui.DragNone))
		Expect(offer.HasFiles()).To(BeFalse())
		Expect(offer.HasText()).To(BeFalse())
		Expect(offer.HasMIME("application/x-weld-item")).To(BeFalse())

		type item struct{ Name string }
		var lookup func(ui.DragOffer) (item, bool) = ui.DragValue[item]
		value, ok := lookup(offer)
		Expect(ok).To(BeFalse())
		Expect(value).To(Equal(item{}))
		untyped, ok := ui.DragValue[any](offer)
		Expect(ok).To(BeFalse())
		Expect(untyped).To(BeNil())
	})

	ginkgo.DescribeTable("presents its child and preserves a short click without a window runtime",
		func(wrap func(ui.ID, ui.Element, widget.DragOptions, widget.DropOptions) ui.Element) {
			const wrapperID ui.ID = "wrapper"
			const caption = "Open item"
			var clicks int
			child := widget.NewButton("button", caption, widget.DefaultStyle(), func() { clicks++ })
			var dragCalls []string
			element := wrap(wrapperID, child, widget.DragOptions{
				Begin: func(ui.Point) (ui.DragData, bool) {
					dragCalls = append(dragCalls, "Begin")
					return ui.DragData{
						Value:   42,
						Files:   []string{"item.txt"},
						Text:    "item",
						MIME:    map[string]func(context.Context, io.Writer) error{"application/x-weld-item": func(context.Context, io.Writer) error { return nil }},
						Actions: ui.DragCopy | ui.DragMove,
					}, true
				},
				End: func(ui.DragResult) { dragCalls = append(dragCalls, "End") },
			}, widget.DropOptions{
				Accept: func(ui.DragOffer, ui.Point) ui.DropChoice {
					dragCalls = append(dragCalls, "Accept")
					return ui.DropChoice{Action: ui.DragCopy, Format: ui.DropText}
				},
				Feedback: func(ui.Point, ui.DropChoice) { dragCalls = append(dragCalls, "Feedback") },
				Drop: func(ui.Drop) error {
					dragCalls = append(dragCalls, "Drop")
					return nil
				},
				MaxBytes: int64(1024),
			})
			Expect(element.ID()).To(Equal(wrapperID))

			router := &ui.Router{}
			Expect(router.Register(element)).To(Succeed())
			var children []ui.Element
			element.(ui.InputChildrenProvider).InputChildren(func(candidate ui.Element, visible bool) bool {
				Expect(visible).To(BeTrue())
				children = append(children, candidate)
				return true
			})
			Expect(children).To(ConsistOf(BeIdenticalTo(child)))
			Expect(router.Register(children[0])).To(Succeed())

			layout := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
				return ui.Size{Width: 48, Height: 16}, nil
			}}
			constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
			reference := widget.NewButton("reference", caption, widget.DefaultStyle(), nil)
			wantSize, err := reference.Layout(layout, constraints)
			Expect(err).NotTo(HaveOccurred())
			size, err := element.Layout(layout, constraints)
			Expect(err).NotTo(HaveOccurred())
			Expect(size).To(Equal(wantSize))

			paint := ui.NewPaintContext(ui.Point{})
			element.Paint(paint)
			var labels []ui.Rect
			for _, command := range paint.Commands() {
				if command.Type == ui.PaintText && command.Text == caption {
					labels = append(labels, command.Rect)
				}
			}
			Expect(labels).To(HaveLen(1))
			label := labels[0]
			Expect(label.Width).To(BeNumerically(">", 16))
			Expect(label.Height).To(BeNumerically(">", 0))

			route := func(kind ui.EventType, at ui.Point) bool {
				ginkgo.GinkgoHelper()
				handled, err := router.Route(ui.Event{Type: kind, Target: wrapperID, Pointer: at})
				Expect(err).NotTo(HaveOccurred())
				return handled
			}
			outside := ui.Point{X: size.Width + 1, Y: size.Height / 2}
			Expect(route(ui.EventPointerDown, outside)).To(BeFalse())
			Expect(route(ui.EventPointerUp, outside)).To(BeFalse())
			Expect(clicks).To(BeZero())

			start := ui.Point{X: label.X + label.Width/2, Y: label.Y + label.Height/2}
			end := ui.Point{X: start.X + 5, Y: start.Y}
			Expect(route(ui.EventPointerDown, start)).To(BeTrue())
			Expect(router.Focused()).To(Equal(child.ID()))
			route(ui.EventPointerMove, end)
			Expect(route(ui.EventPointerUp, end)).To(BeTrue())
			Expect(clicks).To(Equal(1))

			// A plain router has no drag runtime, even past the movement threshold.
			longMove := ui.Point{X: start.X + 8, Y: start.Y}
			route(ui.EventPointerDown, start)
			route(ui.EventPointerMove, longMove)
			route(ui.EventPointerUp, longMove)
			Expect(dragCalls).To(BeEmpty())
		},
		ginkgo.Entry("drag source", func(id ui.ID, child ui.Element, drag widget.DragOptions, _ widget.DropOptions) ui.Element {
			return widget.NewDragSource(id, child, drag)
		}),
		ginkgo.Entry("drop target", func(id ui.ID, child ui.Element, _ widget.DragOptions, drop widget.DropOptions) ui.Element {
			return widget.NewDropTarget(id, child, drop)
		}),
	)
})
