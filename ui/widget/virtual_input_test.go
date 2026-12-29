package widget

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unsafe"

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
		// A key can arrive before the next dirty draw.
		Expect(key("Enter")).To(BeTrue())
		layout()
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
		const count = 1_100_000_000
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
		Expect(v.ScrollTo("1000000001")).To(Succeed())
		Expect(v.Layout(nil, narrow)).Error().NotTo(HaveOccurred())
		Expect(v.rows.anchor).To(Equal(ui.ID("1000000001")))
		Expect(v.inset).To(BeZero())
	})
	ginkgo.It("keeps the first ID when shorter rows would round its inset into the next row", func() {
		style := DefaultStyle()
		ctx := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{Width: 10, Height: 16}, nil }}
		Expect(v.LayoutResolved(ctx, bounds, style)).Error().NotTo(HaveOccurred())
		Expect(v.scroll(184)).To(BeTrue())
		Expect(v.rows.anchor).To(Equal(ui.ID("5")))
		style.Padding = 2
		Expect(v.LayoutResolved(ctx, bounds, style)).Error().NotTo(HaveOccurred())
		Expect(v.rows.anchor).To(Equal(ui.ID("5")))
		Expect(v.inset).To(BeNumerically("<", 20))
	})
	ginkgo.It("does not commit an End action when the new anchor has an invalid ID", func() {
		// 160 pixels fit a 32-pixel header and four rows.
		rows[96] = ""
		ctx := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{Width: 10, Height: 16}, nil }}
		Expect(v.Refresh()).To(Succeed())
		Expect(v.Layout(ctx, bounds)).Error().NotTo(HaveOccurred())
		Expect(router.Focus(v.ID())).To(Succeed())
		key("End")
		Expect(calls).To(BeEmpty())
		Expect(v.Selected()).To(BeEmpty())
		Expect(v.rows.first).To(BeZero())
	})
	ginkgo.It("does not pin model or caller buffers through retained row IDs", func() {
		blob := strings.Repeat("0", 1<<20)
		rows[0] = ui.ID(blob[:1])
		Expect(v.Refresh()).To(Succeed())
		Expect(v.Select(rows[0])).To(Succeed())
		Expect(v.ScrollTo(rows[0])).To(Succeed())
		layout()
		for _, id := range []ui.ID{v.Selected(), v.rows.anchor, v.frame.bands[1].id} {
			Expect(unsafe.StringData(string(id)) == unsafe.StringData(blob)).To(BeFalse())
		}
	})
	ginkgo.It("keeps the header cursor out of the gutter", func() {
		Expect(newFileThemePaths("data-table::part(header) { cursor:pointer; }", "", "").load(v)).Error().NotTo(HaveOccurred())
		layout()
		Expect(v.CursorAt(ui.Point{X: 10, Y: 8})).To(Equal(ui.CursorPointer))
		Expect(v.CursorAt(ui.Point{X: 232, Y: 8})).To(Equal(ui.CursorDefault))
	})
	ginkgo.It("pages from the clamped anchor before the first post-refresh layout", func() {
		ctx := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{Width: 10, Height: 16}, nil }}
		Expect(v.Layout(ctx, bounds)).Error().NotTo(HaveOccurred())
		Expect(router.Focus(v.ID())).To(Succeed())
		rows[0], rows[99] = rows[99], rows[0]
		Expect(v.Refresh()).To(Succeed())
		Expect(key("PageUp")).To(BeTrue())
		Expect(v.rows.first).To(Equal(92))
	})
	ginkgo.It("keeps all four rows at the end beyond float64 integer precision", func() {
		if strconv.IntSize < 64 {
			ginkgo.Skip("requires 64-bit row indices")
		}
		count := int64(1) << 60
		m := &virtualModelFixture{count: int(count), rowID: func(i int) ui.ID { return ui.ID(strconv.Itoa(i)) }, indexOf: func(id ui.ID) (int, bool) { i, err := strconv.Atoi(string(id)); return i, err == nil }}
		v = NewVirtualList("huge", m, DefaultStyle(), nil)
		router = &ui.Router{}
		Expect(router.Register(v)).To(Succeed())
		ctx := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{Width: 10, Height: 16}, nil }}
		c := ui.Constraints{Max: ui.Size{Width: 12, Height: 128}}
		Expect(v.Layout(ctx, c)).Error().NotTo(HaveOccurred())
		Expect(router.Focus(v.ID())).To(Succeed())
		Expect(key("End")).To(BeTrue())
		Expect(v.rows.first).To(Equal(int(count) - 4))
		Expect(key("PageUp")).To(BeTrue())
		Expect(v.rows.first).To(Equal(int(count) - 8))
		Expect(v.ScrollTo(m.RowID(int(count) - 1))).To(Succeed())
		Expect(v.Layout(ctx, c)).Error().NotTo(HaveOccurred())
		Expect(v.rows.first).To(Equal(int(count) - 4))
	})
	ginkgo.It("reveals the bottom of the last row when only part of one row overflows", func() {
		v = NewVirtualList("short", rows[:5], DefaultStyle(), nil)
		router = &ui.Router{}
		Expect(router.Register(v)).To(Succeed())
		layout()
		Expect(router.Focus(v.ID())).To(Succeed())
		Expect(key("End")).To(BeTrue())
		Expect(v.inset).To(BeNumerically("~", 16, 0.001))
		Expect(key("PageUp")).To(BeTrue())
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
