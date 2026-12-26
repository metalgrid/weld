package widget_test

import (
	"testing"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/gomega"
)

func TestLabelAccessibilityBounds(t *testing.T) {
	for name, fitted := range map[string]bool{"ordinary": false, "fitted": true} {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			style := widget.DefaultStyle()
			style.Padding = 2
			style.Margin = ui.Edges{Left: 3, Top: 4, Right: 5, Bottom: 6}
			label := widget.NewLabel("caption", "private visible text", style)
			if fitted {
				files := newFileThemeScaleFiles(t)
				files.write(t, `label { justify-content: center; padding: 2px; margin: 4px 5px 6px 3px; }`, "", "")
				files.load(t, []ui.Element{label})
			}
			paint := func(clip ui.Rect) *ui.PaintContext {
				ctx := ui.NewPaintContext(ui.Point{X: 10, Y: 20})
				ctx.EnableAccessibilityBounds()
				ctx.SetClip(clip)
				label.Paint(ctx)
				return ctx
			}
			clip := ui.Rect{X: 5, Y: 5, Width: 8, Height: 6}
			absent := func(ctx *ui.PaintContext) {
				_, ok := ctx.AccessibilityBounds(label.ID())
				g.Expect(ok).To(BeFalse())
			}

			g.Expect(label.Accessibility()).To(Equal(ui.Accessibility{}))
			label.SetAccessibleName("Result: 42")
			absent(paint(clip)) // No successful layout yet.
			label.SetAccessibleName("")
			_, err := label.Layout(&ui.LayoutContext{Measure: labelMetrics}, ui.Constraints{Max: ui.Size{Width: 50, Height: 30}})
			g.Expect(err).NotTo(HaveOccurred())
			absent(paint(clip))                   // Unnamed despite successful layout and paint.
			label.SetAccessibleName("Result: 42") // Opting in does not require relayout.
			unclipped, ok := paint(ui.Rect{Width: 100, Height: 100}).AccessibilityBounds(label.ID())
			g.Expect(ok).To(BeTrue())
			g.Expect(unclipped).To(Equal(ui.Rect{X: 13, Y: 24, Width: 42, Height: 13}))
			ctx := paint(clip)
			g.Expect(ctx.Commands()).To(HaveLen(1))
			bounds, ok := ctx.AccessibilityBounds(label.ID())
			g.Expect(ok).To(BeTrue())
			g.Expect(bounds).To(Equal(ui.Rect{X: 15, Y: 25, Width: 8, Height: 6}))
			absent(paint(ui.Rect{X: 50, Width: 8, Height: 8}))

			label.SetText("new private text")
			g.Expect(label.Accessibility()).To(Equal(ui.Accessibility{Role: ui.RoleLabel, Name: "Result: 42"}))
			label.SetAccessibleName("")
			g.Expect(label.Accessibility()).To(Equal(ui.Accessibility{}))
			absent(paint(clip))
			label.SetAccessibleName("Explicit name")
			label.SetText("")
			_, err = label.Layout(&ui.LayoutContext{Measure: labelMetrics}, ui.Constraints{Min: ui.Size{Width: 50, Height: 30}, Max: ui.Size{Width: 50, Height: 30}})
			g.Expect(err).NotTo(HaveOccurred())
			absent(paint(clip))
		})
	}
}
