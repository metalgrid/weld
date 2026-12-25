package main

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type shellTestElement struct {
	id     ui.ID
	size   ui.Size
	events []ui.Event
}

func (e *shellTestElement) ID() ui.ID { return e.id }
func (e *shellTestElement) Layout(_ *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return e.size.Constrain(constraints), nil
}
func (e *shellTestElement) Paint(context *ui.PaintContext) {
	context.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: e.size.Width, Height: e.size.Height}})
}
func (e *shellTestElement) HandleEvent(_ *ui.EventContext, event ui.Event) bool {
	e.events = append(e.events, event)
	return true
}

func newShellFixture() (*demoShell, map[ui.ID]*shellTestElement) {
	elements := make(map[ui.ID]*shellTestElement)
	newElement := func(id ui.ID, width, height float32) ui.Element {
		element := &shellTestElement{id: id, size: ui.Size{Width: width, Height: height}}
		elements[id] = element
		return element
	}
	sidebar := make([]ui.Element, 6)
	for i := range sidebar {
		sidebar[i] = newElement(ui.ID(string(rune('a'+i))), 70, 24)
	}
	shell := newDemoShell(
		ui.ID("chrome"), newElement(ui.ID("tabs"), 100, 100), newElement(ui.ID("title"), 100, 24),
		[]ui.Element{newElement(ui.ID("minimize"), 24, 24), newElement(ui.ID("maximize"), 24, 24), newElement(ui.ID("close"), 24, 24)},
		[]ui.Element{newElement(ui.ID("search"), 24, 24), newElement(ui.ID("menu"), 24, 24)},
		sidebar,
		[]ui.Element{newElement(ui.ID("status"), 40, 24), newElement(ui.ID("count"), 40, 24)},
	)
	return shell, elements
}

var _ = ginkgo.Describe("demo shell", func() {
	ginkgo.It("right-aligns controls and separates the chrome rows at narrow and wide sizes", func() {
		shell, elements := newShellFixture()
		for _, size := range []ui.Size{{Width: 640, Height: 480}, {Width: 1024, Height: 720}} {
			_, err := shell.Layout(nil, ui.Constraints{Min: size, Max: size})
			Expect(err).NotTo(HaveOccurred())
			closeRect := shell.rects[ui.ID("close")]
			Expect(closeRect.X + closeRect.Width).To(Equal(size.Width - shellPadding))
			Expect(shell.rects[ui.ID("search")].Y).To(BeNumerically(">", shell.rects[ui.ID("title")].Y))
			Expect(shell.rects[ui.ID("status")].Y).To(BeNumerically(">", shell.rects[ui.ID("tabs")].Y))
			Expect(shell.rects[ui.ID("count")].X + shell.rects[ui.ID("count")].Width).To(Equal(size.Width - shellPadding))
		}
		Expect(elements[ui.ID("close")].events).To(BeEmpty())
	})

	ginkgo.It("compacts the sidebar and restores it after a viewport resize", func() {
		shell, _ := newShellFixture()
		_, err := shell.Layout(nil, ui.Constraints{Max: ui.Size{Width: 640, Height: 480}})
		Expect(err).NotTo(HaveOccurred())
		Expect(shell.compact).To(BeTrue())
		Expect(shell.sidebarWidth).To(Equal(float32(shellCompactWidth)))
		Expect(shell.rects[ui.ID("tabs")].Width).To(BeNumerically(">", 400))

		_, err = shell.Layout(nil, ui.Constraints{Max: ui.Size{Width: 1024, Height: 720}})
		Expect(err).NotTo(HaveOccurred())
		Expect(shell.compact).To(BeFalse())
		Expect(shell.sidebarWidth).To(Equal(float32(shellSidebarWidth)))
	})

	ginkgo.It("preserves pointer routing through the resized shell", func() {
		shell, elements := newShellFixture()
		_, err := shell.Layout(nil, ui.Constraints{Max: ui.Size{Width: 640, Height: 480}})
		Expect(err).NotTo(HaveOccurred())
		rect := shell.rects[ui.ID("close")]
		handled := shell.HandleEvent(&ui.EventContext{}, ui.Event{
			Type: ui.EventPointerDown, Target: shell.ID(),
			Pointer: ui.Point{X: rect.X + 2, Y: rect.Y + 2},
		})
		Expect(handled).To(BeTrue())
		Expect(elements[ui.ID("close")].events).To(HaveLen(1))
		Expect(elements[ui.ID("close")].events[0].Target).To(Equal(ui.ID("close")))
	})

	ginkgo.It("clamps an undersized viewport and restores the shell after resizing", func() {
		shell, elements := newShellFixture()
		size, err := shell.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size.Width).To(Equal(float32(shellMinimumWidth)))
		Expect(size.Height).To(Equal(float32(shellMinimumHeight)))
		Expect(shell.rects[ui.ID("close")].X + shell.rects[ui.ID("close")].Width).To(Equal(size.Width - shell.paddingX))
		Expect(shell.rects[ui.ID("tabs")].Height).To(BeNumerically(">", 0))

		_, err = shell.Layout(nil, ui.Constraints{Max: ui.Size{Width: 1024, Height: 720}})
		Expect(err).NotTo(HaveOccurred())
		Expect(shell.compact).To(BeFalse())
		Expect(shell.rects[ui.ID("close")].X + shell.rects[ui.ID("close")].Width).To(Equal(float32(1024 - shellPadding)))
		Expect(elements[ui.ID("close")].events).To(BeEmpty())
	})

})
