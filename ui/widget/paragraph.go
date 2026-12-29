package widget

import (
	"errors"
	"fmt"
	"math"

	"github.com/metalgrid/weld/internal/lineflow"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// Paragraph displays multiline text wrapped to the width available from its parent.
type Paragraph struct {
	styleMetadata
	id       ui.ID
	text     string
	lineGap  float32
	maxLines int
	paint    paragraphPaint
}

type paragraphPaint struct {
	style Style
	box   ui.Rect
	cell  ui.Rect
	lines []paragraphLine
}

type paragraphLine struct {
	y    float32
	runs []lineflow.Run
}

// NewParagraph creates a wrapping text element with no line gap or line cap.
func NewParagraph(id ui.ID, text string, style Style) *Paragraph {
	return &Paragraph{id: id, text: text, typeName: "paragraph", defaultStyle: style}
}

// ID returns the stable paragraph identifier.
func (p *Paragraph) ID() ui.ID { return p.id }

// SetText updates the contents for the next successful layout.
func (p *Paragraph) SetText(text string) { p.text = text }

// SetLineGap sets the space between lines. Layout rejects negative or nonfinite gaps.
func (p *Paragraph) SetLineGap(gap float32) { p.lineGap = gap }

// SetMaxLines limits the number of lines, with an ellipsis when text is truncated.
// Zero leaves the count unlimited. Layout rejects negative counts.
func (p *Paragraph) SetMaxLines(n int) { p.maxLines = n }

// Layout wraps to the available width and reports the height of the resulting
// lines, subject to the parent bounds and any explicit CSS dimensions.
func (p *Paragraph) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if p.hostBinding != nil {
		style, binding, err := p.resolveHostAndParts(p, false)
		if err != nil {
			return ui.Size{}, err
		}
		return p.layout(context, constraints, style, binding.Slots(presentation.Host))
	}
	return p.LayoutResolved(context, constraints, p.defaultStyle)
}

// LayoutResolved lays out the paragraph with a complete style, bypassing the
// file theme without changing the constructor defaults.
func (p *Paragraph) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return p.layout(context, constraints, resolved, presentation.Slots{})
}

func (p *Paragraph) layout(context *ui.LayoutContext, constraints ui.Constraints, style Style, host presentation.Slots) (ui.Size, error) {
	// Snapshot the inputs before calling a measurer, which may call setters.
	text, gap, maxLines := p.text, p.lineGap, p.maxLines
	var errs []error
	if !finiteDimension(gap) || gap < 0 {
		errs = append(errs, errors.New("widget: paragraph line gap must be finite and nonnegative"))
	}
	if maxLines < 0 {
		errs = append(errs, errors.New("widget: paragraph max lines must be nonnegative"))
	}
	if err := errors.Join(errs...); err != nil {
		return ui.Size{}, err
	}

	padding, _ := paddingFromSlots(host, uniformPadding(style.Padding))
	bounds := style.contentConstraints(constraints)
	preferredWidth := host.Pixels("width", -1)
	naturalWidth := preferredWidth < 0 && constraints.Max.Width >= math.MaxFloat32
	if preferredWidth < 0 {
		preferredWidth = min(bounds.Max.Width, math.MaxFloat32)
	}
	preferredHeight := host.Pixels("height", -1)
	box := ui.Size{Width: preferredWidth, Height: min(bounds.Max.Height, math.MaxFloat32)}
	if preferredHeight >= 0 {
		box.Height = preferredHeight
	}
	box = box.Constrain(bounds)
	width := max(0, box.Width-padding.Horizontal())
	height := max(0, box.Height-padding.Vertical())

	paint := paragraphPaint{style: style}
	var contentWidth float32
	var contentHeight float64
	if height > 0 {
		metrics, err := context.MeasureText("Mg", style.FontPath, style.FontSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: measure paragraph %q line height: %w", p.id, err)
		}
		if !finiteDimension(metrics.Height) || metrics.Height < 0 {
			return ui.Size{}, fmt.Errorf("widget: measure paragraph %q: invalid line height %g", p.id, metrics.Height)
		}
		options := lineflow.Options{Width: width, Font: style.FontPath, Size: style.FontSize, MaxLines: maxLines, Wrap: true}
		if advance := float64(metrics.Height) + float64(gap); advance > 0 {
			// The shortest possible advance bounds the number of lines whose
			// tops can intersect the clip, including a partial final line.
			visible := math.Ceil(float64(height) / advance)
			if gap > 0 && preferredHeight < 0 {
				// One later line distinguishes a clipped gap from the natural end.
				visible++
			}
			if visible < float64(math.MaxInt) {
				options.VisibleLines = int(visible)
			}
		}
		lines, err := lineflow.Layout(text, options, context.MeasureText)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: lay out paragraph %q: %w", p.id, err)
		}
		for i, line := range lines {
			if i > 0 {
				contentHeight += float64(gap)
			}
			if contentHeight >= float64(height) {
				break
			}
			contentWidth = max(contentWidth, line.Width)
			lineHeight := metrics.Height
			for _, run := range line.Runs {
				lineHeight = max(lineHeight, run.Size.Height)
			}
			if len(line.Runs) > 0 {
				paint.lines = append(paint.lines, paragraphLine{y: float32(contentHeight), runs: line.Runs})
			}
			contentHeight += float64(lineHeight)
		}
	}

	if naturalWidth {
		box.Width = contentWidth + padding.Horizontal()
	}
	if preferredHeight < 0 {
		box.Height = float32(min(contentHeight+float64(padding.Vertical()), math.MaxFloat32))
	}
	size := style.outerSize(box.Constrain(bounds)).Constrain(constraints)
	insets := style.layoutInsets()
	paint.box = ui.Rect{Width: max(0, size.Width-insets.Horizontal()), Height: max(0, size.Height-insets.Vertical())}
	paint.cell = ui.Rect{
		X: padding.Left, Y: padding.Top,
		Width:  max(0, paint.box.Width-padding.Horizontal()),
		Height: max(0, paint.box.Height-padding.Vertical()),
	}
	p.paint = paint
	return size, nil
}

// Paint draws the last successfully laid out paragraph without measuring text.
func (p *Paragraph) Paint(context *ui.PaintContext) {
	paint := &p.paint
	if paint.box.Width <= 0 || paint.box.Height <= 0 {
		return
	}
	box := context.Child(paint.style.contentOrigin())
	paint.style.paintBackground(box, paint.box)
	context.Append(box.Commands())
	if paint.cell.Width <= 0 || paint.cell.Height <= 0 || paint.style.TextColor.A == 0 {
		return
	}
	box = box.Child(ui.Point{X: paint.cell.X, Y: paint.cell.Y})
	box.SetClip(ui.Rect{Width: paint.cell.Width, Height: paint.cell.Height})
	for _, line := range paint.lines {
		if line.y >= paint.cell.Height {
			break
		}
		for _, run := range line.runs {
			box.Add(ui.PaintCommand{
				Type: ui.PaintText, Text: run.Text,
				Rect:  ui.Rect{X: run.X, Y: line.y, Width: run.Size.Width, Height: run.Size.Height},
				Color: paint.style.TextColor, FontPath: paint.style.FontPath, FontSize: paint.style.FontSize,
			})
		}
	}
	context.Append(box.Commands())
}

// HandleEvent ignores input for a paragraph.
func (*Paragraph) HandleEvent(*ui.EventContext, ui.Event) bool { return false }
