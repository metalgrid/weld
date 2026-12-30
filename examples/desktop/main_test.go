package main

import (
	"strings"
	"testing"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDesktopWorkspace(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Desktop workspace")
}

var _ = Describe("Desktop workspace", func() {
	var d *desktop
	var root ui.Element

	BeforeEach(func() {
		d = &desktop{savedTitle: "Field notes"}
		var err error
		root, err = d.build(nil)
		Expect(err).NotTo(HaveOccurred())
	})

	It("keeps named overlay controls in the tree without showing them at startup", func() {
		tree := make(workspaceTree)
		tree.discover(root, true)
		Expect(tree["open-editor"]).To(Equal(workspaceControl{"Edit draft", true}))
		Expect(tree["open-help"]).To(Equal(workspaceControl{"Quick help", true}))
		Expect(tree["draft-input"]).To(Equal(workspaceControl{"Draft title", false}))
		Expect(tree["keep-editing"]).To(Equal(workspaceControl{"Keep editing", false}))
		Expect(tree["close-help"]).To(Equal(workspaceControl{"Close help", false}))
	})

	It("lays out all workspace actions at the default window size", func() {
		size := ui.Size{Width: windowWidth, Height: windowHeight}
		_, err := root.Layout(nil, ui.Constraints{Min: size, Max: size})
		Expect(err).NotTo(HaveOccurred())
		frame := ui.NewPaintContext(ui.Point{})
		frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
		frame.EnableAccessibilityBounds()
		root.Paint(frame)
		for _, id := range []ui.ID{"open-editor", "open-help", "palette"} {
			bounds, ok := frame.AccessibilityBounds(id)
			Expect(ok).To(BeTrue(), "%s has no accessible bounds", id)
			Expect(bounds.Width).To(BeNumerically(">=", 100), "%s was clipped", id)
			Expect(bounds.Height).To(BeNumerically(">=", 32), "%s was clipped", id)
		}
		_, visible := frame.AccessibilityBounds("draft-input")
		Expect(visible).To(BeFalse())
	})

	It("centers draft text vertically in both palettes", func() {
		d.editDraft()
		const title = "A revised title"
		d.draft.SetText(title)
		size := ui.Size{Width: windowWidth, Height: windowHeight}
		for _, height := range []float32{18, 20} {
			layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
				return ui.Size{Width: float32(len(text)) * 7, Height: height}, nil
			}}
			_, err := root.Layout(layout, ui.Constraints{Min: size, Max: size})
			Expect(err).NotTo(HaveOccurred())
			frame := ui.NewPaintContext(ui.Point{})
			frame.EnableAccessibilityBounds()
			root.Paint(frame)
			field, ok := frame.AccessibilityBounds("draft-input")
			Expect(ok).To(BeTrue())
			var run ui.Rect
			for _, cmd := range frame.Commands() {
				if cmd.Type == ui.PaintText && cmd.Text == title {
					run = cmd.Rect
				}
			}
			Expect(run.Height).To(Equal(height))
			top := run.Y - field.Y
			bottom := field.Y + field.Height - run.Y - run.Height
			Expect(top).To(BeNumerically(">", 0))
			Expect(top).To(Equal(bottom))
			d.toggleTheme()
		}
	})

	It("keeps oversized drafts editable and saves a corrected title", func() {
		d.editDraft()
		d.draft.SetText(strings.Repeat("x", 257))
		d.saveDraft()
		Expect(d.edit.Open()).To(BeTrue())
		Expect(d.savedTitle).To(Equal("Field notes"))
		d.draft.SetText("  Revised  ")
		d.saveDraft()
		Expect(d.edit).To(BeNil())
		Expect(d.savedTitle).To(Equal("Revised"))
	})
	It("switches the CSS palette and updates the accessible toggle caption", func() {
		light, err := d.theme.HostStyle(d.palette)
		Expect(err).NotTo(HaveOccurred())
		d.toggleTheme()
		dark, err := d.theme.HostStyle(d.palette)
		Expect(err).NotTo(HaveOccurred())
		Expect(dark.BackgroundColor).NotTo(Equal(light.BackgroundColor))
		Expect(d.palette.Accessibility().Name).To(Equal("Use light theme"))
		Expect(d.status.Accessibility().Name).To(Equal("Dark theme active."))

		d.toggleTheme()
		again, err := d.theme.HostStyle(d.palette)
		Expect(err).NotTo(HaveOccurred())
		Expect(again.BackgroundColor).To(Equal(light.BackgroundColor))
		Expect(d.palette.Accessibility().Name).To(Equal("Use dark theme"))
	})
})

type workspaceControl struct {
	name    string
	visible bool
}

type workspaceTree map[ui.ID]workspaceControl

func (t workspaceTree) discover(e ui.Element, visible bool) {
	Expect(t).NotTo(HaveKey(e.ID()), "duplicate element ID %q", e.ID())
	control := workspaceControl{visible: visible}
	if accessible, ok := e.(ui.AccessibilityProvider); ok {
		control.name = accessible.Accessibility().Name
	}
	t[e.ID()] = control
	if children, ok := e.(ui.InputChildrenProvider); ok {
		children.InputChildren(func(child ui.Element, shown bool) bool {
			t.discover(child, visible && shown)
			return true
		})
	}
}
