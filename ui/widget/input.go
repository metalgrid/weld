package widget

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/metalgrid/weld/ui"
)

// TextState stores editable text outside an input element.
type TextState struct {
	text string
}

// NewTextState creates an empty text state.
func NewTextState() *TextState {
	return &TextState{}
}

// Text returns the current text.
func (s *TextState) Text() string {
	if s == nil {
		return ""
	}
	return s.text
}

// SetText replaces the current text.
func (s *TextState) SetText(text string) {
	if s != nil {
		s.text = text
	}
}

// Append adds text to the current value.
func (s *TextState) Append(text string) {
	if s != nil {
		s.text += text
	}
}

// Backspace removes the last extended grapheme cluster.
func (s *TextState) Backspace() {
	if s == nil || s.text == "" {
		return
	}
	_, lastStart := s.graphemeStats()
	s.text = s.text[:lastStart]
}

// graphemeStats counts clusters and locates the last one in the original text.
// Segment only valid UTF-8 runs; each malformed byte is a standalone unit so
// backspace makes progress without rewriting or discarding neighboring text.
func (s *TextState) graphemeStats() (count, lastStart int) {
	scan := func(start, end int) {
		iter := graphemes.FromString(s.text[start:end])
		for iter.Next() {
			count++
			lastStart = start + iter.Start()
		}
	}

	start := 0
	for i, r := range s.text {
		if r != utf8.RuneError {
			continue
		}
		if _, size := utf8.DecodeRuneInString(s.text[i:]); size == 1 {
			scan(start, i)
			count++
			lastStart = i
			start = i + 1
		}
	}
	scan(start, len(s.text))
	return count, lastStart
}

// preedit retains SDL character offsets, including unknown values, until the
// next edit, commit, or cancellation. It is never part of TextState.
type preedit struct {
	text          string
	start, length int32
}

// byteOffset converts a known code-point offset to a UTF-8 boundary. Offsets
// beyond the preedit end are clipped; unknown offsets are not converted.
func (p preedit) byteOffset(characters int64) int {
	for offset := range p.text {
		if characters == 0 {
			return offset
		}
		characters--
	}
	return len(p.text)
}

type preeditDisplay struct {
	edit      preedit
	text      string
	size      ui.Size
	underline ui.Rect
	selection ui.Rect
	caret     ui.Rect
}

type textBox struct {
	styleMetadata
	id          ui.ID
	state       *TextState
	style       Style
	resolved    bool
	onChange    func(string)
	mask        bool
	placeholder string
	display     string
	width       float32
	height      float32
	textSize    ui.Size
	caret       ui.Rect
	preedit     preedit
	composition preeditDisplay
}

// InputBox is an editable element backed by external text state. A nil state
// is rejected during layout.
type InputBox struct {
	textBox
}

// PasswordBox masks the editable value while preserving the same input contract.
type PasswordBox struct {
	textBox
}

// NewInputBox creates a text input box.
func NewInputBox(id ui.ID, state *TextState, style Style, onChange func(string)) *InputBox {
	return &InputBox{id: id, state: state, style: style, onChange: onChange, typeName: "input", defaultStyle: style}
}

// NewPasswordBox creates a masked password input box.
func NewPasswordBox(id ui.ID, state *TextState, style Style, onChange func(string)) *PasswordBox {
	return &PasswordBox{id: id, state: state, style: style, onChange: onChange, mask: true, typeName: "password", defaultStyle: style}
}

func (b *textBox) ID() ui.ID {
	return b.id
}

// TextInputIntent requests native entry only when there is backing text state.
func (b *textBox) TextInputIntent(*ui.EventContext) ui.TextInputIntent {
	if b.state == nil {
		return ui.TextInputIntent{}
	}
	mode := ui.TextInputText
	if b.mask {
		mode = ui.TextInputPassword
	}
	return ui.TextInputIntent{Owner: b.id, Mode: mode}
}

// SetStateMetadata clears composition when this editor loses focus or is disabled.
func (b *textBox) SetStateMetadata(state ui.StateMetadata) {
	b.styleMetadata.SetStateMetadata(state)
	if !state.Focus || state.Disabled {
		b.clearPreedit()
	}
}

func (b *textBox) clearPreedit() {
	b.preedit = preedit{}
	b.composition = preeditDisplay{}
}

func (b *textBox) updatePreedit(event ui.Event) {
	b.clearPreedit()
	if event.Text != "" {
		b.preedit = preedit{text: event.Text, start: event.EditStart, length: event.EditLength}
	}
}

// SetPlaceholder changes the placeholder shown for an empty value.
func (b *textBox) SetPlaceholder(placeholder string) {
	b.placeholder = placeholder
}

func (b *textBox) displayText() string {
	if b.state == nil {
		return ""
	}
	if b.state.Text() == "" {
		// Anchor placeholders at the start; they are not editable text.
		return makeInputWindow("", preedit{text: b.placeholder, start: 0}, false).text
	}
	return makeInputWindow(b.state.Text(), preedit{}, b.mask).text
}

// Layout requires text state and returns style or measurement errors before
// caching the displayed text and dimensions.
func (b *textBox) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return b.layout(context, constraints, b.preedit, b.focused())
}

// LayoutResolved lays out the text box with a complete style for this call.
// It bypasses stylesheet and inline declarations without changing them or the
// constructor defaults. SelectionColor paints only the preedit selection, not
// the outer well. Focus and composition stay on the same text box.
func (b *textBox) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	// As with legacy declarations, a slice without an image path is not a background.
	if style.Background != nil && style.Background.Path == "" {
		style.Background = nil
	}
	return b.layoutWithStyle(context, constraints, b.preedit, b.focused(), &style)
}

func (b *textBox) focused() bool {
	state := b.StateMetadata()
	return state.Focus && !state.Disabled
}

func (b *textBox) layout(context *ui.LayoutContext, constraints ui.Constraints, edit preedit, focused bool) (ui.Size, error) {
	return b.layoutWithStyle(context, constraints, edit, focused, nil)
}

func (b *textBox) layoutWithStyle(context *ui.LayoutContext, constraints ui.Constraints, edit preedit, focused bool, resolved *Style) (ui.Size, error) {
	b.composition = preeditDisplay{}
	b.caret = ui.Rect{}
	if b.state == nil {
		return ui.Size{}, errors.New("widget: text state is required")
	}
	style := resolved
	if style == nil {
		if err := b.resolveStyle(context, b, &b.style); err != nil {
			return ui.Size{}, err
		}
		style = &b.style
	}
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	if resolved != nil {
		if !style.hasFiniteDimensions() {
			return ui.Size{}, errors.New("widget: resolved style dimensions must be finite")
		}
		b.style = style.clone()
	}
	b.resolved = resolved != nil
	display := b.displayText()
	if display == "" {
		display = " "
	}
	b.display = display
	empty := b.state.Text() == ""
	composing := focused && !b.mask && edit.text != ""
	var geometry ui.TextGeometry
	var shaped bool
	run := display
	if empty {
		run = ""
	}
	var window inputWindow
	if composing {
		window = makeInputWindow(b.state.Text(), edit, false)
		run = window.text
	}
	if focused || !empty {
		var err error
		geometry, err = context.ShapeText(run, b.style.FontPath, b.style.FontSize)
		if err != nil && !errors.Is(err, ui.ErrTextShapeUnsupported) {
			return ui.Size{}, fmt.Errorf("widget: shape text box %q: %w", b.id, err)
		}
		shaped = err == nil
	}

	// Composition does not change the field's committed layout, and a
	// placeholder (or spacer) is painted but is not part of the editable run.
	textSize := geometry.Size
	if !shaped || composing || empty {
		var err error
		textSize, err = context.MeasureText(display, b.style.FontPath, b.style.FontSize)
		if err != nil {
			return ui.Size{}, err
		}
	}
	b.textSize = textSize
	b.caret = ui.Rect{X: textSize.Width, Height: textSize.Height}
	if shaped && !composing {
		b.caret = geometry.EndCaret
	}
	if empty {
		b.caret.X = 0
	}
	if composing {
		var err error
		b.composition, err = b.layoutPreedit(context, edit, window, geometry, shaped)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout preedit for %q: %w", b.id, err)
		}
	}
	contentConstraints := b.style.contentConstraints(constraints)
	contentSize := ui.Size{
		Width:  max(120, textSize.Width+2*b.style.Padding),
		Height: textSize.Height + 2*b.style.Padding,
	}.Constrain(contentConstraints)
	size := b.style.outerSize(contentSize).Constrain(constraints)
	insets := b.style.layoutInsets()
	b.width = max(0, size.Width-insets.Horizontal())
	b.height = max(0, size.Height-insets.Vertical())
	return size, nil
}

// Typed callers do not get the legacy parser's finite-number checks.
func (s Style) hasFiniteDimensions() bool {
	finite := func(n float32) bool { return !math.IsNaN(float64(n)) && !math.IsInf(float64(n), 0) }
	edgesFinite := func(e ui.Edges) bool { return finite(e.Top) && finite(e.Right) && finite(e.Bottom) && finite(e.Left) }
	return finite(s.FontSize) && finite(s.Padding) && finite(s.IndicatorSize) && finite(s.ItemGap) &&
		edgesFinite(s.Margin) && (s.Background == nil || edgesFinite(s.Background.Slice))
}

// layoutPreedit places all decorations in the same display window. Without
// shaping geometry, it measures only prefixes of that window.
func (b *textBox) layoutPreedit(context *ui.LayoutContext, edit preedit, window inputWindow, geometry ui.TextGeometry, shaped bool) (preeditDisplay, error) {
	run := window.text
	size := geometry.Size
	if !shaped {
		var err error
		size, err = context.MeasureText(run, b.style.FontPath, b.style.FontSize)
		if err != nil {
			return preeditDisplay{}, err
		}
	}
	caretAt := func(offset int, trailing bool) (ui.Rect, error) {
		if shaped {
			// Use the leading edge for a caret. Expand a nonempty range to
			// include every touched cluster, even across the preedit seam.
			for _, cluster := range geometry.Clusters {
				if cluster.Start < offset && offset < cluster.End {
					offset = cluster.Start
					if trailing {
						offset = cluster.End
					}
					break
				}
			}
			return geometry.CaretAt(offset)
		}
		width := size.Width
		switch offset {
		case 0:
			width = 0
		case len(run):
		default:
			prefix, err := context.MeasureText(run[:offset], b.style.FontPath, b.style.FontSize)
			if err != nil {
				return ui.Rect{}, err
			}
			width = prefix.Width
		}
		return ui.Rect{X: min(width, size.Width), Height: size.Height}, nil
	}
	first, err := caretAt(window.preeditStart, false)
	if err != nil {
		return preeditDisplay{}, err
	}
	last, err := caretAt(len(run), true)
	if err != nil {
		return preeditDisplay{}, err
	}
	caret, err := caretAt(window.caret, false)
	if err != nil {
		return preeditDisplay{}, err
	}
	display := preeditDisplay{
		edit: edit, text: run, size: size, caret: caret,
		underline: ui.Rect{X: first.X, Y: max(0, size.Height-1), Width: max(0, last.X-first.X), Height: 1},
	}
	if window.selectionEnd > window.caret {
		right, err := caretAt(window.selectionEnd, true)
		if err != nil {
			return preeditDisplay{}, err
		}
		display.selection = ui.Rect{X: caret.X, Width: max(0, right.X-caret.X), Height: size.Height}
	}
	return display, nil
}

// Paint emits the border, background, and display text inside the content clip.
// The display text is captured during layout so painting does not edit state.
func (b *textBox) Paint(context *ui.PaintContext) {
	var owner ui.ID
	if b.focused() {
		owner = b.id
	}
	b.paint(context, b.preedit, owner)
}

func (b *textBox) paint(context *ui.PaintContext, edit preedit, owner ui.ID) {
	contentContext := context.Child(b.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: b.width, Height: b.height})
	var wellColor ui.Color
	if !b.resolved {
		wellColor = b.style.SelectionColor
	}
	b.style.paintRect(contentContext, ui.Rect{Width: b.width, Height: b.height}, wellColor)
	b.style.paintRect(contentContext, ui.Rect{
		X:      1,
		Y:      1,
		Width:  max(0, b.width-2),
		Height: max(0, b.height-2),
	}, b.style.BackgroundColor)
	display, size, caret := b.display, b.textSize, b.caret
	// Do not paint a cached composition after it has changed or been cancelled.
	composing := owner != "" && !b.mask && edit.text != "" && b.composition.edit == edit
	if composing {
		display, size, caret = b.composition.text, b.composition.size, b.composition.caret
	}
	padding := b.style.Padding
	left := min(padding, b.width/2)
	visibleWidth := b.width - 2*left
	caret.Width = min(1, visibleWidth)
	// Translate the run and its decorations together. Reserve a pixel for
	// the caret even while unfocused so the text does not jump on focus.
	visibleCaret := min(max(0, caret.X), visibleWidth-caret.Width)
	viewport := contentContext.Child(ui.Point{X: left, Y: padding})
	viewport.SetClip(ui.Rect{Width: visibleWidth, Height: max(0, b.height-2*padding)})
	textContext := viewport.Child(ui.Point{X: visibleCaret - caret.X})
	if selection := b.composition.selection; composing && selection.Width > 0 {
		textContext.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: selection, Color: b.style.SelectionColor})
	}
	textContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: size.Width, Height: size.Height},
		Color:    b.style.TextColor,
		Text:     display,
		FontPath: b.style.FontPath,
		FontSize: b.style.FontSize,
	})
	if underline := b.composition.underline; composing && underline.Width > 0 {
		textContext.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: underline, Color: b.style.TextColor})
	}
	if owner != "" {
		if caret.Width > 0 {
			textContext.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: caret, Color: b.style.TextColor})
		}
		// Report the field clipped by its ancestors, not by the text viewport.
		contentContext.ReportTextInputArea(ui.TextInputArea{
			Owner: owner, Bounds: ui.Rect{Width: b.width, Height: b.height}, Cursor: left + visibleCaret,
		})
	}
	contentContext.Append(textContext.Commands())
	context.Append(contentContext.Commands())
}

func (b *textBox) notify() {
	if b.onChange != nil {
		b.onChange(b.state.Text())
	}
}

// HandleEvent keeps preedit separate from the editing keys and text commits
// that can change the value and notify its listener.
func (b *textBox) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != b.id || b.state == nil {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(b.id) == nil
	case ui.EventTextEditing:
		if b.mask || !b.StateMetadata().Focus || context.IsDisabled(b) {
			return false
		}
		b.updatePreedit(event)
		return true
	case ui.EventKeyDown:
		if event.Key == "Escape" && b.preedit.text != "" {
			b.clearPreedit()
			return true
		}
		if event.Key != "Backspace" {
			return false
		}
		if b.preedit.text != "" {
			// SDL updates the composition through text editing events.
			return true
		}
		before := b.state.Text()
		b.state.Backspace()
		if before != b.state.Text() {
			b.notify()
		}
		return true
	case ui.EventTextInput:
		b.clearPreedit()
		// Copy surviving byte ranges rather than re-encoding runes. This
		// preserves malformed bytes and appends the whole paste only once.
		var filtered strings.Builder
		start := 0
		for i, r := range event.Text {
			if r < 32 || r == 127 {
				filtered.WriteString(event.Text[start:i])
				start = i + 1
			}
		}
		text := event.Text
		if start != 0 {
			filtered.WriteString(text[start:])
			text = filtered.String()
		}
		if text != "" {
			b.state.Append(text)
			b.notify()
		}
		return true
	}
	return false
}
