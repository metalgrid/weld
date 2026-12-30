package window

import (
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Window overlay scope", func() {
	var w *window
	var host *widget.OverlayHost
	var p *fakePlatform
	var calls int
	BeforeEach(func() {
		calls = 0
		p = &fakePlatform{size: testViewport, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		style := widget.DefaultStyle()
		button := func(id ui.ID) *widget.Button { return widget.NewButton(id, string(id), style, nil) }
		host = widget.NewOverlayHost("root", widget.NewInputBox("edit", widget.NewTextState(), style, nil),
			widget.Overlay{ID: "first", Content: ui.NewColumn("panel", button("yes"), button("no")), InitialFocus: "no"},
			widget.Overlay{ID: "second", Content: button("ok")},
			widget.Overlay{ID: "busy", Content: widget.NewLabel("text", "Busy", style), CanDismiss: func() bool { return false }})
		var err error
		w, err = newWindow(p, host)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus("edit")).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
	})
	open := func(id ui.ID) *widget.OverlayHandle {
		h, err := host.Show(id)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.syncTextInput()).To(Succeed())
		return h
	}
	key := func(k ui.Key) {
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: k}})).To(Succeed())
	}
	It("restores each layer's actual focus and never revives old composition", func() {
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "draft"}})).To(Succeed())
		Expect(w.preeditOwner).To(Equal(ui.ID("edit")))
		h := open("first")
		Expect(w.router.Focused()).To(Equal(ui.ID("no")))
		Expect(p.intent).To(BeZero())
		key("Tab")
		Expect(w.router.Focused()).To(Equal(ui.ID("yes")))
		inner := open("second")
		Expect(w.router.Focused()).To(Equal(ui.ID("ok")))
		key("Escape")
		Expect(inner.Open()).To(BeFalse())
		Expect(w.router.Focused()).To(Equal(ui.ID("yes")))
		key("Escape")
		Expect(h.Open()).To(BeFalse())
		Expect(w.router.Focused()).To(Equal(ui.ID("edit")))
		Expect(p.intent.Owner).To(Equal(ui.ID("edit")))
		Expect(w.preeditOwner).To(BeEmpty())
	})
	It("blocks both lower shortcut scopes even with no focused control", func() {
		w.appCommands = new(shortcut.Registry)
		for i, r := range []*shortcut.Registry{&w.commands, w.appCommands} {
			Expect(r.Register(shortcut.Command{ID: "demo", Shortcut: []string{"F1", "F2"}[i], Execute: func() { calls++ }}, false)).To(Succeed())
		}
		h := open("busy")
		key("F1")
		key("F2")
		key("Escape")
		Expect(h.Open()).To(BeTrue())
		Expect(calls).To(BeZero())
		Expect(h.Close()).To(BeTrue())
		key("F1")
		key("F2")
		Expect(calls).To(Equal(2))
	})
	It("rejects hosts nested below a window root", func() {
		_, err := newWindow(p, ui.NewColumn("outer", widget.NewOverlayHost("nested", widget.NewLabel("child", "", widget.DefaultStyle()))))
		Expect(err).To(HaveOccurred())
	})
	It("does not deliver the repeat of an Escape that dismissed the upper layer", func() {
		lower := open("first")
		upper := open("second")
		key("Escape")
		Expect(upper.Open()).To(BeFalse())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Escape"}, Repeat: true})).To(Succeed())
		Expect(lower.Open()).To(BeTrue())
	})
	It("does not execute a window command if Enabled opens and closes an empty scope", func() {
		w.router.Blur()
		Expect(w.commands.Register(shortcut.Command{ID: "test", Shortcut: "F1", Enabled: func() bool {
			h, err := host.Show("busy")
			Expect(err).NotTo(HaveOccurred())
			Expect(h.Close()).To(BeTrue())
			return true
		}, Execute: func() { calls++ }}, false)).To(Succeed())
		key("F1")
		Expect(calls).To(BeZero())
	})
	It("silently retires handles only after a successful root replacement", func() {
		h := open("first")
		Expect(w.replaceRoot(ui.NewColumn("duplicate", widget.NewLabel("duplicate", "", widget.DefaultStyle())))).To(HaveOccurred())
		Expect(h.Open()).To(BeTrue())
		Expect(w.replaceRoot(widget.NewLabel("other", "", widget.DefaultStyle()))).To(Succeed())
		Expect(h.Open()).To(BeFalse())
	})
})
