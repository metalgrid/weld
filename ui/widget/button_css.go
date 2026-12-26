package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

// buttonCSSPaint is only needed when the theme uses the richer Button slots.
// A successful plain or resolved layout discards it.
type buttonCSSPaint struct {
	surface   surface.Style
	label     string
	labelBox  ui.Rect
	labelSize ui.Size
}

type buttonCSSBox struct {
	padding, labelPadding ui.Edges
	width, height         float32
	surface               surface.Style
}

func (b *Button) layoutCSS(context *ui.LayoutContext, constraints ui.Constraints, style Style, binding presentation.Binding, fitLabel bool) (ui.Size, error) {
	slots := binding.Slots(presentation.Host)
	// The scalar projection leaves constructor padding in place when the
	// sides differ. Reapply the slots here to get the actual layout edges.
	uniform := uniformPadding(style.Padding)
	padding, _ := paddingFromSlots(slots, uniform)
	labelSlots, _ := binding.PartSlots("label")
	labelPadding, hasLabelPadding := paddingFromSlots(labelSlots, padding)
	// Negative sentinels denote absent/auto preferences; CSS lengths are nonnegative.
	width, height := slots.Pixels("width", -1), slots.Pixels("height", -1)
	layers := binding.Surface()
	if !fitLabel && padding == uniform && !hasLabelPadding && width < 0 && height < 0 && !layers.HasLayers() {
		return b.layout(context, constraints, style, nil)
	}
	box := buttonCSSBox{padding: padding, labelPadding: labelPadding, width: width, height: height, surface: layers}
	return b.layout(context, constraints, style, &box)
}

func (b *Button) fitLabel(context *ui.LayoutContext, style Style, css *buttonCSSBox, width, height float32, textSize ui.Size) error {
	p := css.labelPadding
	labelBox := ui.Rect{X: p.Left, Y: p.Top, Width: width - p.Horizontal(), Height: height - p.Vertical()}
	var label string
	var fittedSize ui.Size
	if labelBox.Height > 0 && style.TextColor.A != 0 {
		var err error
		label, fittedSize, err = textfit.Measurer(context.MeasureText).FitMeasured(b.text, style.FontPath, style.FontSize, labelBox.Width, textSize)
		if err != nil {
			return fmt.Errorf("widget: fit button %q label: %w", b.id, err)
		}
	}
	if b.cssPaint == nil {
		b.cssPaint = new(buttonCSSPaint)
	}
	layers := css.surface
	if layers.HasLayers() {
		layers = layers.WithBackground(style.BackgroundColor, style.BorderRadius, style.Gradient, style.Background)
	}
	*b.cssPaint = buttonCSSPaint{surface: layers, label: label, labelBox: labelBox, labelSize: fittedSize}
	return nil
}

func (b *Button) paintCSS(context *ui.PaintContext, borderBox ui.Rect) {
	css := b.cssPaint
	hasLayers := css.surface.HasLayers()
	if !hasLayers || b.style.Shadow != nil {
		// Keep the host shadow's existing box clip/outset behavior. Decorative
		// shadows and the CSS fill instead share the incoming surface clip.
		background := context.Child(ui.Point{})
		background.SetClip(borderBox)
		if hasLayers {
			b.style.paintRectShadow(background, borderBox)
		} else {
			b.style.paintBackground(background, borderBox)
		}
		context.Append(background.Commands())
	}
	if hasLayers {
		painter := surface.Painter{Context: context}
		if clip, ok := context.LocalClip(); ok {
			painter.EffectsClip = &clip
		}
		painter.Surface(borderBox, css.surface)
	}
	if css.label == "" {
		return
	}
	label := context.Child(ui.Point{})
	label.SetClip(css.labelBox)
	label.AddPixelAligned(ui.PaintCommand{
		Type: ui.PaintText,
		Rect: ui.Rect{
			X:     css.labelBox.X + (css.labelBox.Width-css.labelSize.Width)/2,
			Y:     css.labelBox.Y + (css.labelBox.Height-css.labelSize.Height)/2,
			Width: css.labelSize.Width, Height: css.labelSize.Height,
		},
		Color: b.style.TextColor, Text: css.label, FontPath: b.style.FontPath, FontSize: b.style.FontSize,
	})
	context.Append(label.Commands())
}
