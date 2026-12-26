package widget

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("text box selection layout", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 120, Height: 40}}
	style := DefaultStyle()
	style.Padding = 3
	style.SelectionColor = ui.Color{R: 12, A: 255}
	measure := func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: 10 * float32(len(text)), Height: 16}, nil
	}

	ginkgo.It("paints a reversed selection independently of caret direction and clips it to the viewport", func() {
		state := NewTextState()
		state.SetText("abcdef")
		Expect(state.SetSelection(5, 1)).To(Succeed())
		box := NewInputBox("field", state, style, nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(box.LayoutResolved(&ui.LayoutContext{Measure: measure}, ui.Constraints{Max: ui.Size{Width: 34, Height: 40}}, style)).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		box.Paint(paint)
		commands := paint.Commands()[2:]
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Type).To(Equal(ui.PaintRect))
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 13, Y: 3, Width: 40, Height: 16}))
		Expect(commands[0].Clip).To(HaveValue(Equal(ui.Rect{X: 3, Y: 3, Width: 28, Height: 16})))
		Expect(commands[0].Color).To(Equal(style.SelectionColor))
		Expect(commands[1].Type).To(Equal(ui.PaintText))
		Expect(commands[2].Rect.X).To(Equal(float32(13)))
		box.SetStateMetadata(ui.StateMetadata{})
		paint = ui.NewPaintContext(ui.Point{})
		box.Paint(paint)
		Expect(paint.Commands()[2:]).To(HaveLen(1))
	})

	ginkgo.It("hits shaped grapheme stops inside a ligature and through trailing spaces", func() {
		state := NewTextState()
		state.SetText("fi  ")
		Expect(state.SetSelection(1, 1)).To(Succeed())
		styled := style
		styled.Margin.Left = 11
		box := NewInputBox("field", state, styled, nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		layout := &ui.LayoutContext{
			Measure: func(string, string, float32) (ui.Size, error) {
				return ui.Size{}, errors.New("shaped stops must not measure prefixes")
			},
			Shape: func(text, _ string, _ float32) (ui.TextGeometry, error) {
				Expect(text).To(Equal("fi  "))
				return ui.TextGeometry{
					Size: ui.Size{Width: 22, Height: 16},
					Clusters: []ui.TextCluster{
						{Start: 0, End: 2, Bounds: ui.Rect{Width: 12, Height: 16}},
						{Start: 2, End: 3, Bounds: ui.Rect{X: 12, Height: 16}},
						{Start: 3, End: 4, Bounds: ui.Rect{X: 12, Height: 16}},
					},
					EndCaret: ui.Rect{X: 12, Height: 16},
				}, nil
			},
		}
		Expect(box.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		for i, x := range []float32{0, 6, 12, 17, 22} {
			offset, ok := box.selectionHit(styled.Margin.Left + styled.Padding + x)
			Expect(ok).To(BeTrue())
			Expect(offset).To(Equal(i))
		}
		paint := ui.NewPaintContext(ui.Point{})
		box.Paint(paint)
		area, ok := paint.TextInputArea(box.ID())
		Expect(ok).To(BeTrue())
		Expect(area.Cursor).To(Equal(float32(20)))
	})

	ginkgo.It("maps measured password stops back to whole source graphemes without measuring raw text", func() {
		state := NewTextState()
		state.SetText("a👩🏽‍💻é")
		box := NewPasswordBox("secret", state, style, nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		var measured []string
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			measured = append(measured, text)
			Expect(text).To(BeElementOf("•", "••", "•••"))
			return ui.Size{Width: 12 * float32(utf8.RuneCountInString(text)), Height: 16}, nil
		}}
		Expect(box.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		for i, want := range []int{0, 1, len("a👩🏽‍💻"), len(state.Text())} {
			offset, ok := box.selectionHit(style.Padding + float32(i*12))
			Expect(ok).To(BeTrue())
			Expect(offset).To(Equal(want))
		}
		Expect(measured).To(Equal([]string{"•••", "•", "••"}))
	})

	ginkgo.It("keeps the active edge at the same pixel when a bounded window slides underneath it", func() {
		state := NewTextState()
		state.SetText(strings.Repeat("a", inputWindowMaxBytes+20))
		box := NewInputBox("field", state, style, nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		layout := &ui.LayoutContext{Measure: measure}
		clipped := ui.Constraints{Max: ui.Size{Width: 50, Height: 40}}
		Expect(box.Layout(layout, clipped)).Error().NotTo(HaveOccurred())
		offset, ok := box.selectionHit(25)
		Expect(ok).To(BeTrue())
		Expect(offset).To(Equal(len(state.Text()) - 2))
		Expect(state.SetSelection(len(state.Text()), offset)).To(Succeed())
		Expect(box.Layout(layout, clipped)).Error().NotTo(HaveOccurred())
		after, ok := box.selectionHit(25)
		Expect(ok).To(BeTrue())
		Expect(after).To(Equal(offset))
		paint := ui.NewPaintContext(ui.Point{})
		box.Paint(paint)
		area, ok := paint.TextInputArea(box.ID())
		Expect(ok).To(BeTrue())
		Expect(area.Cursor).To(Equal(float32(26)))
	})

	ginkgo.It("publishes no geometry on measurement failure and refuses stale offsets after a value change", func() {
		state := NewTextState()
		state.SetText("abc")
		box := NewInputBox("field", state, style, nil)
		layout := &ui.LayoutContext{Measure: measure}
		_, ok := box.selectionHit(13)
		Expect(ok).To(BeFalse())
		Expect(box.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(state.SetSelection(0, 0)).To(Succeed())
		failure := errors.New("prefix measurement failed")
		layout.Measure = func(text, path string, size float32) (ui.Size, error) {
			if text == "ab" {
				return ui.Size{}, failure
			}
			return measure(text, path, size)
		}
		wider := style
		wider.Padding = 20
		Expect(box.LayoutResolved(layout, constraints, wider)).Error().To(MatchError(failure))
		offset, ok := box.selectionHit(13)
		Expect(ok).To(BeTrue())
		Expect(offset).To(Equal(1))
		state.SetText("def") // A same-length replacement also invalidates the mapping.
		_, ok = box.selectionHit(13)
		Expect(ok).To(BeFalse())
	})

	ginkgo.DescribeTable("refuses stale pointer placement when measurement changes the value", func(x float32) {
		state := NewTextState()
		state.SetText("abcdef")
		box := NewInputBox("field", state, style, nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		layout := &ui.LayoutContext{Measure: func(text, path string, size float32) (ui.Size, error) {
			state.SetText("x")
			return measure(text, path, size)
		}}
		Expect(box.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventPointerDown, Target: box.ID(), Pointer: ui.Point{X: x}})).To(BeTrue())
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventTextInput, Target: box.ID(), Text: "y"})).To(BeTrue())
		Expect(state.Text()).To(Equal("xy"))
	},
		ginkgo.Entry("at the old end", float32(63)),
		ginkgo.Entry("at an edge that also exists in the new value", float32(3)),
	)

	ginkgo.DescribeTable("refuses invalid pointer offsets after an in-place state replacement at the same revision", func(value string, x float32) {
		state := NewTextState()
		state.SetText("abcdef")
		box := NewInputBox("field", state, style, nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(box.Layout(&ui.LayoutContext{Measure: measure}, constraints)).Error().NotTo(HaveOccurred())

		replacement := NewTextState()
		replacement.SetText(value)
		Expect(replacement.valueRevision).To(Equal(state.valueRevision))
		*state = *replacement
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventPointerDown, Target: box.ID(), Pointer: ui.Point{X: x}})).To(BeTrue())
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventTextInput, Target: box.ID(), Text: "y"})).To(BeTrue())
		Expect(state.Text()).To(Equal(value + "y"))
	},
		ginkgo.Entry("past the new end", "x", float32(63)),
		ginkgo.Entry("inside a new grapheme of a same-length value", "e\u0301abc", float32(13)),
	)

	ginkgo.DescribeTable("clamps obsolete horizontal scroll as the viewport widens", func(value, display string, masked, shaped bool) {
		state := NewTextState()
		state.SetText(value)
		var box ui.Element = NewInputBox("field", state, style, nil)
		if masked {
			box = NewPasswordBox("field", state, style, nil)
		}
		var router ui.Router
		Expect(router.Register(box)).To(Succeed())
		Expect(router.Focus(box.ID())).To(Succeed())
		layout := &ui.LayoutContext{Measure: func(run, _ string, _ float32) (ui.Size, error) {
			Expect(shaped).To(BeFalse())
			Expect(display).To(HavePrefix(run))
			return ui.Size{Width: 10 * float32(utf8.RuneCountInString(run)), Height: 16}, nil
		}}
		if shaped {
			layout.Shape = func(run, _ string, _ float32) (ui.TextGeometry, error) {
				Expect(run).To(Equal(display))
				return ui.TextGeometry{Size: ui.Size{Width: 60, Height: 16}, EndCaret: ui.Rect{X: 40, Height: 16}}, nil
			}
		}
		check := func(width, textX, cursor float32) {
			Expect(box.Layout(layout, ui.Constraints{Max: ui.Size{Width: width, Height: 40}})).Error().NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			box.Paint(paint)
			commands := paint.Commands()[2:]
			Expect(commands).To(HaveLen(2))
			Expect(commands[0].Text).To(Equal(display))
			Expect(commands[0].Rect.X).To(Equal(textX))
			Expect(commands[1].Rect.X).To(Equal(cursor))
			area, ok := paint.TextInputArea(box.ID())
			Expect(ok).To(BeTrue())
			Expect(area.Cursor).To(Equal(cursor))
		}
		check(34, -30, 30)
		check(120, 3, 63)
		check(34, -30, 30)
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowLeft"})).To(BeTrue())
		check(54, -10, 40)
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Home"})).To(BeTrue())
		check(54, 3, 3)
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "End"})).To(BeTrue())
		check(54, -10, 50)
	},
		ginkgo.Entry("plain text", "abcdef", "abcdef", false, false),
		ginkgo.Entry("password", "abcdef", "••••••", true, false),
		ginkgo.Entry("shaped trailing spaces", "abcd  ", "abcd  ", false, true),
	)

	ginkgo.It("previews an IME replacement without selecting or underlining the committed suffix", func() {
		state := NewTextState()
		state.SetText("abcdef")
		Expect(state.SetSelection(4, 1)).To(Succeed())
		box := NewInputBox("field", state, style, nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		box.setPreedit(preedit{text: "XY", start: 1, length: 1})
		Expect(box.LayoutResolved(&ui.LayoutContext{Measure: measure}, constraints, style)).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		box.Paint(paint)
		commands := paint.Commands()[2:]
		Expect(commands).To(HaveLen(4))
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 23, Y: 3, Width: 10, Height: 16}))
		Expect(commands[1].Text).To(Equal("aXYef"))
		Expect(commands[2].Rect).To(Equal(ui.Rect{X: 13, Y: 18, Width: 20, Height: 1}))
		Expect(commands[3].Rect.X).To(Equal(float32(23)))
		Expect(state.Text()).To(Equal("abcdef"))
		_, hit := box.selectionHit(23)
		Expect(hit).To(BeFalse(), "a preview has no committed hit geometry")
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(4))
		Expect(active).To(Equal(1))
	})
})
