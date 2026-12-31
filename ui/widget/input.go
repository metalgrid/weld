package widget

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/caret"
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/ime"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
)

// TextState stores committed text and its selection for [InputBox] or
// [PasswordBox]. Its zero value is empty with the caret at byte offset zero.
// In-progress input method composition belongs to the widget, not this state.
// Direct edits to TextState do not invoke the widget's change callback.
type TextState struct {
	text              string
	anchor, active    int
	revision          uint64
	valueRevision     uint64
	selectionRevision uint64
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

// SetText replaces the current text. If the value changes, the selection
// collapses at the end of the new text.
func (s *TextState) SetText(text string) {
	if s != nil && s.text != text {
		s.text = text
		s.updateSelection(len(text), len(text), true)
	}
}

// Append adds text at the end of the current value, regardless of the
// selection. A nonempty append collapses the selection at the new end.
func (s *TextState) Append(text string) {
	if s != nil && text != "" {
		s.SetText(s.text + text)
	}
}

// Backspace removes the final extended grapheme cluster, regardless of the
// selection, and collapses the selection at the new end.
func (s *TextState) Backspace() {
	if s != nil && s.text != "" {
		s.SetText(s.text[:s.graphemeBefore(len(s.text))])
	}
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
	accessibleName string

	id            ui.ID
	state         *TextState
	style         Style
	resolved      bool
	onChange      func(string)
	mask          bool
	placeholder   string
	display       string
	width         float32
	height        float32
	textSize      ui.Size
	caret         ui.Rect
	selection     ui.Color
	viewport      ui.Rect
	selectionView inputSelectionLayout
	cssSurface    *surface.Style
	preedit       preedit
	composition   preeditDisplay
	caretFocus    bool
	caretRevision uint64
	selecting     bool
	selectionX    float32
}

// InputBox is an editable element backed by external text state. A nil state
// is rejected during layout.
type InputBox struct {
	textBox
	bindingSlot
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

// ID returns the stable element ID supplied to the constructor.
func (b *textBox) ID() ui.ID {
	return b.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*textBox) TabStop() bool { return true }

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

// SetStateMetadata ends composition and pointer selection when focus is lost.
func (b *textBox) SetStateMetadata(state ui.StateMetadata) {
	b.styleMetadata.SetStateMetadata(state)
	focused := b.focused()
	b.setCaretFocus(focused)
	if !focused {
		b.selecting = false
		b.clearPreedit()
	}
}

func (b *textBox) setCaretFocus(focused bool) {
	if b.caretFocus != focused {
		b.caretFocus = focused
		b.caretRevision++
	}
}

func (b *textBox) clearPreedit() { b.setPreedit(preedit{}) }

func (b *textBox) updatePreedit(event ui.Event) {
	if event.Text != "" {
		b.selecting = false
	}
	var edit preedit
	if event.Text != "" {
		b.selecting = false
		edit = preedit{text: event.Text, start: event.EditStart, length: event.EditLength}
	}
	b.setPreedit(edit)
}

func (b *textBox) setPreedit(edit preedit) {
	if edit != b.preedit {
		b.caretRevision++
	}
	b.preedit = edit
	b.composition = preeditDisplay{}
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

// Layout resolves the input style and measures the text and any composition.
func (b *InputBox) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if scoped, ok := presentation.TakeLayoutStyle(b, context); ok {
		return b.layoutWithStyle(context, constraints, b.preedit, b.focused(), nil, &scoped)
	}
	return b.textBox.Layout(context, constraints)
}

// LayoutResolved lays out the text box with a complete style for this call.
// It bypasses the file theme without changing the constructor defaults.
// SelectionColor paints selection, not the outer well. Focus and composition
// stay on the same text box.
func (b *textBox) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return b.layoutWithStyle(context, constraints, b.preedit, b.focused(), &style, nil)
}

func (b *textBox) focused() bool {
	state := b.StateMetadata()
	return state.Focus && !state.Disabled
}

func (b *textBox) layout(context *ui.LayoutContext, constraints ui.Constraints, edit preedit, focused bool) (ui.Size, error) {
	return b.layoutWithStyle(context, constraints, edit, focused, nil, nil)
}

func (b *textBox) layoutWithStyle(context *ui.LayoutContext, constraints ui.Constraints, edit preedit, focused bool, resolved *Style, scoped *presentation.LayoutStyle) (ui.Size, error) {
	if b.state == nil {
		return ui.Size{}, errors.New("widget: text state is required")
	}
	// Shape and measure callbacks can edit the state during layout.
	value, valueRevision := b.state.Text(), b.state.valueRevision
	anchor, active := b.state.Selection()
	var style Style
	var binding presentation.Binding
	var err error
	switch {
	case scoped != nil:
		binding = scoped.Binding
		style, err = b.resolveScopedHostStyle(b.ID(), *scoped)
	case resolved != nil:
		style, err = resolved.resolvedCopy()
	case b.hostBinding != nil:
		style, binding, err = b.resolveHostAndParts(context, b, false)
	default:
		style = b.defaultStyle.clone()
		err = style.validate()
	}
	if err != nil {
		return ui.Size{}, err
	}
	empty := value == ""
	composing := focused && !b.mask && edit.text != ""
	needSelection := !composing || anchor != len(value) || active != len(value)
	var committed inputWindow
	var boundaries []inputBoundary
	if needSelection {
		committed, boundaries = makeSelectionWindow(value, anchor, active, b.mask)
	} else {
		// An append composition only needs the committed size and end caret.
		committed = makeInputWindow(value, preedit{}, b.mask)
	}
	display := committed.text
	if empty {
		// The placeholder is not editable text.
		display = makeInputWindow("", preedit{text: b.placeholder, start: 0}, false).text
	}
	if display == "" {
		display = " "
	}
	var geometry ui.TextGeometry
	var shaped bool
	window := committed
	var underlineEnd int
	if composing {
		window, underlineEnd = makeCompositionWindow(value, anchor, active, edit)
	}
	run := window.text
	if focused || !empty {
		geometry, err = context.ShapeText(run, style.FontPath, style.FontSize)
		if err != nil && !errors.Is(err, ui.ErrTextShapeUnsupported) {
			return ui.Size{}, fmt.Errorf("widget: shape text box %q: %w", b.id, err)
		}
		shaped = err == nil
	}

	// Composition does not change the field's committed layout, and a
	// placeholder (or spacer) is painted but is not part of the editable run.
	textSize := geometry.Size
	if !shaped || composing || empty {
		textSize, err = context.MeasureText(display, style.FontPath, style.FontSize)
		if err != nil {
			return ui.Size{}, err
		}
	}
	caret := ui.Rect{X: textSize.Width, Height: textSize.Height}
	var selectionView inputSelectionLayout
	if needSelection {
		committedGeometry := geometry
		if composing {
			committedGeometry = ui.TextGeometry{}
		}
		selectionView, caret, err = committed.selectionLayout(context, style, boundaries, anchor, active, textSize, committedGeometry, shaped && !composing)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout selection for %q: %w", b.id, err)
		}
	}
	if empty {
		caret.X = 0
	}
	var composition preeditDisplay
	if composing {
		composition, err = edit.layout(context, style, window, underlineEnd, geometry, shaped)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout preedit for %q: %w", b.id, err)
		}
	}

	slots := binding.Slots(presentation.Host)
	uniform := uniformPadding(style.Padding)
	padding, _ := paddingFromSlots(slots, uniform)
	width, height := slots.Pixels("width", -1), slots.Pixels("height", -1)
	preferred := ui.Size{Width: max(120, textSize.Width+padding.Horizontal()), Height: textSize.Height + padding.Vertical()}
	if width >= 0 {
		preferred.Width = width
	}
	if height >= 0 {
		preferred.Height = height
	}
	size := style.outerSize(preferred.Constrain(style.contentConstraints(constraints))).Constrain(constraints)
	insets := style.layoutInsets()
	boxWidth, boxHeight := max(0, size.Width-insets.Horizontal()), max(0, size.Height-insets.Vertical())
	layers := binding.Surface()
	hasLayers := layers.HasLayers()
	normalLayers := hasLayers
	if normal := binding.Unsampled(); normal != binding {
		normalLayers = normal.Surface().HasLayers()
	}
	selection := style.SelectionColor
	if mark, ok := binding.Slots(presentation.Mark).Color("background-color"); ok {
		selection = mark
	}
	left := min(style.Padding, boxWidth/2)
	view := ui.Rect{X: left, Y: style.Padding, Width: boxWidth - 2*left, Height: max(0, boxHeight-2*style.Padding)}
	if padding != uniform || width >= 0 || height >= 0 || normalLayers {
		view = ui.Rect{
			X: min(padding.Left, boxWidth), Y: min(padding.Top, boxHeight),
			Width: max(0, boxWidth-padding.Horizontal()), Height: max(0, boxHeight-padding.Vertical()),
		}
	}
	var cssSurface *surface.Style
	if hasLayers {
		cssSurface = b.cssSurface
		if cssSurface == nil {
			cssSurface = new(surface.Style)
		}
		*cssSurface = layers.WithBackground(style.BackgroundColor, style.BorderRadius, style.Gradient, style.Background)
	}
	selectionView.valueRevision = valueRevision
	selectionView.scroll = selectionView.scrollToCaret(b.selectionView, active, caret.X, view.Width)
	if view.Width > b.viewport.Width {
		selectionView.scroll = min(selectionView.scroll, selectionView.scrollLimit(caret.X, textSize.Width, view.Width))
	}
	selectionView.composing = composing

	// Keep the previous frame intact until style, measurement and shaping succeed.
	b.style, b.resolved, b.selection = style, resolved != nil, selection
	b.display, b.textSize, b.caret, b.composition = display, textSize, caret, composition
	b.width, b.height = boxWidth, boxHeight
	b.viewport, b.selectionView, b.cssSurface = view, selectionView, cssSurface
	return size, nil
}

// layout places all decorations in the same display window. Without shaping
// geometry, it measures only prefixes of that window.
func (edit preedit) layout(context *ui.LayoutContext, style Style, window inputWindow, underlineEnd int, geometry ui.TextGeometry, shaped bool) (preeditDisplay, error) {
	run := window.text
	size := geometry.Size
	if !shaped {
		var err error
		size, err = context.MeasureText(run, style.FontPath, style.FontSize)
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
			prefix, err := context.MeasureText(run[:offset], style.FontPath, style.FontSize)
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
	last, err := caretAt(underlineEnd, true)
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
	b.paint(context, b.preedit, owner, partColors{})
}

func (b *textBox) paint(context *ui.PaintContext, edit preedit, owner ui.ID, colors partColors) {
	// Dropdown search shares effective focus between the header and search input.
	b.setCaretFocus(owner != "")
	contentContext := context.Child(b.style.contentOrigin())
	borderBox := ui.Rect{Width: b.width, Height: b.height}
	contentContext.ReportAccessibilityBounds(b.id, borderBox)
	layers := b.cssSurface != nil
	if layers {
		painter := surface.Painter{Context: contentContext}
		if clip, ok := contentContext.LocalClip(); ok {
			painter.EffectsClip = &clip
		}
		// The host shadow participates in layout; decorative effects do not.
		b.style.paintRectShadow(contentContext, borderBox)
		painter.Surface(borderBox, *b.cssSurface)
	}
	contentContext.SetClip(borderBox)
	if !layers {
		var wellColor ui.Color
		if !b.resolved {
			wellColor = b.style.SelectionColor
		}
		b.style.paintRect(contentContext, borderBox, wellColor)
		colors.paintFill(contentContext, ui.Rect{
			X:      1,
			Y:      1,
			Width:  max(0, b.width-2),
			Height: max(0, b.height-2),
		}, b.style, b.style.BackgroundColor)
	}
	display, size, caret := b.display, b.textSize, b.caret
	// Do not paint a cached composition after it has changed or been cancelled.
	composing := owner != "" && !b.mask && edit.text != "" && b.composition.edit == edit
	if composing {
		display, size, caret = b.composition.text, b.composition.size, b.composition.caret
	}
	view := b.viewport
	caret.Width = min(1, view.Width)
	scroll := b.selectionView.scroll
	var highlight ui.Rect
	if composing {
		scroll = caret.X - min(max(0, caret.X), view.Width-caret.Width)
		highlight = b.composition.selection
	} else if owner != "" && (edit.text == "" || b.mask) {
		highlight = b.selectionView.highlight
	}
	visibleCaret := min(max(0, caret.X-scroll), view.Width-caret.Width)
	viewport := contentContext.Child(ui.Point{X: view.X, Y: view.Y})
	viewport.SetClip(ui.Rect{Width: view.Width, Height: view.Height})
	textContext := viewport.Child(ui.Point{X: -scroll})
	if highlight.Width > 0 {
		textContext.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: highlight, Color: b.selection})
	}
	textContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: size.Width, Height: size.Height},
		Color:    colors.textColor(b.style.TextColor),
		Text:     display,
		FontPath: b.style.FontPath,
		FontSize: b.style.FontSize,
	})
	if underline := b.composition.underline; composing && underline.Width > 0 {
		textContext.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: underline, Color: b.style.TextColor})
	}
	if owner != "" {
		if caret.Width > 0 && !b.caretHidden(textContext, owner, caret) {
			textContext.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: caret, Color: b.style.TextColor})
		}
		// Report the field clipped by its ancestors, not by the text viewport.
		contentContext.ReportTextInputArea(ui.TextInputArea{
			Owner: owner, Bounds: borderBox, Cursor: view.X + visibleCaret,
		})
	}
	contentContext.Append(textContext.Commands())
	context.Append(contentContext.Commands())
}

func (b *textBox) caretHidden(context *ui.PaintContext, owner ui.ID, rect ui.Rect) bool {
	clip, _ := context.LocalClip() // The text context always inherits the viewport clip.
	if b.state == nil || !(min(rect.X+rect.Width, clip.X+clip.Width) > max(rect.X, clip.X) &&
		min(rect.Y+rect.Height, clip.Y+clip.Height) > max(rect.Y, clip.Y)) {
		return false
	}
	return caret.Hidden(context, string(owner), b.caretRevision+b.state.revision)
}

func (b *textBox) notify() {
	if b.onChange != nil {
		b.onChange(b.state.Text())
	}
}

func (b *textBox) beginPointerSelection(x float32, extend bool) {
	b.selecting = false
	if b.preedit.text == "" {
		if offset, ok := b.selectionHit(x); ok {
			b.state.moveCaret(offset, extend)
			b.selecting, b.selectionX = true, x
		}
	}
}

func (b *textBox) movePointerSelection(x float32) {
	if b.selecting && x != b.selectionX {
		if offset, ok := b.selectionHit(x); ok {
			b.state.moveCaret(offset, true)
			b.selectionX = x
		}
	}
}

func (b *textBox) handleEditKey(context *ui.EventContext, key ui.Key, owner ui.ID) bool {
	if key == "Escape" && b.preedit.text != "" {
		b.clearPreedit()
		if context != nil {
			ime.Cancel(context, string(owner))
		}
		return true
	}
	var keys editor.Modifiers
	if context != nil {
		keys = editor.Keys(context)
	}
	selectAll := keys.Ctrl && !keys.Shift && !keys.Other && (key == "a" || key == "A")
	if !selectAll {
		switch key {
		case "ArrowLeft", "ArrowRight", "Home", "End", "Backspace", "Delete":
		default:
			return false
		}
	}
	if b.preedit.text != "" {
		// The IME, not the editor, owns navigation and edits during composition.
		return true
	}
	if !selectAll && (keys.Ctrl || keys.Other) {
		return false
	}
	b.selecting = false
	if selectAll {
		b.state.selectAll()
		return true
	}
	switch key {
	case "ArrowLeft":
		b.state.moveLeft(keys.Shift)
	case "ArrowRight":
		b.state.moveRight(keys.Shift)
	case "Home":
		b.state.moveHome(keys.Shift)
	case "End":
		b.state.moveEnd(keys.Shift)
	case "Backspace":
		if b.state.backspaceSelection() {
			b.notify()
		}
	case "Delete":
		if b.state.deleteSelection() {
			b.notify()
		}
	}
	return true
}

func (b *textBox) commitText(text string) {
	b.selecting = false
	b.clearPreedit()
	text = editor.FilterCommittedControls(text)
	if text != "" && b.state.replaceSelection(text) {
		b.notify()
	}
}

// HandleEvent keeps composition separate from the selection and committed text.
func (b *textBox) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != b.id {
		return false
	}
	if event.Type == ui.EventKeyDown {
		keys := editor.Keys(context)
		if keys.ClipboardShortcut(string(event.Key)) {
			b.editClipboard(event.Key, keys, b.id, func() bool {
				return b.focused() && !context.IsDisabled(b) && b.preedit.text == ""
			})
			return true
		}
	}
	if b.state == nil {
		return false
	}
	if event.Type == ui.EventPointerCancel {
		wasSelecting := b.selecting
		b.selecting = false
		return wasSelecting
	}
	if context.IsDisabled(b) {
		b.selecting = false
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		b.selecting = false
		if context != nil {
			_ = context.Focus(b.id)
		}
		if !b.focused() {
			return false
		}
		var extend bool
		if context != nil {
			extend = editor.Keys(context).Shift
		}
		b.beginPointerSelection(event.Pointer.X, extend)
		if b.selecting {
			if capture := editor.Capture(context); capture != nil {
				capture.Current = func() bool { return b.selecting }
			}
		}
		return true
	case ui.EventPointerMove, ui.EventPointerUp:
		if !b.focused() || !b.selecting {
			return false
		}
		b.movePointerSelection(event.Pointer.X)
		if event.Type == ui.EventPointerUp {
			b.selecting = false
		}
		return true
	case ui.EventTextEditing:
		if b.mask || !b.focused() {
			return false
		}
		b.updatePreedit(event)
		return true
	case ui.EventKeyDown:
		return b.handleEditKey(context, event.Key, b.id)
	case ui.EventTextInput:
		b.commitText(event.Text)
		return true
	}
	return false
}
