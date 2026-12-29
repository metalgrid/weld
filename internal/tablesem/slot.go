// Package tablesem carries table accessibility metadata without depending on UI
// or exposing table model contents.
package tablesem

// Slot seals access to the table's current name and selection. Embed it through
// an unexported alias to keep the hook out of the embedding type's public API.
type Slot struct {
	draft     uint64
	selection func() (name string, row, column int)
}

func (s *Slot) tableSlot() *Slot { return s }

// BeginDraft marks a new editor lifetime under the same routing ID.
func BeginDraft(s *Slot) { s.draft++ }

// Draft returns zero for controls without an inline table editor.
func Draft(s *Slot) uint64 {
	if s == nil {
		return 0
	}
	return s.draft
}

// Bind sets the selection hook. It runs on the UI thread and must not query
// the table model. Positions are one-based; zero denotes no row or column.
func Bind(s *Slot, selection func() (name string, row, column int)) {
	s.selection = selection
}

// Of returns the slot carried by an element, or nil if it has no slot.
// A transparent wrapper can embed the same slot instead of copying its state.
func Of(element any) *Slot {
	if owner, ok := element.(interface{ tableSlot() *Slot }); ok {
		return owner.tableSlot()
	}
	return nil
}

// Selection reads the current metadata. An unbound slot is not opted in.
func Selection(s *Slot) (name string, row, column int) {
	if s == nil || s.selection == nil {
		return "", 0, 0
	}
	return s.selection()
}
