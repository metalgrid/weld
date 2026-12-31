package main

import (
	"slices"
	"testing"
	"time"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestStillwater(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Stillwater Station Suite")
}

type sceneSpec struct {
	view   *lounge
	router ui.Router
}

func (s *sceneSpec) paint(width, height float32) *ui.PaintContext {
	GinkgoHelper()
	size := ui.Size{Width: width, Height: height}
	Expect(s.view.Layout(nil, ui.Constraints{Max: size})).To(Equal(size))
	p := ui.NewPaintContext(ui.Point{})
	p.EnableAccessibilityBounds()
	s.view.Paint(p)
	return p
}

func (s *sceneSpec) route(event ui.Event) bool {
	GinkgoHelper()
	handled, err := s.router.Route(event)
	Expect(err).NotTo(HaveOccurred())
	return handled
}

func (s *sceneSpec) pointer(kind ui.EventType, at ui.Point) bool {
	return s.route(ui.Event{Type: kind, Target: s.view.ID(), Pointer: at})
}

func center(bounds ui.Rect) ui.Point {
	return point(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2)
}

func paintedText(p *ui.PaintContext, text string) ui.PaintCommand {
	GinkgoHelper()
	cmds := p.Commands()
	i := slices.IndexFunc(cmds, func(cmd ui.PaintCommand) bool {
		return cmd.Type == ui.PaintText && cmd.Text == text
	})
	Expect(i).To(BeNumerically(">=", 0), "painted text %q", text)
	return cmds[i]
}

var _ = Describe("Stillwater Station", func() {
	var s *sceneSpec
	BeforeEach(func() {
		a, err := newLounge(false, time.Date(2026, time.January, 3, 9, 41, 0, 0, time.UTC))
		Expect(err).NotTo(HaveOccurred())
		s = &sceneSpec{view: a}
		Expect(s.router.Register(a)).To(Succeed())
		a.InputChildren(func(child ui.Element, _ bool) bool {
			Expect(s.router.Register(child)).To(Succeed())
			return true
		})
	})

	It("draws the compiled wallpaper, glass, rim and divider behind retained text", func() {
		paint := s.paint(1120, 680)
		cmds := paint.Commands()
		frame := s.view.theme.Styles()
		sky, ok := frame.Lookup(wallpaperKey, 0)
		Expect(ok).To(BeTrue())
		skyGradient, ok := sky.Gradient()
		Expect(ok).To(BeTrue())
		Expect(skyGradient).NotTo(BeNil())
		Expect(cmds[0].Type).To(Equal(ui.PaintGradient))
		Expect(cmds[0].Gradient).To(Equal(*skyGradient))

		panel, ok := frame.Lookup(panelKey, 0)
		Expect(ok).To(BeTrue())
		glass, _ := panel.Gradient()
		Expect(glass).NotTo(BeNil())
		Expect(glass.From.A).To(BeNumerically("<", 255))
		shadow, _ := panel.Shadow()
		Expect(shadow).NotTo(BeNil())
		shadowInk, _ := panel.ShadowColor()
		rim, _ := panel.BorderColor()
		divider, _ := frame.Part(panelKey, "divider", 0)
		dividerGradient, _ := divider.Gradient()
		Expect(dividerGradient).NotTo(BeNil())
		glassAt := slices.IndexFunc(cmds, func(cmd ui.PaintCommand) bool {
			return cmd.Type == ui.PaintGradient && cmd.Gradient == *glass && cmd.RoundedRect.Radius > 0
		})
		Expect(glassAt).To(BeNumerically(">", 0))
		Expect(cmds[glassAt-1].Type).To(Equal(ui.PaintShadow))
		Expect(cmds[glassAt-1].Shadow.Blur).To(Equal(shadow.Blur))
		Expect(cmds[glassAt-1].Color).To(Equal(shadowInk))
		Expect(cmds[glassAt+1].Type).To(Equal(ui.PaintPath))
		Expect(cmds[glassAt+1].Color).To(Equal(rim))
		Expect(cmds[glassAt+2].Gradient).To(Equal(*dividerGradient))
		for _, caption := range []string{"DEMO MODE", "Mara selected", "Choose a portrait", "Switch to Night"} {
			Expect(paintedText(paint, caption)).To(HaveField("Text", caption))
		}
	})

	It("updates the custom and retained colors together when the retained button is activated", func() {
		before := s.paint(1120, 680)
		light := s.view.theme.Styles()
		lightSky, _ := light.Lookup(wallpaperKey, 0)
		lightGradient, _ := lightSky.Gradient()
		lightClock := paintedText(before, "09:41")
		Expect(s.router.Focus(s.view.palette.ID())).To(Succeed())
		Expect(s.route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		after := s.paint(1120, 680)
		Expect(after.Commands()[0].Gradient).NotTo(Equal(*lightGradient))
		darkClock := paintedText(after, "09:41")
		Expect(darkClock.Color).NotTo(Equal(lightClock.Color))
		Expect(darkClock.Rect).To(Equal(lightClock.Rect))
		Expect(s.view.palette.Accessibility().Name).To(Equal("Switch to Day"))
		oldSky, _ := light.Lookup(wallpaperKey, 0)
		oldGradient, ok := oldSky.Gradient()
		Expect(ok).To(BeTrue())
		Expect(oldGradient).To(Equal(lightGradient))
		where, ok := after.AccessibilityBounds(s.view.palette.ID())
		Expect(ok).To(BeTrue())
		Expect(s.pointer(ui.EventPointerDown, center(where))).To(BeTrue())
		Expect(s.pointer(ui.EventPointerUp, center(where))).To(BeTrue())
		Expect(s.paint(1120, 680).Commands()[0].Gradient).To(Equal(*lightGradient))
	})

	It("selects a keyboard-focused portrait and draws the combined-state focus ring", func() {
		p := s.view.portraits[1]
		Expect(p.TabStop()).To(BeTrue())
		Expect(p.Accessibility()).To(Equal(ui.Accessibility{Role: ui.RoleButton, Name: "Select Sol", Focusable: true, Activatable: true}))
		initial, ok := s.paint(1120, 680).AccessibilityBounds(p.ID())
		Expect(ok).To(BeTrue())
		Expect(s.router.Focus(p.ID())).To(Succeed())
		Expect(s.route(ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(BeTrue())
		Expect(s.view.portraits[0].selected).To(BeFalse())
		Expect(p.Accessibility().Name).To(Equal("Select Sol, currently selected"))
		Expect(s.view.status.Accessibility().Name).To(Equal("Sol selected"))
		paint := s.paint(1120, 680)
		bounds, ok := paint.AccessibilityBounds(p.ID())
		Expect(ok).To(BeTrue())
		Expect(bounds).To(Equal(initial))

		frame := s.view.theme.Styles()
		ring, ok := frame.Part(p.key, "ring", widget.StyleSelected|widget.StyleFocus)
		Expect(ok).To(BeTrue())
		ink, ok := ring.BorderColor()
		Expect(ok).To(BeTrue())
		Expect(ink.A).NotTo(BeZero())
		Expect(slices.ContainsFunc(paint.Commands(), func(cmd ui.PaintCommand) bool {
			return cmd.Type == ui.PaintPath && cmd.Color == ink && cmd.Clip != nil && *cmd.Clip == initial
		})).To(BeTrue())
	})

	It("ignores a portrait release over a different card or after cancellation", func() {
		paint := s.paint(1120, 680)
		sol, ok := paint.AccessibilityBounds("sol")
		Expect(ok).To(BeTrue())
		ika, ok := paint.AccessibilityBounds("ika")
		Expect(ok).To(BeTrue())
		// Moving over a card does not select it, but the router still updates hover.
		s.pointer(ui.EventPointerMove, center(sol))
		Expect(s.view.portraits[1].state()).To(Equal(widget.StyleHover))
		Expect(s.pointer(ui.EventPointerDown, center(sol))).To(BeTrue())
		Expect(s.router.Focused()).To(Equal(ui.ID("sol")))
		Expect(s.view.portraits[1].state()).To(Equal(widget.StyleHover | widget.StyleFocus | widget.StyleActive))
		Expect(s.pointer(ui.EventPointerUp, center(ika))).To(BeFalse())
		Expect(s.view.status.Accessibility().Name).To(Equal("Mara selected"))
		Expect(s.pointer(ui.EventPointerDown, center(sol))).To(BeTrue())
		s.router.CancelPointer()
		Expect(s.view.portraits[1].state() & widget.StyleActive).To(BeZero())
		Expect(s.pointer(ui.EventPointerUp, center(sol))).To(BeFalse())
		Expect(s.view.status.Accessibility().Name).To(Equal("Mara selected"))
		Expect(s.pointer(ui.EventPointerDown, center(ika))).To(BeTrue())
		Expect(s.pointer(ui.EventPointerUp, center(ika))).To(BeTrue())
		Expect(s.view.status.Accessibility().Name).To(Equal("Ika selected"))
	})

	It("publishes the time and date across midnight without changing focus or selection", func() {
		initial := s.paint(540, 540)
		Expect(paintedText(initial, "09:41")).To(HaveField("Text", "09:41"))
		Expect(s.router.Focus("mara")).To(Succeed())
		s.view.setClock(time.Date(2026, time.January, 4, 0, 0, 0, 0, time.UTC))
		updated := s.paint(540, 540)
		Expect(paintedText(updated, "00:00")).To(HaveField("Text", "00:00"))
		Expect(paintedText(updated, "Sun, 04 Jan 2026")).To(HaveField("Text", "Sun, 04 Jan 2026"))
		Expect(s.view.clock.Accessibility().Name).To(Equal("Local time: 00:00"))
		Expect(s.router.Focused()).To(Equal(ui.ID("mara")))
		Expect(s.view.status.Accessibility().Name).To(Equal("Mara selected"))
	})

	It("does not leave stale targets if the native surface becomes too small for the panel", func() {
		s.paint(1120, 680)
		compact := s.paint(424, 365)
		Expect(paintedText(compact, "Enlarge to open the station panel.")).To(HaveField("Text", "Enlarge to open the station panel."))
		_, bounds := compact.AccessibilityBounds(s.view.portraits[0].ID())
		Expect(bounds).To(BeFalse())
		shown := []ui.ID{}
		s.view.InputChildren(func(child ui.Element, visible bool) bool {
			if visible {
				shown = append(shown, child.ID())
			}
			return true
		})
		Expect(shown).To(Equal([]ui.ID{"enlarge"}))
	})
})
