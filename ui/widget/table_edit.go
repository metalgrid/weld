package widget

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/ime"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/tablesem"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/ui"
)

type tableEdit struct {
	cell        TableCell
	original    string
	input       *InputBox
	message     string
	caption     textcell.Caption
	errorFill   ui.Color
	errorHeight float32
}

// BeginEdit opens an inline editor for an enabled, editable body cell and
// reveals that cell without notifying the selection callback.
func (t *Table) BeginEdit(cell TableCell) error {
	if t.committing {
		return errors.New("widget: cannot replace a draft during commit")
	}
	value, err := t.editableText(cell)
	if err != nil {
		return err
	}
	if t.edit != nil && t.edit.cell == cell {
		return nil
	}
	if !utf8.ValidString(value) || strings.ContainsAny(value, "\x00\r\n") {
		return errors.New("widget: table editing requires single-line UTF-8 text")
	}
	if err := t.Select(cell); err != nil {
		return fmt.Errorf("widget: select table cell for editing: %w", err)
	}
	edit := &tableEdit{cell: t.selected, original: strings.Clone(value)}
	state := NewTextState()
	state.SetText(edit.original)
	edit.input = NewInputBox(t.id, state, t.defaultStyle, func(string) {
		edit.message, edit.errorHeight = "", 0
	})
	edit.input.SetStateMetadata(t.StateMetadata())
	t.edit = edit
	tablesem.BeginDraft(&t.localTableAccess)
	return nil
}

func (t *Table) editableText(cell TableCell) (string, error) {
	if t.StateMetadata().Disabled {
		return "", errors.New("widget: table is disabled")
	}
	if err := t.prepare(); err != nil {
		return "", fmt.Errorf("widget: prepare table edit: %w", err)
	}
	if cell.Row == "" {
		return "", errors.New("widget: table editing requires a body cell")
	}
	column := t.column(cell.Column)
	if column < 0 || !t.columns[column].Editable {
		return "", fmt.Errorf("widget: table column %q is not editable", cell.Column)
	}
	if t.options.Commit == nil {
		return "", errors.New("widget: table editing requires a commit callback")
	}
	value, err := t.cellText(cell)
	if err != nil {
		return "", fmt.Errorf("widget: read editable table cell: %w", err)
	}
	return value, nil
}

// CommitEdit submits the draft, retaining it and displaying the error if the
// model changed or the commit callback rejects the value.
func (t *Table) CommitEdit() error {
	edit := t.edit
	if edit == nil {
		return errors.New("widget: table has no active edit")
	}
	if t.committing {
		return errors.New("widget: table edit commit is already in progress")
	}
	if edit.input.preedit.text != "" {
		return errors.New("widget: table edit is composing text")
	}
	t.committing = true
	defer func() { t.committing = false }()
	value, err := t.editableText(edit.cell)
	if err != nil {
		return edit.fail(err)
	}
	if t.edit != edit {
		return errors.New("widget: table edit ended before commit")
	}
	if value != edit.original {
		return edit.fail(errors.New("widget: table cell changed since editing began"))
	}
	if err := t.options.Commit(edit.cell, edit.input.state.Text()); err != nil {
		return fmt.Errorf("widget: commit table edit: %w", edit.fail(err))
	}
	return t.Refresh()
}

func (e *tableEdit) fail(err error) error {
	// Measure and paint only a bounded, single-line UTF-8 message, even if an
	// application error contains control characters or a large payload.
	const ellipsis = "…"
	var message strings.Builder
	for _, r := range err.Error() {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			r = ' '
		}
		if message.Len()+utf8.RuneLen(r) > virtualCaptionMaxBytes-len(ellipsis) {
			message.WriteString(ellipsis)
			break
		}
		message.WriteRune(r)
	}
	e.message, e.errorHeight = strings.TrimSpace(message.String()), 0
	if e.message == "" {
		e.message = "The edit could not be saved."
	}
	return err
}

// CancelEdit discards the draft, composition, and any captured text drag.
func (t *Table) CancelEdit() {
	if edit := t.edit; edit != nil {
		t.edit = nil
		edit.input.SetStateMetadata(ui.StateMetadata{})
	}
}

// SetStateMetadata keeps the inline editor on the table's focus owner. Blur or
// disable discards the draft instead of committing it implicitly.
func (t *Table) SetStateMetadata(state ui.StateMetadata) {
	wasFocused := t.StateMetadata().Focus
	t.styleMetadata.SetStateMetadata(state)
	if state.Disabled || (wasFocused && !state.Focus) {
		t.CancelEdit()
	} else if t.edit != nil {
		t.edit.input.SetStateMetadata(state)
	}
}

// TextInputIntent requests native text entry only during an active edit.
func (t *Table) TextInputIntent(ctx *ui.EventContext) ui.TextInputIntent {
	if t.edit == nil || ctx.IsDisabled(t) {
		return ui.TextInputIntent{}
	}
	return t.edit.input.TextInputIntent(ctx)
}

func (t *Table) layoutEditor(ctx *ui.LayoutContext, rect ui.Rect, style Style, b presentation.Binding) error {
	edit := t.edit
	if edit == nil || rect.Width <= 0 || rect.Height <= 0 {
		return nil
	}
	colors := newPartColors(b, "editor")
	style.Margin = ui.Edges{}
	style.Shadow, style.Background, style.Gradient = nil, nil, nil
	style.BorderRadius = 0
	style.Padding = min(style.Padding, max(0, rect.Height-style.FontSize)/2, rect.Width/4)
	style.TextColor = colors.textColor(style.TextColor)
	if colors.hasFill {
		style.BackgroundColor = colors.fill
	}
	size := ui.Size{Width: rect.Width, Height: rect.Height}
	if _, err := edit.input.LayoutResolved(ctx, ui.Constraints{Min: size, Max: size}, style); err != nil {
		return fmt.Errorf("widget: layout table editor: %w", err)
	}
	if edit.message == "" {
		return nil
	}
	slots, _ := b.PartSlots("error")
	colors = partColorsFromSlots(slots)
	height := min(rect.Height, style.FontSize+4)
	captionStyle := textcell.NewCaptionStyle(slots, ui.Edges{Left: 2, Right: 2}, textcell.Left)
	caption, err := virtualCaption(ctx.MeasureText, captionStyle, ui.Rect{Width: rect.Width, Height: height}, textcell.Run{
		Text: edit.message, Color: colors.textColor(style.TextColor), Font: style.FontPath, FontSize: min(style.FontSize, height),
	})
	if err != nil {
		return fmt.Errorf("widget: layout table edit error: %w", err)
	}
	edit.caption, edit.errorHeight, edit.errorFill = caption, height, style.SelectionColor
	if colors.hasFill {
		edit.errorFill = colors.fill
	}
	return nil
}

func (t *Table) paintEditor(ctx *ui.PaintContext) {
	edit, rect := t.edit, t.frame.editorRect
	if edit == nil || rect.Width <= 0 || rect.Height <= 0 {
		return
	}
	field := ctx.Child(ui.Point{X: rect.X, Y: rect.Y})
	field.SetClip(ui.Rect{Width: rect.Width, Height: rect.Height})
	// The shared routing ID owns IME and caret geometry, not a second
	// accessibility node. Do not overwrite the table's accessibility bounds.
	box := edit.input.textBox
	box.id = ""
	var owner ui.ID
	if box.focused() {
		owner = t.id
	}
	box.paint(field, box.preedit, owner, partColors{})
	ctx.Append(field.Commands())
	if edit.errorHeight > 0 {
		edit.paintError(ctx, rect)
	}
}

func (e *tableEdit) paintError(ctx *ui.PaintContext, cell ui.Rect) {
	x, y := cell.X, cell.Y+cell.Height
	if body, ok := ctx.LocalClip(); ok {
		x = max(x, body.X)
		if y+e.errorHeight > body.Y+body.Height {
			if above := cell.Y - e.errorHeight; above >= body.Y {
				y = above
			} else {
				y = max(body.Y, body.Y+body.Height-e.errorHeight)
			}
		}
	}
	message := ctx.Child(ui.Point{X: x, Y: y})
	bounds := ui.Rect{Width: cell.Width, Height: e.errorHeight}
	message.SetClip(bounds)
	if e.errorFill.A > 0 {
		message.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: bounds, Color: e.errorFill})
	}
	e.caption.Paint(message, textcell.SnapWindow)
	ctx.Append(message.Commands())
}

func (t *Table) editEvent(ctx *ui.EventContext, event ui.Event) bool {
	edit := t.edit
	if edit == nil || event.Target != t.id || ctx.IsDisabled(t) {
		return false
	}
	switch event.Type {
	case ui.EventKeyDown, ui.EventTextEditing, ui.EventTextInput:
		if !edit.input.focused() {
			return false
		}
	case ui.EventPointerDown, ui.EventPointerMove, ui.EventPointerUp:
		rect := t.frame.editorRect
		p := t.frame.style.contentPoint(event.Pointer)
		if event.Type == ui.EventPointerDown && (!t.frame.body.Contains(p) || !rect.Contains(p)) {
			return false
		}
		event.Pointer = ui.Point{X: p.X - rect.X, Y: p.Y - rect.Y}
	}
	if event.Type == ui.EventKeyDown {
		switch event.Key {
		case "Escape":
			if ctx != nil && edit.input.preedit.text != "" {
				ime.Cancel(ctx, string(t.id))
			}
			t.CancelEdit()
			return true
		case "Enter":
			if !editor.Keys(ctx).Repeat && edit.input.preedit.text == "" {
				// The draft and error message remain visible on failure.
				_ = t.CommitEdit()
			}
			return true
		}
	}
	return edit.input.HandleEvent(ctx, event)
}
