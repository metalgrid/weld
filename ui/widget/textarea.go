package widget

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/lineflow"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

type localMultiline = editor.Multiline

// TextArea edits one document on the UI thread. The viewport wraps by default.
type TextArea struct {
	compositionRevision, compositionSelection, compositionReset uint64
	styleMetadata
	localMultiline
	id                               ui.ID
	state                            *DocumentState
	preedit                          preedit
	focused, selecting, wrap, reveal bool
	lastPointer                      ui.Point
	preferredX                       float32
	verticalRevision                 uint64
	vertical                         bool
	frame                            areaFrame
	offset                           ui.Point
	caretRevision                    uint64
	upstream                         bool
	affinityRevision                 uint64
}

type areaFrame struct {
	style                            Style
	box, view                        ui.Rect
	lines                            []lineflow.Line
	stops                            []inputSelectionLayout
	height, width, preferred         float32
	cursor                           ui.Rect
	active, anchor                   int
	compositionStart, compositionEnd int
	edit                             preedit
	revision, valueRevision          uint64
}

// NewTextArea attaches state to one editor. Use a separate DocumentState for
// each editor. The callback runs synchronously after an edit, undo or redo.
func NewTextArea(id ui.ID, state *DocumentState, style Style, onChange func(string)) *TextArea {
	if state == nil {
		state = &DocumentState{}
	}
	state.onChange = onChange
	a := &TextArea{id: id, state: state, wrap: true, reveal: true, styleMetadata: styleMetadata{typeName: "text-area", defaultStyle: style}}
	editor.BindComposition(&a.localMultiline, a.cancelStaleComposition)
	return a
}

// ID returns the routing identifier.
func (a *TextArea) ID() ui.ID { return a.id }

// TabStop includes the editor in normal focus traversal.
func (*TextArea) TabStop() bool { return true }

// SetWrap enables soft line breaks. It does not change document text.
func (a *TextArea) SetWrap(wrap bool) {
	if a.wrap != wrap {
		a.wrap = wrap
		a.vertical = false
		a.upstream = false
		a.resetCaret()
	}
}

// SetStateMetadata ends pointer selection and composition on blur.
func (a *TextArea) SetStateMetadata(state ui.StateMetadata) {
	a.styleMetadata.SetStateMetadata(state)
	focused := state.Focus && !state.Disabled
	if focused != a.focused {
		a.focused = focused
		a.resetCaret()
		a.vertical = false
	}
	if !focused {
		a.preedit = preedit{}
		a.selecting = false
	}
}

func (a *TextArea) resetCaret() { a.caretRevision++; a.reveal = true }

// TextInputIntent requests normal native text input.
func (a *TextArea) TextInputIntent(*ui.EventContext) ui.TextInputIntent {
	return ui.TextInputIntent{Owner: a.id, Mode: ui.TextInputText}
}

// CursorAt selects the native text cursor over the editable box.
func (a *TextArea) CursorAt(local ui.Point) ui.Cursor {
	if !a.frame.box.Contains(a.frame.style.contentPoint(local)) {
		return ui.CursorDefault
	}
	return a.resolveCursor(ui.CursorText, false)
}

// Layout wraps the document in the parent allocation or the CSS box.
func (a *TextArea) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	if a.hostBinding == nil {
		return a.LayoutResolved(ctx, c, a.defaultStyle)
	}
	style, binding, err := a.resolveHostAndParts(ctx, a, false)
	if err != nil {
		return ui.Size{}, err
	}
	if part := newPartColors(binding, "selection"); part.hasFill {
		style.SelectionColor = part.fill
	}
	return a.layout(ctx, c, style, binding.Slots(presentation.Host))
}

// LayoutResolved uses a complete style instead of a file theme.
func (a *TextArea) LayoutResolved(ctx *ui.LayoutContext, c ui.Constraints, style Style) (ui.Size, error) {
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return a.layout(ctx, c, resolved, presentation.Slots{})
}

func (f *areaFrame) preview(s TextState, edit preedit) string {
	f.active, f.anchor = s.active, s.anchor
	f.edit = edit
	if edit.text == "" {
		return s.text
	}
	start, end := min(s.active, s.anchor), max(s.active, s.anchor)
	preview := normalizeDocument(edit.text)
	f.compositionStart, f.compositionEnd = start, start+len(preview)
	f.active = f.compositionEnd
	f.anchor = f.active
	if edit.start >= 0 {
		offset := func(n int64) int { return start + len(normalizeDocument(edit.text[:edit.byteOffset(n)])) }
		f.active = offset(int64(edit.start))
		f.anchor = offset(int64(edit.start) + int64(max(edit.length, 0)))
	}
	return s.text[:start] + preview + s.text[end:]
}

func (a *TextArea) layout(ctx *ui.LayoutContext, c ui.Constraints, style Style, host presentation.Slots) (ui.Size, error) {
	value := a.state.value
	if value.revision != a.verticalRevision {
		a.vertical = false
	}
	bounds := style.contentConstraints(c)
	size := ui.Size{Width: host.Pixels("width", bounds.Max.Width), Height: host.Pixels("height", bounds.Max.Height)}.Constrain(bounds)
	padding, _ := paddingFromSlots(host, uniformPadding(style.Padding))
	f := areaFrame{style: style, box: ui.Rect{Width: size.Width, Height: size.Height}, revision: value.revision, valueRevision: value.valueRevision}
	f.view = ui.Rect{X: padding.Left, Y: padding.Top, Width: max(0, size.Width-padding.Horizontal()), Height: max(0, size.Height-padding.Vertical())}
	edit := a.preedit
	if a.staleComposition() {
		edit = preedit{}
	}
	text := f.preview(value, edit)
	metrics, err := ctx.MeasureText("Mg", style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, err
	}
	if !(metrics.Height > 0 && metrics.Height <= math.MaxFloat32) {
		return ui.Size{}, errors.New("widget: invalid document line height")
	}
	f.height = metrics.Height
	// Limit the cache to this face and this layout pass. Font scale can
	// change between frames, even if the logical viewport stays the same.
	cache := make(map[string]ui.Size)
	measure := func(text, font string, size float32) (ui.Size, error) {
		if cached, ok := cache[text]; ok {
			return cached, nil
		}
		measured, err := ctx.MeasureText(text, font, size)
		if err == nil && len(cache) < 1024 {
			cache[text] = measured
		}
		return measured, err
	}
	options := lineflow.Options{Width: f.view.Width, Font: style.FontPath, Size: style.FontSize, Wrap: a.wrap && f.view.Width > 0, PreserveSpaces: true}
	f.lines, err = lineflow.Layout(text, options, measure)
	if err != nil {
		return ui.Size{}, err
	}
	for _, line := range f.lines {
		f.width = max(f.width, line.Width)
		for _, run := range line.Runs {
			f.height = max(f.height, run.Size.Height)
		}
	}
	if !finiteDimension(float32(len(f.lines)) * f.height) {
		return ui.Size{}, errors.New("widget: document height overflow")
	}
	f.stops = make([]inputSelectionLayout, len(f.lines))
	f.preferred = -1
	if a.vertical {
		f.preferred = a.preferredX
	}
	row := f.row(f.active, a.upstream && a.affinityRevision == value.revision && f.edit.text == "")
	if err := f.prepare(ctx, row, -1); err != nil {
		return ui.Size{}, err
	}
	if f.edit.text != "" {
		// Composition may combine with adjacent committed text. Select
		// whole graphemes, and keep the caret at the leading boundary.
		v := f.stops[row]
		f.active = v.floor(f.active)
		if edit.length <= 0 {
			f.anchor = f.active
		}
	}
	f.cursor = ui.Rect{X: f.x(row, f.active), Y: float32(row) * f.height, Width: min(1, f.view.Width), Height: f.height}
	offset := a.offset
	if a.reveal || f.revision != a.frame.revision || f.edit != a.frame.edit || f.view != a.frame.view || f.height != a.frame.height || f.width != a.frame.width {
		offset.X = showPosition(offset.X, f.cursor.X, f.cursor.Width, f.view.Width)
		offset.Y = showPosition(offset.Y, f.cursor.Y, f.cursor.Height, f.view.Height)
	}
	offset = f.clamp(offset)
	first, last := f.visible(offset)
	for i := first; i < last; i++ {
		if err := f.prepare(ctx, i, offset.X); err != nil {
			return ui.Size{}, err
		}
	}
	// Keyboard paging also needs the destination line outside the viewport.
	for _, delta := range []int{-1, 1, -f.page(), f.page()} {
		if err := f.prepare(ctx, min(len(f.lines)-1, max(0, row+delta)), offset.X); err != nil {
			return ui.Size{}, err
		}
	}
	if value != a.state.value || a.preedit != f.edit && !a.staleComposition() {
		return ui.Size{}, errors.New("widget: document changed during layout")
	}
	a.frame, a.offset, a.reveal = f, offset, false
	return style.outerSize(size).Constrain(c), nil
}

func showPosition(offset, start, length, view float32) float32 {
	if start < offset || length >= view {
		return start
	}
	return max(offset, start+length-view)
}
