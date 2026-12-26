package main

import (
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism choice controls", func() {
	var g *gallery
	frame := func() []ui.PaintCommand {
		GinkgoHelper()
		commands, err := g.frame(ui.Size{Width: defaultWidth, Height: defaultHeight}, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		return commands
	}
	find := func(id ui.ID) hit {
		GinkgoHelper()
		h, ok := g.find(id)
		Expect(ok).To(BeTrue(), "missing hit for %s", id)
		return h
	}
	labelPoint := func(r ui.Rect) ui.Point {
		return ui.Point{X: r.X + r.Width*.75, Y: r.Y + r.Height/2}
	}
	pointer := func(t ui.EventType, p ui.Point) bool {
		return g.event(ui.Event{Type: t, Pointer: p})
	}
	key := func(key ui.Key) bool { return g.event(ui.Event{Type: ui.EventKeyDown, Key: key}) }

	BeforeEach(func() {
		var err error
		g, err = newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
	})

	DescribeTable("activates only captured releases and focused keys through the persistent widget",
		func(install func(*gallery, func()) ui.Element, checked func(*gallery) bool, disabledID ui.ID) {
			var changes int
			target := install(g, func() { changes++ })
			frame()
			h := find(target.ID())
			Expect(h.target).To(BeIdenticalTo(target))
			p := labelPoint(h.rect)
			outside := labelPoint(find("primary").rect)

			Expect(pointer(ui.EventPointerUp, p)).To(BeFalse())
			pointer(ui.EventPointerDown, p)
			Expect(g.focus).To(Equal(target.ID()))
			Expect(g.keyboard).To(BeFalse())
			pointer(ui.EventPointerUp, outside)
			pointer(ui.EventPointerDown, p)
			Expect(g.event(ui.Event{Type: ui.EventPointerCancel})).To(BeTrue())
			Expect(pointer(ui.EventPointerUp, p)).To(BeFalse())
			Expect(changes).To(BeZero())
			Expect(checked(g)).To(BeFalse())
			Expect(g.activations).To(BeZero())

			pointer(ui.EventPointerDown, p)
			Expect(pointer(ui.EventPointerUp, p)).To(BeTrue())
			Expect(changes).To(Equal(1))
			Expect(checked(g)).To(BeTrue())
			Expect(key("Enter")).To(BeTrue())
			Expect(key("Space")).To(BeTrue())
			Expect(changes).To(Equal(3))
			Expect(checked(g)).To(BeTrue())

			// The third (disabled) row remains painted but is not a hit.
			_, found := g.find(disabledID)
			Expect(found).To(BeFalse())
			disabledPoint := ui.Point{X: p.X, Y: p.Y + h.rect.Height}
			pointer(ui.EventPointerDown, disabledPoint)
			Expect(pointer(ui.EventPointerUp, disabledPoint)).To(BeFalse())
			Expect(g.focus).To(BeEmpty())

			// Dynamic disabling must also gate a hit registered by the last frame.
			pointer(ui.EventPointerDown, p)
			metadata := target.(ui.StateMetadataSetter)
			metadata.SetStateMetadata(ui.StateMetadata{Disabled: true})
			pointer(ui.EventPointerUp, p)
			Expect(key("Enter")).To(BeFalse())
			Expect(changes).To(Equal(3))
			metadata.SetStateMetadata(ui.StateMetadata{})

			Expect(key("F6")).To(BeTrue())
			Expect(key("F5")).To(BeTrue())
			Expect(g.problem).To(BeFalse())
			g.selectTab(states)
			frame()
			Expect(find(target.ID()).target).To(BeIdenticalTo(target))
			Expect(g.focus).To(Equal(target.ID()))
			Expect(checked(g)).To(BeTrue())
			g.setFocus("reset", true)
			Expect(key("Enter")).To(BeTrue())
			frame()
			Expect(find(target.ID()).target).To(BeIdenticalTo(target))
			Expect(checked(g)).To(BeFalse())
			Expect(changes).To(Equal(3))
		},
		Entry("checkbox", func(g *gallery, changed func()) ui.Element {
			g.checkboxes[1] = widget.NewCheckbox("check-b", "", g.checks[1], widget.DefaultStyle(), func(bool) { changed() })
			return g.checkboxes[1]
		}, func(g *gallery) bool { return g.checks[1].Checked() }, ui.ID("check-disabled")),
		Entry("switch", func(g *gallery, changed func()) ui.Element {
			g.switchControls[1] = widget.NewSwitch("switch-b", "", g.switches[1], widget.DefaultStyle(), func(bool) { changed() })
			return g.switchControls[1]
		}, func(g *gallery) bool { return g.switches[1].Checked() }, ui.ID("switch-disabled")),
		Entry("radio", func(g *gallery, changed func()) ui.Element {
			g.radios[1] = widget.NewRadio("radio-b", g.radio, "", widget.DefaultStyle(), func(ui.ID) { changed() })
			return g.radios[1]
		}, func(g *gallery) bool { return g.radio.Selected() == "radio-b" }, ui.ID("radio-disabled")),
	)

	It("wraps radio arrows from keyboard focus and skips disabled or absent hits", func() {
		var selections []ui.ID
		for i := range g.radios[:2] {
			g.radios[i] = widget.NewRadio(g.radios[i].ID(), g.radio, "", widget.DefaultStyle(), func(id ui.ID) {
				selections = append(selections, id)
			})
		}
		frame()
		g.setFocus("radio-a", true)
		Expect(key("Tab")).To(BeTrue())
		Expect(g.focus).To(Equal(ui.ID("radio-b")))
		Expect(g.radio.Selected()).To(Equal(ui.ID("radio-a")))
		Expect(key("ArrowDown")).To(BeTrue())
		Expect(g.focus).To(Equal(ui.ID("radio-a")))
		Expect(key("ArrowUp")).To(BeTrue())
		Expect(g.focus).To(Equal(ui.ID("radio-b")))
		Expect(g.keyboard).To(BeTrue())
		Expect(g.radio.Selected()).To(Equal(ui.ID("radio-b")))

		g.radios[0].SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(key("ArrowDown")).To(BeFalse())
		g.selectTab(inputs)
		frame()
		Expect(key("ArrowUp")).To(BeFalse())
		Expect(g.focus).To(Equal(ui.ID("radio-b")))
		Expect(g.radio.Selected()).To(Equal(ui.ID("radio-b")))
		Expect(selections).To(Equal([]ui.ID{"radio-a", "radio-b"}))
	})

	It("paints the updated checkbox and switch labels in their original rows", func() {
		commands := frame()
		for _, tc := range []struct {
			id            ui.ID
			before, after string
		}{
			{"check-b", "Unchecked", "Checked"},
			{"switch-b", "Off", "On"},
		} {
			r := find(tc.id).rect
			label := func(text string) OmegaMatcher {
				return And(HaveField("Text", text), HaveField("Rect", Satisfy(func(label ui.Rect) bool {
					return r.Contains(ui.Point{X: label.X, Y: label.Y})
				})))
			}
			target := find(tc.id).target.(ui.AccessibilityProvider)
			Expect(commands).To(ContainElement(label(tc.before)))
			Expect(target.Accessibility().Name).To(Equal(tc.before))
			g.setFocus(tc.id, true)
			Expect(key("Space")).To(BeTrue())
			updated := frame()
			Expect(find(tc.id).rect).To(Equal(r))
			Expect(updated).To(ContainElement(label(tc.after)))
			Expect(target.Accessibility().Name).To(Equal(tc.after))
			Expect(updated).NotTo(ContainElement(label(tc.before)))
		}
	})
})
