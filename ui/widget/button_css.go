package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

// buttonCSSPaint holds CSS layers and, when needed, a fitted caption.
type buttonCSSPaint struct {
	surface    surface.Style
	label      string
	labelBox   ui.Rect
	labelSize  ui.Size
	labelLeft  bool
	plainLabel bool
}

type buttonCSSBox struct {
	padding, labelPadding ui.Edges
	width, height         float32
	surface               surface.Style
	icon                  presentation.Slots
	reserveIcon           bool
	sizeIconFont          func(string, float32) float32
}

func (b *Button) layoutCSS(context *ui.LayoutContext, constraints ui.Constraints, style Style, binding presentation.Binding, scoped *presentation.LayoutStyle) (ui.Size, error) {
	slots := binding.Slots(presentation.Host)
	// The scalar projection leaves constructor padding in place when the
	// sides differ. Reapply the slots here to get the actual layout edges.
	uniform := uniformPadding(style.Padding)
	padding, _ := paddingFromSlots(slots, uniform)
	labelSlots, _ := binding.PartSlots("label")
	if name, ok := labelSlots.FontFamily(); ok {
		style.FontPath = name
	}
	skin := b.skin
	if scoped == nil && b.hostBinding != nil {
		resolved := ResolvedStyle{slots, b.hostBinding.resources}
		if override, ok := resolved.Skin(); ok {
			skin = override
		}
	}
	labelPadding, hasLabelPadding := paddingFromSlots(labelSlots, padding)
	if scoped != nil && scoped.IconOnlyUsesHostPadding && b.text == "" && b.iconText != "" {
		labelPadding = padding
	}
	// Negative sentinels denote absent/auto preferences; CSS lengths are nonnegative.
	width, height := slots.Pixels("width", -1), slots.Pixels("height", -1)
	layers := binding.Surface()
	normalLayers := layers
	if normal := binding.Unsampled(); normal != binding {
		normalLayers = normal.Surface()
	}
	if b.iconText == "" && scoped == nil && padding == uniform && !hasLabelPadding && width < 0 && height < 0 && !normalLayers.HasLayers() {
		paint := b.cssPaint
		size, err := b.layout(context, constraints, style, nil, skin)
		if err == nil && layers.HasLayers() {
			// Motion can add visible layers, but cannot opt the caption into fitting.
			if paint == nil {
				paint = new(buttonCSSPaint)
			}
			*paint = buttonCSSPaint{
				surface:    layers.WithBackground(style.BackgroundColor, style.BorderRadius, style.Gradient, style.Background),
				plainLabel: true,
			}
			b.cssPaint = paint
		}
		return size, err
	}
	box := buttonCSSBox{padding: padding, labelPadding: labelPadding, width: width, height: height, surface: layers}
	if b.iconText != "" {
		box.icon, _ = binding.PartSlots("icon")
		box.reserveIcon = binding.ReserveIcon()
		if scoped != nil {
			box.sizeIconFont = scoped.SizeIconFont
		}
	}
	return b.layout(context, constraints, style, &box, skin)
}

func (b *Button) fitLabel(context *ui.LayoutContext, style Style, css *buttonCSSBox, width, height float32, textSize ui.Size, icon buttonIcon) error {
	p := css.labelPadding
	labelBox := ui.Rect{X: p.Left, Y: p.Top, Width: width - p.Horizontal(), Height: height - p.Vertical()}
	iconPaint, mixed := icon.place(labelBox, b.text != "")
	if mixed {
		labelBox.X += icon.advance()
		labelBox.Width -= icon.advance()
	}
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
	*b.cssPaint = buttonCSSPaint{surface: layers, label: label, labelBox: labelBox, labelSize: fittedSize, labelLeft: mixed}
	if iconPaint.text == "" {
		b.iconPaint = nil
	} else {
		if b.iconPaint == nil {
			b.iconPaint = new(buttonRun)
		}
		*b.iconPaint = iconPaint
	}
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
			b.paintBackground(background, borderBox)
		}
		context.Append(background.Commands())
	}
	if hasLayers {
		painter := surface.Painter{Context: context}
		if clip, ok := context.LocalClip(); ok {
			painter.EffectsClip = &clip
		}
		painter.SurfaceWithSkin(borderBox, css.surface, b.paintedSkin)
	}
	if css.plainLabel {
		return
	}
	if b.iconPaint != nil {
		b.iconPaint.paint(context, false)
	}
	label := buttonRun{text: css.label, font: b.style.FontPath, fontSize: b.style.FontSize,
		color: b.style.TextColor, size: css.labelSize, box: css.labelBox}
	label.paint(context, css.labelLeft)
}
