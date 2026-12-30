package window

import (
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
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
	It("does not activate a newly opened layer on a held Enter", func() {
		s := widget.DefaultStyle()
		base := widget.NewButton("opener", "Open", s, func() { _, err := host.Show("dialog"); Expect(err).NotTo(HaveOccurred()) })
		target := widget.NewButton("target", "Accept", s, func() { calls++ })
		host = widget.NewOverlayHost("host", base, widget.Overlay{ID: "dialog", Content: target})
		Expect(w.replaceRoot(host)).To(Succeed())
		Expect(w.router.Focus(base.ID())).To(Succeed())
		key("Enter")
		Expect(w.router.Focused()).To(Equal(target.ID()))
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Enter"}, Repeat: true})).To(Succeed())
		Expect(calls).To(BeZero())
		key("Enter")
		Expect(calls).To(Equal(1))
	})
	It("marks its own window dirty even from a sibling's callback", func() {
		w.dirty, w.layoutDirty = false, false
		h, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		Expect(w.dirty && w.layoutDirty).To(BeTrue())
		w.dirty, w.layoutDirty = false, false
		Expect(h.Close()).To(BeTrue())
		Expect(w.dirty && w.layoutDirty).To(BeTrue())
	})
	It("discards a dequeued commit and sends cancellation to the original editor", func() {
		base := newApplicationInputEditor()
		state := widget.NewTextState()
		host = widget.NewOverlayHost("host", base, widget.Overlay{ID: "edit", Content: widget.NewInputBox("new", state, widget.DefaultStyle(), nil)})
		Expect(w.replaceRoot(host)).To(Succeed())
		Expect(w.router.Focus(base.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "draft"}})).To(Succeed())
		Expect(host.Show("edit")).Error().NotTo(HaveOccurred())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Text: "stale"}})).To(Succeed())
		Expect(state.Text()).To(BeEmpty())
		Expect(base.edits).To(HaveLen(2))
		Expect(base.edits[1].Text).To(BeEmpty())
		Expect(w.router.Focused()).To(Equal(ui.ID("new")))
	})
	It("preserves base focus across a second opening from pointer cancellation", func() {
		var nested *widget.OverlayHandle
		hook := &testElement{id: "hook", event: func(_ *ui.EventContext, e ui.Event) bool {
			if e.Type == ui.EventPointerCancel {
				var err error
				nested, err = host.Show("second")
				Expect(err).NotTo(HaveOccurred())
			}
			return true
		}}
		base := widget.NewButton("base", "Open", widget.DefaultStyle(), nil)
		host = widget.NewOverlayHost("host", base, widget.Overlay{ID: "first", Content: hook}, widget.Overlay{ID: "second", Content: widget.NewLabel("busy", "Busy", widget.DefaultStyle())})
		Expect(w.replaceRoot(host)).To(Succeed())
		Expect(w.router.Focus(base.ID())).To(Succeed())
		first := open("first")
		Expect(w.route(ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: 5, Y: 5}})).To(Succeed())
		Expect(first.Close()).To(BeTrue())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(nested.Close()).To(BeTrue())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.router.Focused()).To(Equal(base.ID()))
	})
	It("retires openings created by shutdown cleanup", func() {
		var late *widget.OverlayHandle
		hook := &testElement{id: "hook", event: func(_ *ui.EventContext, e ui.Event) bool {
			if e.Type == ui.EventPointerCancel {
				var err error
				late, err = host.Show("second")
				Expect(err).NotTo(HaveOccurred())
			}
			return true
		}}
		host = widget.NewOverlayHost("host", hook, widget.Overlay{ID: "second", Content: widget.NewLabel("busy", "Busy", widget.DefaultStyle())})
		Expect(w.replaceRoot(host)).To(Succeed())
		p.send(ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: 5, Y: 5}})
		p.quit()
		Expect(w.run()).To(Succeed())
		Expect(late).NotTo(BeNil())
		Expect(late.Open()).To(BeFalse())
	})
	It("rejects a stale accessible activation before reconciliation", func() {
		s := widget.DefaultStyle()
		base := widget.NewButton("base", "Open", s, func() { calls++ })
		host = widget.NewOverlayHost("host", base, widget.Overlay{ID: "first", Content: widget.NewLabel("busy", "Busy", s)})
		Expect(w.replaceRoot(host)).To(Succeed())
		w.a11y = &windowAccessibility{transport: &accessibilityProbe{}, handoff: semantics.NewActionHandoff(p.Wake)}
		Expect(host.Show("first")).Error().NotTo(HaveOccurred())
		Expect(w.applyAccessibilityAction(semantics.Node{ID: base.ID(), Role: semantics.RoleButton}, semantics.ActionActivate)).To(BeFalse())
		Expect(calls).To(BeZero())
	})
	It("rejects sharing a host between windows without retiring the first window", func() {
		h := open("first")
		_, err := newWindow(&fakePlatform{size: testViewport}, host)
		Expect(err).To(HaveOccurred())
		Expect(h.Open()).To(BeTrue())
	})
	It("suppresses Enter repeats when a posted callback opens a layer", func() {
		s := widget.DefaultStyle()
		base := widget.NewButton("opener", "Open", s, func() { Expect(w.Post(func() error { _, err := host.Show("dialog"); return err })).To(Succeed()) })
		target := widget.NewButton("target", "Accept", s, func() { calls++ })
		host = widget.NewOverlayHost("host", base, widget.Overlay{ID: "dialog", Content: target})
		Expect(w.replaceRoot(host)).To(Succeed())
		Expect(w.router.Focus(base.ID())).To(Succeed())
		key("Enter")
		Expect(w.routeNative(sdl3.EventResult{Wake: true})).To(Succeed())
		Expect(w.router.Focused()).To(Equal(target.ID()))
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Enter"}, Repeat: true})).To(Succeed())
		Expect(calls).To(BeZero())
	})
	DescribeTable("drops text when a canceled press changes layers", func(inline bool) {
		s := widget.DefaultStyle()
		state := widget.NewTextState()
		hook := &inputParent{testElement: &testElement{id: "hook", event: func(_ *ui.EventContext, e ui.Event) bool {
			if e.Type == ui.EventPointerCancel {
				Expect(host.Show("second")).Error().NotTo(HaveOccurred())
			}
			return true
		}}}
		var old ui.Element = widget.NewInputBox("old", widget.NewTextState(), s, nil)
		if inline {
			old = widget.NewTable("old", []widget.TableColumn{{ID: "name", Editable: true}}, tableSource{"a"}, s, widget.TableOptions{Commit: func(widget.TableCell, string) error { return nil }})
		}
		host = widget.NewOverlayHost("host", ui.NewStack("base", old, hook), widget.Overlay{ID: "second", Content: widget.NewInputBox("new", state, s, nil)})
		Expect(w.replaceRoot(host)).To(Succeed())
		Expect(w.router.Focus("old")).To(Succeed())
		if inline {
			Expect(old.(*widget.Table).BeginEdit(widget.TableCell{Row: "a", Column: "name"})).To(Succeed())
		}
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventPointerDown, Target: "hook", Pointer: ui.Point{X: 5, Y: 5}})).To(Succeed())
		hook.state.Disabled = true
		w.invalidate()
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Text: "stale"}})).To(Succeed())
		Expect(w.router.Focused()).To(Equal(ui.ID("new")))
		Expect(state.Text()).To(BeEmpty())
	}, Entry("during reconciliation", false), Entry("during inline editor layout", true))
	It("tracks hosts through spacing and still rejects nested hosts", func() {
		s := widget.DefaultStyle()
		anchor := widget.NewAnchor("absent", widget.NewLabel("unused", "", s))
		h := widget.NewOverlayHost("wrapped", widget.NewLabel("content", "", s), widget.Overlay{ID: "help", Anchor: anchor, Content: widget.NewLabel("more", "", s)})
		wrapped := ui.NewSpaced(h, ui.Edges{}, ui.Edges{})
		Expect(w.replaceRoot(wrapped)).To(Succeed())
		handle, err := h.Show("help")
		Expect(err).NotTo(HaveOccurred())
		Expect(w.draw(testViewport)).To(BeTrue())
		Expect(handle.Open()).To(BeFalse())
		Expect(w.replaceRoot(ui.NewColumn("nested", wrapped))).To(HaveOccurred())
	})
	It("silently retires handles only after a successful root replacement", func() {
		h := open("first")
		Expect(w.replaceRoot(ui.NewColumn("duplicate", widget.NewLabel("duplicate", "", widget.DefaultStyle())))).To(HaveOccurred())
		Expect(h.Open()).To(BeTrue())
		Expect(w.replaceRoot(widget.NewLabel("other", "", widget.DefaultStyle()))).To(Succeed())
		Expect(h.Open()).To(BeFalse())
	})
})
