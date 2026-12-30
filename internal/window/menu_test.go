package window

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Context gestures", func() {
	var w *window
	var host *widget.OverlayHost
	var clicks int
	BeforeEach(func() {
		clicks = 0
		s := widget.DefaultStyle()
		anchor := widget.NewAnchor("anchor", widget.NewButton("source", "Open", s, func() { clicks++ }))
		host = widget.NewOverlayHost("root", anchor, widget.Overlay{ID: "actions", Anchor: anchor, Context: true, Content: widget.NewButton("action", "Go", s, func() { clicks++ })})
		var err error
		w, err = newWindow(&fakePlatform{size: testViewport, focus: true, shapeErr: ui.ErrTextShapeUnsupported}, host)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus("source")).To(Succeed())
	})
	send := func(result sdl3.EventResult) { GinkgoHelper(); Expect(w.routeNative(result)).To(Succeed()) }
	It("consumes the entire right click before the first frame and restores focus", func() {
		for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
			send(sdl3.EventResult{Event: ui.Event{Type: kind, Pointer: ui.Point{X: 5, Y: 5}}, PointerButton: sdl3.PointerButton{Button: uint8(sdl.ButtonRight)}})
		}
		Expect(clicks).To(BeZero())
		Expect(w.router.Focused()).To(Equal(ui.ID("action")))
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Escape"}})
		Expect(w.router.Focused()).To(Equal(ui.ID("source")))
	})
	DescribeTable("opens at the focused descendant", func(key ui.Key, mods sdl.Keymod) {
		r := sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: key}, Modifiers: mods}
		r.Repeat = true
		send(r)
		Expect(w.modal()).To(BeFalse())
		r.Repeat = false
		send(r)
		Expect(w.router.Focused()).To(Equal(ui.ID("action")))
	}, Entry("menu", ui.Key("Menu"), sdl.Keymod(0)), Entry("application", ui.Key("Application"), sdl.Keymod(0)), Entry("shift F10", ui.Key("F10"), sdl.KeymodLShift))
	It("retires a right-click opening but not explicit ShowAt after scrolling the anchor away", func() {
		s := widget.DefaultStyle()
		s.Padding = 6
		anchor := widget.NewAnchor("anchor", widget.NewButton("source", "Open", s, nil))
		spacer := &testElement{id: "space", layout: func(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
			return ui.Size{Width: 80, Height: 500}.Constrain(c), nil
		}}
		scroll := widget.NewScrollView("view", ui.NewColumn("body", anchor, spacer), s)
		closed := 0
		h := widget.NewOverlayHost("root", scroll, widget.Overlay{ID: "menu", Content: widget.NewButton("pick", "Pick", s, nil), Context: true, Anchor: anchor, OnDismiss: func() { closed++ }})
		Expect(w.replaceRoot(h)).To(Succeed())
		p := ui.Point{X: 9, Y: 9}
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown, Pointer: p}, PointerButton: sdl3.PointerButton{Button: uint8(sdl.ButtonRight)}})
		Expect(w.modal()).To(BeTrue())
		scroll.SetOffset(ui.Point{Y: 200})
		w.invalidate()
		Expect(w.draw(testViewport)).To(BeTrue())
		Expect(w.modal()).To(BeFalse())
		Expect(closed).To(Equal(1))
		explicit, err := h.ShowAt("menu", p)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.draw(testViewport)).To(BeTrue())
		Expect(explicit.Open()).To(BeTrue())
	})
	It("keeps context gestures local to their window even with matching IDs", func() {
		s := widget.DefaultStyle()
		a := widget.NewAnchor("anchor", widget.NewButton("source", "Other", s, nil))
		h := widget.NewOverlayHost("root", a, widget.Overlay{ID: "actions", Anchor: a, Context: true, Content: widget.NewButton("action", "Go", s, nil)})
		other, err := newWindow(&fakePlatform{size: testViewport, focus: true, shapeErr: ui.ErrTextShapeUnsupported}, h)
		Expect(err).NotTo(HaveOccurred())
		Expect(other.router.Focus("source")).To(Succeed())
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Menu"}})
		Expect(w.modal()).To(BeTrue())
		Expect(other.modal()).To(BeFalse())
		Expect(other.router.Focused()).To(Equal(ui.ID("source")))
	})
	It("does not toggle the restored checkbox on repeated Space after closing a layer", func() {
		s := widget.DefaultStyle()
		check := widget.NewCheckbox("source", "Pin", widget.NewCheckboxState(), s, func(bool) { clicks++ })
		var current *widget.OverlayHandle
		action := widget.NewCheckbox("action", "Pin", widget.NewCheckboxState(), s, func(bool) { current.Close() })
		h := widget.NewOverlayHost("root", check, widget.Overlay{ID: "actions", Content: action})
		Expect(w.replaceRoot(h)).To(Succeed())
		Expect(w.router.Focus("source")).To(Succeed())
		var err error
		current, err = h.Show("actions")
		Expect(err).NotTo(HaveOccurred())
		Expect(w.syncTextInput()).To(Succeed())
		space := sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Space"}}
		send(space)
		Expect(current.Open()).To(BeFalse())
		Expect(w.router.Focused()).To(Equal(ui.ID("source")))
		space.Repeat = true
		send(space)
		Expect(clicks).To(BeZero())
		space.Repeat = false
		send(space)
		Expect(clicks).To(Equal(1))
	})
	It("opens after a layout-only Tab", func() {
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"}})
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Menu"}})
		Expect(w.modal()).To(BeTrue())
	})
	It("does not open for an obscured anchor", func() {
		s := widget.DefaultStyle()
		a := widget.NewAnchor("behind", widget.NewButton("source", "Open", s, nil))
		h := widget.NewOverlayHost("root", ui.NewStack("stack", a, widget.NewButton("cover", "Cover", s, nil)), widget.Overlay{ID: "menu", Content: widget.NewButton("action", "Go", s, nil), Context: true, Anchor: a})
		Expect(w.replaceRoot(h)).To(Succeed())
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: 1, Y: 1}}, PointerButton: sdl3.PointerButton{Button: uint8(sdl.ButtonRight)}})
		Expect(w.modal()).To(BeFalse())
	})
	It("lets the focused control consume the gesture first", func() {
		source := &testElement{id: "source", event: func(_ *ui.EventContext, e ui.Event) bool {
			if e.Key == "F10" {
				clicks++
				return true
			}
			return false
		}}
		a := widget.NewAnchor("anchor", source)
		h := widget.NewOverlayHost("root", a, widget.Overlay{ID: "menu", Content: widget.NewButton("action", "Go", widget.DefaultStyle(), nil), Context: true, Anchor: a})
		Expect(w.replaceRoot(h)).To(Succeed())
		Expect(w.router.Focus("source")).To(Succeed())
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "F10"}, Modifiers: sdl.KeymodLShift})
		Expect(clicks).To(Equal(1))
		Expect(w.modal()).To(BeFalse())
	})
	It("consumes repeats and release after a keyboard opening", func() {
		s := widget.DefaultStyle()
		a := widget.NewAnchor("anchor", widget.NewButton("source", "Open", s, nil))
		target := &testElement{id: "target", event: func(_ *ui.EventContext, e ui.Event) bool {
			if e.Key == "Menu" {
				clicks++
			}
			return false
		}}
		h := widget.NewOverlayHost("root", a, widget.Overlay{ID: "menu", Content: target, InitialFocus: "target", Context: true, Anchor: a})
		Expect(w.replaceRoot(h)).To(Succeed())
		Expect(w.router.Focus("source")).To(Succeed())
		r := sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Menu"}}
		send(r)
		Expect(w.router.Focused()).To(Equal(ui.ID("target")))
		r.Repeat = true
		send(r)
		r.Event.Type = ui.EventKeyUp
		r.Repeat = false
		send(r)
		Expect(clicks).To(BeZero())
	})
	It("ignores other chords", func() {
		send(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "F10"}, Modifiers: sdl.KeymodLShift | sdl.KeymodLCtrl})
		Expect(w.modal()).To(BeFalse())
	})
})
