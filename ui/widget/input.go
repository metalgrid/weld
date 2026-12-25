package widget

import (
	"errors"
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
}

type textBox struct {
	styleMetadata
	id          ui.ID
	state       *TextState
	style       Style
	onChange    func(string)
	mask        bool
	placeholder string
	display     string
	width       float32
	height      float32
	textSize    ui.Size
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
	if b.state.Text() == "" && b.placeholder != "" {
		return b.placeholder
	}
	if b.mask {
		count, _ := b.state.graphemeStats()
		return strings.Repeat("•", count)
	}
	return b.state.Text()
}

// Layout requires text state and returns style or measurement errors before
// caching the displayed text and dimensions.
func (b *textBox) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return b.layout(context, constraints, b.preedit)
}

func (b *textBox) layout(context *ui.LayoutContext, constraints ui.Constraints, edit preedit) (ui.Size, error) {
	b.composition = preeditDisplay{}
	if b.state == nil {
		return ui.Size{}, errors.New("widget: text state is required")
	}
	if err := b.resolveStyle(context, b, &b.style); err != nil {
		return ui.Size{}, err
	}
	if err := b.style.validate(); err != nil {
		return ui.Size{}, err
	}
	display := b.displayText()
	if display == "" {
		display = " "
	}
	b.display = display
	textSize, err := context.MeasureText(display, b.style.FontPath, b.style.FontSize)
	if err != nil {
		return ui.Size{}, err
	}
	b.textSize = textSize
	if edit.text != "" && !b.mask {
		composition, err := b.measurePreedit(context, edit)
		if err != nil {
			return ui.Size{}, err
		}
		b.composition = composition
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

// measurePreedit shapes the combined display as one run and estimates selection
// bounds using prefix widths. It does not change the field's committed layout.
func (b *textBox) measurePreedit(context *ui.LayoutContext, edit preedit) (preeditDisplay, error) {
	committed := b.state.Text()
	display := preeditDisplay{edit: edit, text: committed + edit.text}
	size, err := context.MeasureText(display.text, b.style.FontPath, b.style.FontSize)
	if err != nil {
		return preeditDisplay{}, err
	}
	display.size = size
	var startX float32
	if committed != "" {
		startX = min(b.textSize.Width, size.Width)
	}
	display.underline = ui.Rect{X: startX, Y: max(0, size.Height-1), Width: size.Width - startX, Height: 1}
	if edit.start >= 0 && edit.length > 0 {
		start := edit.byteOffset(int64(edit.start))
		end := edit.byteOffset(int64(edit.start) + int64(edit.length))
		if end > start {
			widthAt := func(offset int) (float32, error) {
				switch offset {
				case 0:
					return startX, nil
				case len(edit.text):
					return size.Width, nil
				}
				prefix, err := context.MeasureText(display.text[:len(committed)+offset], b.style.FontPath, b.style.FontSize)
				return min(prefix.Width, size.Width), err
			}
			left, err := widthAt(start)
			if err != nil {
				return preeditDisplay{}, err
			}
			right, err := widthAt(end)
			if err != nil {
				return preeditDisplay{}, err
			}
			display.selection = ui.Rect{X: left, Width: max(0, right-left), Height: size.Height}
		}
	}
	return display, nil
}

// Paint emits the border, background, and display text inside the content clip.
// The display text is captured during layout so painting does not edit state.
func (b *textBox) Paint(context *ui.PaintContext) {
	b.paint(context, b.preedit)
}

func (b *textBox) paint(context *ui.PaintContext, edit preedit) {
	contentContext := context.Child(b.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: b.width, Height: b.height})
	b.style.paintRect(contentContext, ui.Rect{Width: b.width, Height: b.height}, b.style.SelectionColor)
	b.style.paintRect(contentContext, ui.Rect{
		X:      1,
		Y:      1,
		Width:  max(0, b.width-2),
		Height: max(0, b.height-2),
	}, b.style.BackgroundColor)
	textContext := contentContext.Child(ui.Point{X: b.style.Padding, Y: b.style.Padding})
	display, size := b.display, b.textSize
	// Do not paint a cached composition after it has changed or been cancelled.
	composing := !b.mask && edit.text != "" && b.composition.edit == edit
	if composing {
		display, size = b.composition.text, b.composition.size
		if selection := b.composition.selection; selection.Width > 0 {
			textContext.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: selection, Color: b.style.SelectionColor})
		}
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
		before := b.state.Text()
		for _, r := range event.Text {
			if r >= 32 && r != 127 {
				b.state.Append(string(r))
			}
		}
		if before != b.state.Text() {
			b.notify()
		}
		return true
	}
	return false
}
