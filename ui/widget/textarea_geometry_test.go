package widget

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func areaMetrics(text, _ string, _ float32) (ui.Size, error) {
	return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 6, Height: 12}, nil
}

var _ = ginkgo.Describe("Multiline geometry", func() {
	var state DocumentState
	var area *TextArea
	var ctx *ui.LayoutContext
	var limits ui.Constraints
	ginkgo.BeforeEach(func() {
		state = DocumentState{}
		style := DefaultStyle()
		style.Padding = 0
		area = NewTextArea("page", &state, style, nil)
		area.SetStateMetadata(ui.StateMetadata{Focus: true})
		ctx = &ui.LayoutContext{Measure: areaMetrics}
		limits = ui.Constraints{Max: ui.Size{Width: 60, Height: 36}}
	})
	layout := func() *ui.PaintContext {
		_, err := area.Layout(ctx, limits)
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{X: 3, Y: 7})
		area.Paint(paint)
		return paint
	}
	ginkgo.It("keeps a stationary routed press collapsed across fractional translations", func() {
		area.SetWrap(false)
		state.SetText(strings.Repeat("x", 100))
		Expect(state.SetSelection(0, 0)).To(Succeed())
		area.defaultStyle.Padding = 20
		root := ui.NewSpaced(ui.NewSpaced(area, ui.Edges{Left: .1}, ui.Edges{}), ui.Edges{Left: 1000}, ui.Edges{})
		size := ui.Size{Width: 1100.1, Height: 70}
		var router ui.Router
		Expect(router.Register(root)).To(Succeed())
		for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
			_, err := root.Layout(ctx, ui.Constraints{Min: size, Max: size})
			Expect(err).NotTo(HaveOccurred())
			Expect(router.Route(ui.Event{Target: area.ID(), Type: kind, Pointer: ui.Point{X: 1098, Y: 26}})).To(BeTrue())
		}
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(10))
		Expect(active).To(Equal(anchor))
	})
	ginkgo.It("does not extend a stationary press when caret reveal scrolls the viewport", func() {
		area.SetWrap(false)
		state.SetText(strings.Repeat("x", 100))
		Expect(state.SetSelection(0, 0)).To(Succeed())
		area.defaultStyle.Padding = 20
		limits.Max = ui.Size{Width: 100, Height: 70}
		layout()
		p := ui.Point{X: 98, Y: 26}
		Expect(area.HandleEvent(nil, ui.Event{Target: area.ID(), Type: ui.EventPointerDown, Pointer: p})).To(BeTrue())
		layout()
		Expect(area.HandleEvent(nil, ui.Event{Target: area.ID(), Type: ui.EventPointerUp, Pointer: p})).To(BeTrue())
		anchor, active := state.Selection()
		Expect(active).To(Equal(anchor))
		Expect(active).To(BeNumerically("<=", 10))
	})
	ginkgo.It("preserves a distant unwrapped column across a short line", func() {
		area.SetWrap(false)
		long := strings.Repeat("x", 600)
		state.SetText(long + "\nx\n" + long)
		Expect(state.SetSelection(360, 360)).To(Succeed())
		layout()
		area.moveVertical(1, false, false)
		layout()
		area.moveVertical(1, false, false)
		_, active := state.Selection()
		Expect(active).To(Equal(603 + 360))
	})
	ginkgo.It("starts a new preferred column after programmatic movement", func() {
		state.SetText("abcdef\nabcdef\nabcdef")
		Expect(state.SetSelection(5, 5)).To(Succeed())
		layout()
		area.moveVertical(1, false, false)
		Expect(state.SetSelection(8, 8)).To(Succeed())
		layout()
		area.moveVertical(1, false, false)
		_, active := state.Selection()
		Expect(active).To(Equal(15))
	})
	ginkgo.It("underlines the entire grapheme when composition joins the committed prefix", func() {
		state.SetText("e")
		area.setAreaPreedit(preedit{text: "\u0301"})
		paint := layout()
		Expect(paint.Commands()).To(ContainElement(And(HaveField("Type", ui.PaintRect), HaveField("Rect", ui.Rect{X: 3, Y: 18, Width: 12, Height: 1}))))
	})
	ginkgo.It("uses the nearest page destination when a full page does not remain", func() {
		selection := func() [2]int { anchor, active := state.Selection(); return [2]int{anchor, active} }
		state.SetText("abc\na\nabc\ndef\nabc")
		Expect(state.SetSelection(6, 6)).To(Succeed())
		layout()
		area.moveVertical(-1, true, false)
		Expect(selection()).To(Equal([2]int{0, 0}))
		layout()
		area.moveVertical(1, true, false)
		Expect(selection()).To(Equal([2]int{10, 10}))
		layout()
		area.moveVertical(1, true, false)
		Expect(selection()).To(Equal([2]int{14, 14}))
	})
	ginkgo.It("uses file theme geometry, selection color and the native text cursor", func() {
		files := fstest.MapFS{"base.css": {Data: []byte("text-area { width: 52px; height: 34px; padding: 2px 3px 4px 5px; } text-area::part(selection) { background-color: #285d78; }")}, "light.css": {}, "dark.css": {}}
		_, err := LoadThemeFS(files, "base.css", "light.css", "dark.css", area)
		Expect(err).NotTo(HaveOccurred())
		state.SetText("ab\ncd")
		Expect(state.SetSelection(0, 4)).To(Succeed())
		paint := layout()
		Expect(area.frame.view).To(Equal(ui.Rect{X: 5, Y: 2, Width: 44, Height: 28}))
		Expect(area.CursorAt(ui.Point{X: 1, Y: 1})).To(Equal(ui.CursorText))
		Expect(paint.Commands()).To(ContainElement(HaveField("Color", ui.Color{R: 40, G: 93, B: 120, A: 255})))
		candidate, ok := paint.TextInputArea(area.ID())
		Expect(ok).To(BeTrue())
		Expect(candidate.Bounds.Y).To(Equal(float32(21)))
		Expect(candidate.Cursor).To(Equal(float32(14)))
	})
	ginkgo.It("does not shape every grapheme in a distant unwrapped range", func() {
		area.SetWrap(false)
		state.SetText(strings.Repeat("X", 100000))
		calls := 0
		ctx.Measure = func(text, font string, size float32) (ui.Size, error) {
			calls++
			if len(text) > 256 {
				return ui.Size{}, errors.New("oversized text")
			}
			return areaMetrics(text, font, size)
		}
		paint := layout()
		Expect(len(paint.Commands())).To(BeNumerically("<", 10))
		Expect(calls).To(BeNumerically("<", 1024))
		candidate, ok := paint.TextInputArea(area.ID())
		Expect(ok).To(BeTrue())
		Expect(candidate.Cursor).To(BeNumerically("~", 62, 0.1))
	})
	ginkgo.It("does not commit a stale preedit after the application changes selection", func() {
		state.SetText("original")
		area.HandleEvent(nil, ui.Event{Target: area.ID(), Type: ui.EventTextEditing, Text: "pending"})
		Expect(state.SetSelection(0, 0)).To(Succeed())
		area.HandleEvent(nil, ui.Event{Target: area.ID(), Type: ui.EventTextInput, Text: "stale"})
		Expect(state.Text()).To(Equal("original"))
	})
	ginkgo.It("keeps the previous geometry when shaping fails", func() {
		state.SetText("old")
		before := layout().Commands()
		ctx.Shape = func(string, string, float32) (ui.TextGeometry, error) {
			return ui.TextGeometry{}, errors.New("shape failed")
		}
		state.SetText("replacement")
		_, err := area.Layout(ctx, limits)
		Expect(err).To(MatchError("shape failed"))
		paint := ui.NewPaintContext(ui.Point{X: 3, Y: 7})
		area.Paint(paint)
		Expect(paint.Commands()).To(Equal(before))
	})
})

func BenchmarkAreaEditLayout(b *testing.B) {
	for _, test := range []struct {
		name, text string
		wrap       bool
	}{
		{"10000-lines", strings.Repeat("Report: completed.\n", 10000), true},
		{"100000-byte-line", strings.Repeat("A", 100000), false},
		{"100000-byte-wrapped", strings.Repeat("A", 100000), true},
	} {
		b.Run(test.name, func(b *testing.B) {
			var doc DocumentState
			doc.SetText(test.text)
			area := NewTextArea("page", &doc, DefaultStyle(), nil)
			area.SetWrap(test.wrap)
			ctx := &ui.LayoutContext{Measure: areaMetrics}
			limits := ui.Constraints{Max: ui.Size{Width: 640, Height: 360}}
			b.ReportAllocs()
			n := 0
			for b.Loop() {
				end := len(doc.Text())
				doc.replace(end-n%2, end, []string{"x", ""}[n%2])
				n++
				if _, err := area.Layout(ctx, limits); err != nil {
					b.Fatal(err)
				}
				paint := ui.NewPaintContext(ui.Point{})
				area.Paint(paint)
				if len(paint.Commands()) > 100 {
					b.Fatal("unexpected offscreen paint")
				}
			}
		})
	}
}
