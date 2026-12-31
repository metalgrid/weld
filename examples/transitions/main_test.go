package main

import (
	"errors"
	"testing"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSignalStudio(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Signal Studio")
}

var _ = Describe("Signal Studio", func() {
	It("keeps the specimens' hit bounds while entering and interrupting interaction states", func() {
		a := openStudio(false, nil)
		frame := a.frame(windowWidth, windowHeight)
		spectrum := a.bounds(frame, "spectrum")
		afterglow := a.bounds(frame, "afterglow")
		point := ui.Point{X: spectrum.X + spectrum.Width/2, Y: spectrum.Y + spectrum.Height/2}
		button := a.nodes["spectrum"].(*widget.Button)
		Expect(button.TabStop()).To(BeTrue())
		Expect(a.router.Focus("spectrum")).To(Succeed())
		Expect(button.StateMetadata()).To(Equal(ui.StateMetadata{Focus: true}))

		a.pointer(ui.EventPointerMove, point)
		Expect(button.StateMetadata()).To(Equal(ui.StateMetadata{Focus: true, Hover: true}))
		a.pointer(ui.EventPointerDown, point)
		Expect(button.StateMetadata().Active).To(BeTrue())
		pressed := a.frame(windowWidth, windowHeight)
		Expect(a.bounds(pressed, "spectrum")).To(Equal(spectrum))
		Expect(a.bounds(pressed, "afterglow")).To(Equal(afterglow))

		a.pointer(ui.EventPointerMove, ui.Point{})
		a.pointer(ui.EventPointerUp, ui.Point{})
		Expect(button.StateMetadata()).To(Equal(ui.StateMetadata{Focus: true}))
		Expect(a.name("status")).To(Equal("Ready to probe."))

		a.activate("spectrum")
		Expect(a.name("status")).To(Equal("Spectrum activated."))
		Expect(a.bounds(a.frame(windowWidth, windowHeight), "spectrum")).To(Equal(spectrum))
	})

	It("switches the retained specimen's palette and keeps keyboard focus", func() {
		a := openStudio(false, nil)
		a.frame(windowWidth, windowHeight)
		spectrum := a.nodes["spectrum"]
		tide, err := a.studio.theme.HostStyle(spectrum)
		Expect(err).NotTo(HaveOccurred())
		Expect(tide.Gradient).NotTo(BeNil())
		Expect(a.name("palette")).To(Equal("Palette: Tide"))

		a.activate("palette")
		ember, err := a.studio.theme.HostStyle(spectrum)
		Expect(err).NotTo(HaveOccurred())
		Expect(ember.Gradient).NotTo(BeNil())
		Expect(ember.Gradient).NotTo(Equal(tide.Gradient))
		Expect(a.router.Focused()).To(Equal(ui.ID("palette")))
		Expect(a.name("palette")).To(Equal("Palette: Ember"))

		a.activate("palette")
		back, err := a.studio.theme.HostStyle(spectrum)
		Expect(err).NotTo(HaveOccurred())
		Expect(back.Gradient).To(Equal(tide.Gradient))
	})

	It("reflects startup motion and only changes the caption after the window accepts a toggle", func() {
		a := openStudio(true, func(bool) error { return errors.New("window closed") })
		a.frame(windowWidth, windowHeight)
		Expect(a.name("motion")).To(Equal("Motion: Reduced"))
		a.activate("motion")
		Expect(a.name("motion")).To(Equal("Motion: Reduced"))
		Expect(a.name("status")).To(Equal("Could not change motion."))

		var changes []bool
		a = openStudio(true, func(reduced bool) error {
			changes = append(changes, reduced)
			return nil
		})
		a.frame(windowWidth, windowHeight)
		a.activate("motion")
		Expect(changes).To(Equal([]bool{false}))
		Expect(a.name("motion")).To(Equal("Motion: Full"))
		a.activate("motion")
		Expect(changes).To(Equal([]bool{false, true}))
		Expect(a.name("motion")).To(Equal("Motion: Reduced"))
	})

	It("shrinks the specimens and keeps both controls reachable in a short window", func() {
		a := openStudio(false, nil)
		wide := a.frame(windowWidth, windowHeight)
		compact := a.frame(320, 320)
		for _, id := range []ui.ID{"spectrum", "afterglow"} {
			full, small := a.bounds(wide, id), a.bounds(compact, id)
			Expect(small.Width).To(BeNumerically("<", full.Width))
			Expect(small.Height).To(Equal(full.Height))
		}
		a.frame(320, 220)
		view := a.root.(*widget.ScrollView)
		Expect(view.TabStop()).To(BeTrue())
		view.SetOffset(ui.Point{Y: 1000})
		short := a.frame(320, 220)
		for _, id := range []ui.ID{"palette", "motion"} {
			bounds := a.bounds(short, id)
			Expect(bounds.Height).To(Equal(a.bounds(wide, id).Height))
			Expect(bounds.X + bounds.Width).To(BeNumerically("<=", 320))
			Expect(bounds.Y + bounds.Height).To(BeNumerically("<=", 220))
		}
	})
})

type testStudio struct {
	studio *studio
	root   ui.Element
	router ui.Router
	nodes  map[ui.ID]ui.Element
}

func openStudio(reduced bool, setReducedMotion func(bool) error) *testStudio {
	GinkgoHelper()
	d := &studio{reduced: reduced}
	root, err := d.build(setReducedMotion)
	Expect(err).NotTo(HaveOccurred())
	a := &testStudio{studio: d, root: root, nodes: make(map[ui.ID]ui.Element)}
	a.register(root)
	return a
}

func (a *testStudio) register(e ui.Element) {
	GinkgoHelper()
	Expect(a.router.Register(e)).To(Succeed())
	a.nodes[e.ID()] = e
	if children, ok := e.(ui.InputChildrenProvider); ok {
		children.InputChildren(func(child ui.Element, visible bool) bool {
			Expect(visible).To(BeTrue())
			a.register(child)
			return true
		})
	}
}

func (a *testStudio) frame(width, height float32) *ui.PaintContext {
	GinkgoHelper()
	size := ui.Size{Width: width, Height: height}
	_, err := a.root.Layout(nil, ui.Constraints{Min: size, Max: size})
	Expect(err).NotTo(HaveOccurred())
	frame := ui.NewPaintContext(ui.Point{})
	frame.SetClip(ui.Rect{Width: width, Height: height})
	frame.EnableAccessibilityBounds()
	a.root.Paint(frame)
	return frame
}

func (*testStudio) bounds(frame *ui.PaintContext, id ui.ID) ui.Rect {
	GinkgoHelper()
	bounds, ok := frame.AccessibilityBounds(id)
	Expect(ok).To(BeTrue(), "expected visible bounds for %s", id)
	return bounds
}

func (a *testStudio) pointer(kind ui.EventType, point ui.Point) {
	GinkgoHelper()
	_, err := a.router.Route(ui.Event{Type: kind, Target: a.root.ID(), Pointer: point})
	Expect(err).NotTo(HaveOccurred())
}

func (a *testStudio) activate(id ui.ID) {
	GinkgoHelper()
	Expect(a.router.Focus(id)).To(Succeed())
	handled, err := a.router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})
	Expect(err).NotTo(HaveOccurred())
	Expect(handled).To(BeTrue())
}

func (a *testStudio) name(id ui.ID) string {
	GinkgoHelper()
	return a.nodes[id].(ui.AccessibilityProvider).Accessibility().Name
}
