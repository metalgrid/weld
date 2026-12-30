// Package drag shares gesture hooks between widgets and the window runtime.
package drag

import (
	"github.com/metalgrid/weld/internal/dragmeta"
	"github.com/metalgrid/weld/ui"
)

// Slot attaches one source or target to a retained element.
type Slot struct{ hooks Hooks }

// Hooks contains the callbacks for a retained source or target.
type Hooks struct {
	Begin    func(ui.Point) (ui.DragData, bool)
	End      func(ui.DragResult)
	Accept   func(ui.DragOffer, ui.Point) ui.DropChoice
	Feedback func(ui.Point, ui.DropChoice)
	Drop     func(ui.Drop) error
	MaxBytes int64
}

func (s *Slot) dragSlot() *Slot { return s }

func Of(e ui.Element) *Hooks {
	if v, ok := e.(interface{ dragSlot() *Slot }); ok {
		return &v.dragSlot().hooks
	}
	return nil
}
func BindSource(s *Slot, begin func(ui.Point) (ui.DragData, bool), end func(ui.DragResult)) {
	s.hooks = Hooks{Begin: begin, End: end}
}
func BindTarget(s *Slot, accept func(ui.DragOffer, ui.Point) ui.DropChoice, feedback func(ui.Point, ui.DropChoice), drop func(ui.Drop) error, maxBytes int64) {
	s.hooks = Hooks{Accept: accept, Feedback: feedback, Drop: drop, MaxBytes: maxBytes}
}

// Offer snapshots the format names, not the underlying data.
func Offer(data ui.DragData) ui.DragOffer {
	actions := data.Actions
	if actions == 0 {
		actions = ui.DragCopy
	}
	m := dragmeta.Metadata{Value: data.Value, Actions: uint8(actions), Files: len(data.Files) > 0, Text: data.Text != ""}
	if len(data.MIME) > 0 {
		m.MIME = make(map[string]bool, len(data.MIME))
		for name, write := range data.MIME {
			if name != "" && write != nil {
				m.MIME[name] = true
			}
		}
	}
	var offer ui.DragOffer
	dragmeta.Set(&offer, m)
	return offer
}

// Allows rejects combined actions and unavailable formats.
func Allows(o ui.DragOffer, c ui.DropChoice) bool {
	if (c.Action != ui.DragCopy && c.Action != ui.DragMove) || o.Actions()&c.Action == 0 {
		return false
	}
	switch c.Format {
	case "":
		_, ok := ui.DragValue[any](o)
		return ok
	case ui.DropFiles:
		return o.HasFiles()
	case ui.DropText:
		return o.HasText()
	default:
		return o.HasMIME(c.Format)
	}
}
