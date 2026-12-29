package widget

import (
	"errors"
	"slices"
	"strconv"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type virtualInputRows []ui.ID

func (m virtualInputRows) RowCount() int                { return len(m) }
func (m virtualInputRows) RowID(i int) ui.ID            { return m[i] }
func (m virtualInputRows) IndexOf(id ui.ID) (int, bool) { i := slices.Index(m, id); return i, i >= 0 }
func (m virtualInputRows) CellText(i, _ int) string     { return string(m[i]) }

var _ = ginkgo.Describe("Virtual input", func() {
	var v *VirtualView
	var rows virtualInputRows
	var router *ui.Router
	var calls []ui.ID
	bounds := ui.Constraints{Max: ui.Size{Width: 240, Height: 160}}
	layout := func() { Expect(v.Layout(nil, bounds)).To(Equal(bounds.Max)) }
	pointer := func(kind ui.EventType, x, y float32) bool {
		handled, err := router.Route(ui.Event{Target: v.ID(), Type: kind, Pointer: ui.Point{X: x, Y: y}})
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	key := func(k ui.Key) bool {
		handled, err := router.Route(ui.Event{Type: ui.EventKeyDown, Key: k})
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	ginkgo.BeforeEach(func() {
		rows = make(virtualInputRows, 100)
		for i := range rows {
			rows[i] = ui.ID(strconv.Itoa(i))
		}
		calls = nil
		v = NewVirtualTable("data", []string{"Title"}, rows, DefaultStyle(), func(id ui.ID) { calls = append(calls, id) })
		router = &ui.Router{}
		Expect(router.Register(v)).To(Succeed())
		layout()
	})
	ginkgo.It("does not commit a release to a recycled position", func() {
		Expect(pointer(ui.EventPointerDown, 15, 45)).To(BeTrue())
		rows[0], rows[1] = rows[1], rows[0]
		Expect(v.Refresh()).To(Succeed())
		Expect(v.ScrollTo("1")).To(Succeed())
		layout()
		pointer(ui.EventPointerUp, 15, 45)
		Expect(calls).To(BeEmpty())
		Expect(router.Focused()).To(Equal(v.ID()))
		pointer(ui.EventPointerDown, 15, 45)
		pointer(ui.EventPointerUp, 15, 45)
		Expect(calls).To(Equal([]ui.ID{"1"}))
		pointer(ui.EventPointerDown, 15, 10)
		pointer(ui.EventPointerUp, 15, 45)
		Expect(calls).To(HaveLen(1))
	})
	ginkgo.It("only activates the same surviving ID after refresh", func() {
		Expect(router.Focus(v.ID())).To(Succeed())
		Expect(key("End")).To(BeTrue())
		layout()
		Expect(v.frame.bands[len(v.frame.bands)-1].id).To(Equal(ui.ID("99")))
		rows[99], rows[0] = rows[0], rows[99]
		Expect(v.Refresh()).To(Succeed())
		layout()
		Expect(key("Enter")).To(BeTrue())
		Expect(calls).To(Equal([]ui.ID{"99", "99"}))
		rows[0] = "other"
		Expect(v.Refresh()).To(Succeed())
		layout()
		Expect(key("Enter")).To(BeFalse())
		Expect(key("ArrowUp")).To(BeTrue())
		Expect(v.Selected()).To(Equal(ui.ID("0")))
		Expect(key("ArrowDown")).To(BeTrue())
		Expect(v.Selected()).To(Equal(ui.ID("other")))
	})
	ginkgo.It("captures the thumb and retires it on refresh", func() {
		Expect(v.CursorAt(ui.Point{X: 230, Y: 40})).To(Equal(ui.CursorGrab))
		Expect(pointer(ui.EventPointerDown, 230, 40)).To(BeTrue())
		Expect(editor.CapturedCursor(router)).NotTo(BeZero())
		pointer(ui.EventPointerMove, 300, 300)
		layout()
		Expect(v.frame.bands[len(v.frame.bands)-1].id).To(Equal(ui.ID("99")))
		Expect(v.Refresh()).To(Succeed())
		Expect(editor.CapturedCursor(router)).To(BeZero())
		layout()
		pointer(ui.EventPointerUp, 20, 45)
		Expect(calls).To(BeEmpty())
	})
	ginkgo.It("keeps paint and hit geometry together after a failed fit", func() {
		before := v.frame
		bad := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
			if text == "2" {
				return ui.Size{}, errors.New("fit")
			}
			return ui.Size{Width: 10, Height: 12}, nil
		}}
		Expect(v.Layout(bad, bounds)).Error().To(MatchError(ContainSubstring("fit virtual caption: fit")))
		Expect(v.frame).To(Equal(before))
	})
	ginkgo.It("preserves the exact anchor when a thumb press has no displacement", func() {
		const count = 1_000_000_000
		model := &virtualModelFixture{count: count, rowID: func(i int) ui.ID { return ui.ID(strconv.Itoa(i)) }, indexOf: func(id ui.ID) (int, bool) { i, err := strconv.Atoi(string(id)); return i, err == nil }}
		v = NewVirtualList("big", model, DefaultStyle(), nil)
		router = &ui.Router{}
		Expect(router.Register(v)).To(Succeed())
		Expect(v.ScrollTo("900000035")).To(Succeed())
		// This model never provides text. A narrow gutter covers the entire width.
		narrow := ui.Constraints{Max: ui.Size{Width: 12, Height: 160}}
		Expect(v.Layout(nil, narrow)).Error().NotTo(HaveOccurred())
		y := v.frame.bar.thumb.Y + 1
		pointer(ui.EventPointerDown, 5, y)
		pointer(ui.EventPointerUp, 5, y)
		Expect(v.rows.anchor).To(Equal(ui.ID("900000035")))
		Expect(v.inset).To(BeZero())
	})
	ginkgo.It("passes a wheel event at the limit to its parent", func() {
		wheel := ui.Event{Target: v.ID(), Type: ui.EventMouseWheel, Pointer: ui.Point{X: 10, Y: 48}, Wheel: ui.Point{Y: 1}}
		Expect(router.Route(wheel)).To(BeFalse())
		wheel.Wheel.Y = -0.5
		Expect(router.Route(wheel)).To(BeTrue())
		layout()
		Expect(v.frame.hit(ui.Point{X: 10, Y: 36})).To(Equal(ui.ID("0")))
		Expect(v.frame.hit(ui.Point{X: 10, Y: 55})).To(Equal(ui.ID("1")))
		Expect(v.frame.hit(ui.Point{X: 10, Y: 32})).To(BeEmpty())
	})
})
