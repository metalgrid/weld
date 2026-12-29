package widget

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/metalgrid/weld/ui"
)

// RowModel supplies rows on demand for a virtual collection. Its contents and
// order must remain unchanged between explicit refreshes. IDs must be unique,
// nonempty, and stable across refreshes for rows that remain in the collection.
type RowModel interface {
	// RowCount returns the nonnegative number of rows.
	RowCount() int
	// RowID returns the ID at a zero-based row index.
	RowID(index int) ui.ID
	// IndexOf returns the zero-based index of an ID, or false if it is absent.
	// It must be the inverse of RowID without scanning the collection.
	IndexOf(id ui.ID) (int, bool)
	// CellText returns the text at a zero-based row and column.
	CellText(row, column int) string
}

type virtualRows struct {
	model    RowModel
	count    int
	selected ui.ID
	anchor   ui.ID
	first    int
}

// refresh reconciles the saved IDs with the current model before committing
// any changes to the row state.
func (r *virtualRows) refresh() error {
	value := reflect.ValueOf(r.model)
	switch value.Kind() {
	case reflect.Invalid:
		return errors.New("virtual rows: nil model")
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return errors.New("virtual rows: nil model")
		}
	}

	next := *r
	next.count = r.model.RowCount()
	if next.count < 0 {
		return fmt.Errorf("virtual rows: negative row count %d", next.count)
	}
	if next.count == 0 {
		next.selected, next.anchor, next.first = "", "", 0
		*r = next
		return nil
	}

	if next.selected != "" {
		_, found, err := next.find(next.selected)
		if err != nil {
			return err
		}
		if !found {
			next.selected = ""
		}
	}

	if next.anchor != "" {
		first, found, err := next.find(next.anchor)
		if err != nil {
			return err
		}
		if found {
			next.first = first
			*r = next
			return nil
		}
	}

	next.first = min(max(next.first, 0), next.count-1)
	anchor, err := next.id(next.first)
	if err != nil {
		return err
	}
	next.anchor = anchor
	*r = next
	return nil
}

func (r *virtualRows) id(index int) (ui.ID, error) {
	if index < 0 || index >= r.count {
		return "", fmt.Errorf("virtual rows: row index %d out of range for count %d", index, r.count)
	}
	id := r.model.RowID(index)
	if id == "" {
		return "", fmt.Errorf("virtual rows: empty ID at row index %d", index)
	}
	if resolved, found := r.model.IndexOf(id); !found || resolved != index {
		return "", fmt.Errorf("virtual rows: ID %q does not round trip to row index %d", id, index)
	}
	return ownRowID(id), nil
}

func (r *virtualRows) index(id ui.ID) (int, error) {
	index, found, err := r.find(id)
	if err != nil {
		return -1, err
	}
	if !found {
		return -1, fmt.Errorf("virtual rows: ID %q not found", id)
	}
	return index, nil
}

// A small key can be a substring of the entire data source.
func ownRowID(id ui.ID) ui.ID { return ui.ID(strings.Clone(string(id))) }

// find distinguishes a disappeared row from a broken model lookup.
func (r *virtualRows) find(id ui.ID) (int, bool, error) {
	if id == "" {
		return -1, false, errors.New("virtual rows: empty ID")
	}
	if r.count == 0 {
		return -1, false, nil
	}
	index, found := r.model.IndexOf(id)
	if !found {
		return -1, false, nil
	}
	if index < 0 || index >= r.count {
		return -1, false, fmt.Errorf("virtual rows: ID %q resolved to row index %d out of range for count %d", id, index, r.count)
	}
	if resolved := r.model.RowID(index); resolved != id {
		return -1, false, fmt.Errorf("virtual rows: ID %q does not round trip through row index %d (got %q)", id, index, resolved)
	}
	return index, true, nil
}
