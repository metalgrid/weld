package widget

import (
	"errors"
	"math"
	"slices"

	"github.com/metalgrid/weld/ui"
)

// VirtualView displays a window of uniform rows. It owns keyboard focus,
// selection and scrolling. Rows are data, not separate routing targets.
type VirtualView struct {
	styleMetadata
	id       ui.ID
	columns  []string
	rows     virtualRows
	onSelect func(ui.ID)
	ready    bool
	inset    float64 // Pixels above the viewport in the first row.
	frame    virtualFrame
	pressed  ui.ID
	drag     *virtualDrag
}

// NewVirtualList displays column zero. Only user actions call onSelect.
func NewVirtualList(id ui.ID, model RowModel, style Style, onSelect func(ui.ID)) *VirtualView {
	return &VirtualView{id: id, typeName: "list", defaultStyle: style, rows: virtualRows{model: model}, onSelect: onSelect}
}

// NewVirtualTable displays equal-width columns below a fixed header.
// The view copies the column titles. Only user actions call onSelect.
func NewVirtualTable(id ui.ID, columns []string, model RowModel, style Style, onSelect func(ui.ID)) *VirtualView {
	v := NewVirtualList(id, model, style, onSelect)
	v.typeName = "data-table"
	v.columns = slices.Clone(columns)
	return v
}

// ID returns the routing key for the whole view.
func (v *VirtualView) ID() ui.ID { return v.id }

// TabStop gives the view a single position in keyboard traversal.
func (*VirtualView) TabStop() bool { return true }

// IntrinsicSize leaves sizing to the parent without visiting the model.
func (*VirtualView) IntrinsicSize(*ui.LayoutContext) (ui.Size, error) { return ui.Size{}, nil }

// Selected returns the selected row ID, or the empty ID for no selection.
func (v *VirtualView) Selected() ui.ID { return v.rows.selected }

// Refresh updates the view after a model change. It keeps selection and
// the top row by ID. If the top row disappears, its index takes precedence.
// Call Refresh on the UI thread before returning control to the runtime.
func (v *VirtualView) Refresh() error {
	v.pressed, v.drag = "", nil
	v.ready = false
	if err := v.rows.refresh(); err != nil {
		return err
	}
	if v.rows.count == 0 {
		v.inset = 0
	}
	v.ready = true
	// Discard old hit targets, but keep the last page size. Keyboard
	// input can arrive before the next layout.
	h, page := v.frame.height, v.frame.body.Height
	v.frame = virtualFrame{height: h, body: ui.Rect{Height: page}, maximum: max(0, float64(v.rows.count)*float64(h)-float64(page))}
	return nil
}

func (v *VirtualView) prepare() error {
	if !v.ready {
		return v.Refresh()
	}
	return nil
}

// Select changes the selection without scrolling or calling onSelect.
// An empty ID clears the selection. Unknown IDs leave it unchanged.
func (v *VirtualView) Select(id ui.ID) error {
	if err := v.prepare(); err != nil {
		return err
	}
	if id != "" {
		if _, err := v.rows.index(id); err != nil {
			return err
		}
	}
	v.rows.selected = ownRowID(id)
	return nil
}

// ScrollTo places the requested row at the top, subject to the scroll
// limits of the next layout. It does not change the selection.
func (v *VirtualView) ScrollTo(id ui.ID) error {
	if err := v.prepare(); err != nil {
		return err
	}
	i, err := v.rows.index(id)
	if err != nil {
		return err
	}
	v.rows.first, v.rows.anchor, v.inset = i, ownRowID(id), 0
	v.pressed, v.drag = "", nil
	return nil
}

func (r *virtualRows) position(offset float64, height float32) (float64, error) {
	if r.count == 0 {
		return 0, nil
	}
	if math.IsNaN(offset) || math.IsInf(offset, 0) {
		return 0, errors.New("widget: invalid virtual scroll position")
	}
	h := float64(height)
	first := int(math.Floor(offset / h))
	// Division can round to either side of an exact row boundary.
	if float64(first)*h > offset {
		first--
	} else if float64(first+1)*h <= offset {
		first++
	}
	if first < 0 || first >= r.count {
		return 0, errors.New("widget: virtual row outside model")
	}
	id, err := r.id(first)
	if err != nil {
		return 0, err
	}
	r.first, r.anchor = first, id
	return offset - float64(first)*float64(height), nil
}
