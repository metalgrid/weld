package window

import (
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type documentPlatform struct{ replaceRootPlatform }

func (p *documentPlatform) MeasureText(text, _ string, _ float32) (ui.Size, error) {
	return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 10, Height: 16}, nil
}

var _ = Describe("Document navigation", func() {
	It("discards queued document input on explicit IME cancellation", func() {
		p := &documentPlatform{replaceRootPlatform{size: testViewport, focus: true, shapeErr: ui.ErrTextShapeUnsupported}}
		state := new(widget.DocumentState)
		area := widget.NewTextArea("note", state, widget.DefaultStyle(), nil)
		w, err := newWindow(p, area)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(area.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "pending"}})).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Escape"}})).To(Succeed())
		intent := ui.TextInputIntent{Owner: area.ID(), Mode: ui.TextInputText}
		Expect(p.intentChanges).To(Equal([]ui.TextInputIntent{intent, {}, intent}))
		Expect(state.CanUndo()).To(BeFalse())
	})
	It("retires the composing session when an application replaces the document", func() {
		p := &replaceRootPlatform{size: testViewport, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		state := new(widget.DocumentState)
		state.SetText("first")
		area := widget.NewTextArea("note", state, widget.DefaultStyle(), nil)
		w, err := newWindow(p, ui.NewSpaced(area, ui.Edges{}, ui.Edges{}))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(area.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "pending"}})).To(Succeed())
		Expect(w.preeditOwner).To(Equal(area.ID()))
		state.SetText("next")
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.preeditOwner).To(BeEmpty())
		intent := ui.TextInputIntent{Owner: area.ID(), Mode: ui.TextInputText}
		Expect(p.intentChanges).To(Equal([]ui.TextInputIntent{intent, {}, intent}))
		Expect(state.Text()).To(Equal("next"))
	})
	It("reflows a wrapped editor before navigation in the same event batch", func() {
		p := &documentPlatform{replaceRootPlatform{size: ui.Size{Width: 200, Height: 80}, focus: true, shapeErr: ui.ErrTextShapeUnsupported}}
		state := new(widget.DocumentState)
		style := widget.DefaultStyle()
		style.Padding = 0
		area := widget.NewTextArea("note", state, style, nil)
		w, err := newWindow(p, ui.NewSpaced(area, ui.Edges{}, ui.Edges{}))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(area.ID())).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		selection := func() [2]int { anchor, active := state.Selection(); return [2]int{anchor, active} }
		key := func(key ui.Key) {
			Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: key}})).To(Succeed())
		}
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Text: "abcdefghij"}})).To(Succeed())
		p.size.Width = 41
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true})).To(Succeed())
		key("Home")
		Expect(selection()).To(Equal([2]int{8, 8}))
		key("ArrowUp")
		Expect(selection()).To(Equal([2]int{4, 4}))
		key("End")
		Expect(selection()).To(Equal([2]int{8, 8}))
		key("Home")
		Expect(selection()).To(Equal([2]int{4, 4}))
		key("Enter")
		key("End")
		Expect(state.Text()).To(Equal("abcd\nefghij"))
		Expect(selection()).To(Equal([2]int{9, 9}))
	})
})
