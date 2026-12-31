package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestEnamel(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Enamel Nine-Slice Study")
}

type studioSpec struct {
	view   *studio
	router ui.Router
}

func newStudioSpec(themeDir string) *studioSpec {
	GinkgoHelper()
	fonts, err := loadFonts()
	Expect(err).NotTo(HaveOccurred())
	Expect(fonts["caption"]).NotTo(Equal(fonts["icon"]))
	view, err := newStudio(fonts, themeDir)
	Expect(err).NotTo(HaveOccurred())
	s := &studioSpec{view: view}
	Expect(s.router.Register(view)).To(Succeed())
	view.InputChildren(func(child ui.Element, _ bool) bool {
		Expect(s.router.Register(child)).To(Succeed())
		return true
	})
	return s
}

func (s *studioSpec) paint(width float32) *ui.PaintContext {
	GinkgoHelper()
	size := ui.Size{Width: width, Height: minHeight}
	Expect(s.view.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
	p := ui.NewPaintContext(ui.Point{})
	p.EnableAccessibilityBounds()
	s.view.Paint(p)
	return p
}

func (s *studioSpec) route(event ui.Event) bool {
	GinkgoHelper()
	handled, err := s.router.Route(event)
	Expect(err).NotTo(HaveOccurred())
	return handled
}

func (s *studioSpec) pointer(kind ui.EventType, at ui.Point) bool {
	return s.route(ui.Event{Type: kind, Target: s.view.ID(), Pointer: at})
}

func (s *studioSpec) expectButtonSkin(frame *ui.PaintContext, f finish) {
	GinkgoHelper()
	bounds, ok := frame.AccessibilityBounds(s.view.button.ID())
	Expect(ok).To(BeTrue())
	images := imagesIn(frame, bounds)
	Expect(images).To(HaveLen(9))
	corner, err := s.view.samples[f].image.Region(image.Rect(0, 0, 44, 29))
	Expect(err).NotTo(HaveOccurred())
	Expect(images[0].Image.Image).To(Equal(corner))
	Expect(images[0].Image.Filter).To(Equal(ui.FilterLinear))
}

func expectButtonFaces(frame *ui.PaintContext, caption, icon string) {
	GinkgoHelper()
	Expect(frame.Commands()).To(ContainElement(And(HaveField("Type", ui.PaintText),
		HaveField("Text", "Test finish"), HaveField("FontPath", caption))))
	Expect(frame.Commands()).To(ContainElement(And(HaveField("Type", ui.PaintText),
		HaveField("Text", string(stampGlyph)), HaveField("FontPath", icon))))
}

func imagesIn(frame *ui.PaintContext, bounds ui.Rect) []ui.PaintCommand {
	return slices.Collect(func(yield func(ui.PaintCommand) bool) {
		for _, cmd := range frame.Commands() {
			if cmd.Type == ui.PaintImage && cmd.Rect.X >= bounds.X && cmd.Rect.Y >= bounds.Y &&
				cmd.Rect.X+cmd.Rect.Width <= bounds.X+bounds.Width && cmd.Rect.Y+cmd.Rect.Height <= bounds.Y+bounds.Height {
				if !yield(cmd) {
					return
				}
			}
		}
	})
}

var _ = Describe("Enamel", func() {
	It("generates three distinct transparent-corner rows in one 2× sheet", func() {
		sheet := drawSheet()
		Expect(sheet.Bounds()).To(Equal(image.Rect(0, 0, 211, 177)))
		var centers [finishCount]color.RGBA
		for i := range centers {
			top := i * 59
			Expect(sheet.RGBAAt(0, top).A).To(BeZero())
			Expect(sheet.RGBAAt(210, top+58).A).To(BeZero())
			centers[i] = sheet.RGBAAt(105, top+29)
			Expect(centers[i].A).To(Equal(uint8(255)))
		}
		Expect(map[color.RGBA]bool{centers[0]: true, centers[1]: true, centers[2]: true}).To(HaveLen(3))
	})

	var s *studioSpec
	BeforeEach(func() {
		s = newStudioSpec("")
	})

	It("changes each face independently and restores the theme without moving the button", func() {
		s.paint(832)
		box := s.view.buttonBox()
		choose := func(id ui.ID, key ui.Key, n int) {
			Expect(s.router.Focus(id)).To(Succeed())
			press := func(k ui.Key) { Expect(s.route(ui.Event{Type: ui.EventKeyDown, Key: k})).To(BeTrue()); s.paint(832) }
			press("Enter")
			for range n {
				press(key)
			}
			press("Enter")
		}
		choose("caption-face", "ArrowDown", 3)
		expectButtonFaces(s.paint(832), "bold", "icon")
		choose("icon-face", "ArrowDown", 4)
		expectButtonFaces(s.paint(832), "bold", "italic")
		choose("caption-face", "ArrowUp", 3)
		expectButtonFaces(s.paint(832), "caption", "italic")
		choose("icon-face", "ArrowUp", 4)
		expectButtonFaces(s.paint(832), "caption", "icon")
		Expect(s.view.buttonBox()).To(Equal(box))
		Expect(s.view.clicks).To(BeZero())
	})

	It("selects a row over the compact button without activating it", func() {
		size := ui.Size{Width: 360, Height: 300}
		draw := func() *ui.PaintContext {
			Expect(s.view.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
			frame := ui.NewPaintContext(ui.Point{})
			s.view.Paint(frame)
			return frame
		}
		click := func(at ui.Point) {
			s.pointer(ui.EventPointerMove, at)
			Expect(s.pointer(ui.EventPointerDown, at)).To(BeTrue())
			Expect(s.pointer(ui.EventPointerUp, at)).To(BeTrue())
		}
		draw()
		box := s.view.children[s.view.index["icon-face"]].box
		click(ui.Point{X: box.X + 20, Y: box.Y + box.Height/2})
		var row ui.Rect
		for _, cmd := range draw().Commands() {
			if cmd.Text == "Go Italic" {
				row = cmd.Rect
			}
		}
		Expect(row.Width).To(BeNumerically(">", 0))
		at := ui.Point{X: row.X + 5, Y: row.Y + row.Height/2}
		Expect(s.view.buttonBox().Contains(at)).To(BeTrue())
		click(at)
		expectButtonFaces(draw(), "caption", "italic")
		Expect(s.view.clicks).To(BeZero())
	})
	It("paints the retained control's hover and press images and activates on release", func() {
		frame := s.paint(832)
		s.expectButtonSkin(frame, rest)
		expectButtonFaces(frame, "caption", "icon")
		box := s.view.buttonBox()
		pointer := ui.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
		Expect(s.view.CursorAt(pointer)).To(Equal(ui.CursorPointer))
		s.pointer(ui.EventPointerMove, pointer)
		Expect(s.view.button.StateMetadata().Hover).To(BeTrue())
		s.expectButtonSkin(s.paint(832), hover)
		Expect(s.pointer(ui.EventPointerDown, pointer)).To(BeTrue())
		Expect(s.view.button.StateMetadata().Active).To(BeTrue())
		frame = s.paint(832)
		s.expectButtonSkin(frame, pressed)
		expectButtonFaces(frame, "caption", "icon")
		Expect(s.view.clicks).To(BeZero())
		Expect(s.pointer(ui.EventPointerUp, pointer)).To(BeTrue())
		Expect(s.view.button.StateMetadata().Active).To(BeFalse())
		frame = s.paint(832)
		s.expectButtonSkin(frame, hover)
		Expect(frame.Commands()).To(ContainElement(HaveField("Text", "1 activation")))
		s.pointer(ui.EventPointerMove, ui.Point{})
		s.expectButtonSkin(s.paint(832), rest)
	})

	It("cancels a press released outside the button without activating it", func() {
		s.paint(832)
		box := s.view.buttonBox()
		inside := ui.Point{X: box.X + 8, Y: box.Y + 8}
		Expect(s.pointer(ui.EventPointerDown, inside)).To(BeTrue())
		s.pointer(ui.EventPointerMove, ui.Point{})
		s.expectButtonSkin(s.paint(832), pressed)
		Expect(s.pointer(ui.EventPointerUp, ui.Point{})).To(BeFalse())
		s.expectButtonSkin(s.paint(832), rest)
		Expect(s.view.clicks).To(BeZero())
	})

	It("keeps keyboard activation, focus paint, and disabled behavior with a skin", func() {
		button := s.view.button
		before := s.paint(832)
		bounds, ok := before.AccessibilityBounds(button.ID())
		Expect(ok).To(BeTrue())
		Expect(button.Accessibility().Role).To(Equal(ui.RoleButton))
		Expect(button.Accessibility().Name).To(Equal("Test finish"))
		Expect(button.TabStop()).To(BeTrue())
		Expect(s.router.Focus(button.ID())).To(Succeed())
		Expect(button.StateMetadata().Focus).To(BeTrue())
		Expect(s.route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		focused := s.paint(832)
		s.expectButtonSkin(focused, rest)
		Expect(focused.Commands()).To(ContainElement(HaveField("Text", "1 activation")))
		focusPaint := And(HaveField("Type", ui.PaintRoundedRect), HaveField("Rect", bounds),
			HaveField("Color", ui.Color{R: 239, G: 210, B: 157, A: 255}))
		Expect(before.Commands()).NotTo(ContainElement(focusPaint))
		Expect(focused.Commands()).To(ContainElement(focusPaint))
		Expect(s.router.SetDisabled(button.ID(), true)).To(Succeed())
		Expect(s.route(ui.Event{Type: ui.EventKeyDown, Target: button.ID(), Key: "Enter"})).To(BeFalse())
		disabled := s.paint(832)
		Expect(imagesIn(disabled, bounds)).To(BeEmpty())
		Expect(disabled.Commands()).To(ContainElement(HaveField("Text", "Disabled")))
		Expect(s.view.clicks).To(Equal(1))
	})

	It("keeps the live button usable when a compositor ignores the minimum size", func() {
		for _, size := range []ui.Size{{Width: 1024, Height: 576}, {Width: 982, Height: 534}, {Width: minWidth, Height: minHeight}, {Width: 314, Height: 420}, {Width: 640, Height: 150}, {Width: 96, Height: 42}, {Width: 1, Height: 1}, {Width: 832, Height: 580}} {
			Expect(s.view.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
			frame := ui.NewPaintContext(ui.Point{})
			frame.EnableAccessibilityBounds()
			s.view.Paint(frame)
			Expect(frame.Commands()).NotTo(BeEmpty(), "at %v", size)
			box := s.view.buttonBox()
			Expect(box.Width).To(BeNumerically(">", 0))
			Expect(box.Height).To(BeNumerically(">", 0))
			Expect(box.X + box.Width).To(BeNumerically("<=", size.Width))
			Expect(box.Y + box.Height).To(BeNumerically("<=", size.Height))
			if size.Width >= 490 && size.Height >= 520 {
				Expect(frame.Commands()).To(ContainElement(HaveField("Text", "STRETCH")))
			} else {
				Expect(frame.Commands()).NotTo(ContainElement(HaveField("Text", "STRETCH")))
			}
			if size.Width >= 250 {
				s.expectButtonSkin(frame, rest)
				expectButtonFaces(frame, "caption", "icon")
			}
		}
	})
	It("routes a click at the compact button position", func() {
		size := ui.Size{Width: 360, Height: 300}
		Expect(s.view.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
		box := s.view.buttonBox()
		at := ui.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
		Expect(s.pointer(ui.EventPointerDown, at)).To(BeTrue())
		Expect(s.pointer(ui.EventPointerUp, at)).To(BeTrue())
		Expect(s.view.clicks).To(Equal(1))
	})
	It("stretches the center on resize and shows four uncompressed corners below both minima", func() {
		var centers [2]float32
		for i, width := range []float32{minWidth, 832} {
			frame := s.paint(width)
			bounds := func(id ui.ID) ui.Rect { return s.view.children[s.view.index[id]].box }
			wide, crop := bounds("stretch"), bounds("crop")
			stretched := imagesIn(frame, ui.Rect{X: wide.X, Y: wide.Y + 22, Width: width - 244 - 56, Height: 48})
			Expect(stretched).To(HaveLen(9))
			Expect(stretched[0].Rect.Width).To(Equal(float32(22)))
			Expect(stretched[0].Rect.Height).To(Equal(float32(14.5)))
			centers[i] = stretched[4].Rect.Width
			four := imagesIn(frame, ui.Rect{X: crop.X, Y: crop.Y + 35, Width: 34, Height: 22})
			Expect(four).To(HaveLen(4))
			for _, cmd := range four {
				Expect(cmd.Rect.Width).To(Equal(float32(22)))
				Expect(cmd.Rect.Height).To(Equal(float32(14.5)))
			}
			// The underlying draw boxes overlap. The nine-slice clips the inner
			// edges, rather than reducing the dimensions of the corner images.
			Expect(four[1].Rect.X - four[0].Rect.X).To(Equal(float32(34 - 22)))
			Expect(four[2].Rect.Y - four[0].Rect.Y).To(Equal(float32(22 - 14.5)))
		}
		Expect(centers[1] - centers[0]).To(Equal(float32(832 - minWidth)))
	})
})

var _ = Describe("Enamel file theme", func() {
	It("previews cached files and resets both selectors only after a valid F5 reload", func() {
		dir := GinkgoT().TempDir()
		base, err := styles.ReadFile("theme/studio.css")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "studio.css"), base, 0600)).To(Succeed())
		overlay := filepath.Join(dir, "fixed.css")
		Expect(os.WriteFile(overlay, nil, 0600)).To(Succeed())
		s := newStudioSpec(dir)
		s.paint(832)
		invalid := []byte(`button::part(label){font-family:"missing";}`)
		Expect(os.WriteFile(overlay, invalid, 0600)).To(Succeed())
		for _, id := range []ui.ID{"caption-face", "icon-face"} {
			Expect(s.router.Focus(id)).To(Succeed())
			for _, key := range []ui.Key{"Enter", "ArrowUp", "Enter"} {
				Expect(s.route(ui.Event{Type: ui.EventKeyDown, Key: key})).To(BeTrue())
				s.paint(832)
			}
		}
		expectButtonFaces(s.paint(832), "italic", "italic")
		Expect(s.view.reload()).To(MatchError(ContainSubstring("missing")))
		expectButtonFaces(s.paint(832), "italic", "italic")
		Expect(os.ReadFile(overlay)).To(Equal(invalid))
		Expect(s.route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(s.view.faces[1].state.Open()).To(BeTrue())
		Expect(os.WriteFile(overlay, nil, 0600)).To(Succeed())
		Expect(s.view.reload()).To(Succeed())
		expectButtonFaces(s.paint(832), "caption", "icon")
		for _, p := range s.view.faces {
			Expect(p.state.Selected()).To(BeZero())
			Expect(p.state.Open()).To(BeFalse())
		}
	})
	It("reloads registered resources only on demand and keeps the last theme and control state on error", func() {
		dir := GinkgoT().TempDir()
		base, err := styles.ReadFile("theme/studio.css")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "studio.css"), base, 0o600)).To(Succeed())
		overlay := filepath.Join(dir, "fixed.css")
		Expect(os.WriteFile(overlay, nil, 0o600)).To(Succeed())
		s := newStudioSpec(dir)
		buttonID := s.view.button.ID()
		Expect(s.router.Focus(buttonID)).To(Succeed())
		Expect(s.route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		frame := s.paint(832)
		s.expectButtonSkin(frame, rest)
		expectButtonFaces(frame, "caption", "icon")

		changed := []byte(`
button { background-image: skin("hover"); }
button::part(label) { font-family: "icon"; }
button::part(icon) { font-family: "caption"; }
`)
		Expect(os.WriteFile(overlay, changed, 0o600)).To(Succeed())
		s.expectButtonSkin(s.paint(832), rest)
		Expect(s.view.reload()).To(Succeed())
		frame = s.paint(832)
		s.expectButtonSkin(frame, hover)
		expectButtonFaces(frame, "icon", "caption")
		Expect(s.router.Focused()).To(Equal(buttonID))
		Expect(frame.Commands()).To(ContainElement(HaveField("Text", "1 activation")))

		box := s.view.buttonBox()
		at := ui.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
		s.pointer(ui.EventPointerMove, at)
		Expect(s.pointer(ui.EventPointerDown, at)).To(BeTrue())
		Expect(os.WriteFile(overlay, []byte(`button { background-image: skin("missing"); }`), 0o600)).To(Succeed())
		Expect(s.view.reload()).To(MatchError(ContainSubstring("missing")))
		frame = s.paint(832)
		s.expectButtonSkin(frame, pressed)
		expectButtonFaces(frame, "icon", "caption")
		Expect(s.router.Focused()).To(Equal(buttonID))
		Expect(s.view.button.StateMetadata().Active).To(BeTrue())
		Expect(frame.Commands()).To(ContainElement(HaveField("Text", "1 activation")))
		Expect(s.pointer(ui.EventPointerUp, at)).To(BeTrue())
		Expect(s.paint(832).Commands()).To(ContainElement(HaveField("Text", "2 activations")))
		s.pointer(ui.EventPointerMove, ui.Point{})
		s.expectButtonSkin(s.paint(832), hover)
	})
})
