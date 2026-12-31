package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

type checkboxCSSPaint struct {
	choiceCSSPaint
	mark choiceText
}

func (c *Checkbox) layoutCSS(context *ui.LayoutContext, constraints ui.Constraints, checked bool, scoped presentation.LayoutStyle) (ui.Size, error) {
	layout := choiceCSSLayout{id: c.id, kind: c.typeName}
	decorated, err := layout.resolve(context, &c.styleMetadata, checked, "font-size", scoped)
	if err != nil {
		return ui.Size{}, err
	}
	style := layout.styles[layout.active]
	if !decorated {
		size, err := c.layoutPlain(context, constraints, style)
		if err == nil {
			c.plainCSS = layout.sample
		}
		return size, err
	}
	size, row, paint, err := layout.layout(context, constraints, choiceCaption(c.label, scoped))
	if err != nil {
		return ui.Size{}, err
	}

	indicator := paint.indicator
	mark := &layout.slots[1]
	icon := choiceText{box: indicator, font: icons.FontIdentifier, fontSize: mark.markSize, color: mark.markColor}
	if icon.color.A != 0 && indicator.Width > 0 && indicator.Height > 0 {
		if icon.fontSize < 0 {
			// Use the caption's size when there is room, but do not generate
			// a mark smaller than the minimum readable logical size.
			const minMarkFontSize = 6
			room := min(indicator.Width, indicator.Height)
			icon.fontSize = 0
			if room >= minMarkFontSize {
				icon.fontSize = min(room, max(minMarkFontSize, style.FontSize))
			}
		}
		if icon.fontSize > 0 {
			if scoped.Choice != nil && scoped.Choice.SizeMarkFont != nil {
				icon.fontSize = scoped.Choice.SizeMarkFont(icon.fontSize)
			}
			measure := textfit.Measurer(context.MeasureText)
			icon.text, icon.size, err = measure.Fit(string(icons.IconCheck), icon.font, icon.fontSize, indicator.Width)
			if err != nil {
				return ui.Size{}, fmt.Errorf("widget: fit checkbox %q mark: %w", c.id, err)
			}
		}
	}

	if c.cssPaint == nil {
		c.cssPaint = new(checkboxCSSPaint)
	}
	*c.cssPaint = checkboxCSSPaint{choiceCSSPaint: paint, mark: icon}
	c.plainCSS = presentation.Binding{}
	c.style, c.width, c.height = style, row.Width, row.Height
	return size, nil
}

func (c *Checkbox) paintCSS(context *ui.PaintContext, row ui.Rect) {
	paint := c.cssPaint
	paint.paint(context, row, c.style, c.state.Checked(), func(painter surface.Painter) {
		paint.mark.paint(painter.Context, true)
	})
}
