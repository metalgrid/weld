package widget

import (
	"image/color"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

func (b *hostCSSBinding) animate(ctx *ui.LayoutContext, binding presentation.Binding) presentation.Binding {
	if ctx == nil || !binding.HasTransitions() || b.defaults == nil {
		return binding
	}
	return b.animatePaint(ctx, binding, b.defaults.BorderRadius, false)
}

func (b *hostCSSBinding) animatePaint(ctx *ui.LayoutContext, binding presentation.Binding, radius float32, plainSwitch bool) presentation.Binding {
	if ctx == nil || b.defaults == nil {
		return binding
	}
	d := b.defaults
	paint := css.PaintDefaults{
		Text: color.NRGBA(d.TextColor), Background: color.NRGBA(d.BackgroundColor),
		Selection: color.NRGBA(d.SelectionColor), Shadow: color.NRGBA(d.ShadowColor),
		Radius: radius, Gradient: css.Gradient{None: true},
	}
	if g := d.Gradient; g != nil {
		paint.Gradient = css.Gradient{From: color.NRGBA(g.From), To: color.NRGBA(g.To), Direction: css.GradientDirection(g.Direction)}
	}
	return binding.Animate(motion.From(ctx), b, paint, plainSwitch)
}
