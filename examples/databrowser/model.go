package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/metalgrid/weld/ui"
)

const (
	stockCount = 100_000
	maxTarget  = 5_000

	assetColumn  ui.ID = "asset"
	areaColumn   ui.ID = "area"
	stateColumn  ui.ID = "state"
	targetColumn ui.ID = "target"
	noteColumn   ui.ID = "note"
)

type stockRecord struct {
	id                ui.ID
	area, state, note string
	target            int
	locked            bool
}

// stockModel keeps identity separate from display order. Both directions of
// the ID lookup work without scanning, including after a sort.
type stockModel struct {
	records  []stockRecord
	order    []int
	position []int
	byID     map[ui.ID]int
}

func newStockModel(count int) *stockModel {
	areas := [...]string{"Receiving", "Cold storage", "Packing", "Returns", "Bulk storage", "Dispatch"}
	states := [...]string{"Ready", "Review", "In transit", "On hold"}
	notes := [...]string{"Cycle count complete", "Recheck on Friday", "Awaiting shelf label", "Verified by the morning shift"}
	const longNote = "Recount after the afternoon transfer, then cross-check the receiving manifest before moving these units to reserve storage."
	m := &stockModel{
		records:  make([]stockRecord, count),
		order:    make([]int, count),
		position: make([]int, count),
		byID:     make(map[ui.ID]int, count),
	}
	for i := range count {
		row := stockRecord{
			id:     ui.ID(fmt.Sprintf("WS-%06d", i+1)),
			area:   areas[i%len(areas)],
			state:  states[(i+i/len(areas))%len(states)],
			note:   notes[i%len(notes)],
			target: 25 + (i*37)%600,
			locked: (i+1)%17 == 7,
		}
		switch {
		case row.locked:
			row.state, row.note = "Locked", "Locked for audit; this row cannot be selected or edited"
		case i%11 == 0:
			row.note = longNote
		}
		m.records[i], m.order[i], m.position[i], m.byID[row.id] = row, i, i, i
	}
	return m
}

func (m *stockModel) RowCount() int { return len(m.order) }

func (m *stockModel) RowID(index int) ui.ID { return m.records[m.order[index]].id }

func (m *stockModel) IndexOf(id ui.ID) (int, bool) {
	i, ok := m.byID[id]
	if !ok {
		return 0, false
	}
	return m.position[i], true
}

func (m *stockModel) CellText(row, column int) string {
	r := m.records[m.order[row]]
	switch column {
	case 0:
		return string(r.id)
	case 1:
		return r.area
	case 2:
		return r.state
	case 3:
		return strconv.Itoa(r.target)
	case 4:
		return r.note
	default:
		return ""
	}
}

func (m *stockModel) enabled(id ui.ID) bool {
	i, ok := m.byID[id]
	return ok && !m.records[i].locked
}

func (m *stockModel) sortBy(column ui.ID, descending bool) error {
	var compare func(stockRecord, stockRecord) int
	switch column {
	case assetColumn:
		compare = func(a, b stockRecord) int { return cmp.Compare(a.id, b.id) }
	case areaColumn:
		compare = func(a, b stockRecord) int { return cmp.Compare(a.area, b.area) }
	case stateColumn:
		compare = func(a, b stockRecord) int { return cmp.Compare(a.state, b.state) }
	default:
		return fmt.Errorf("databrowser: column %q is not sortable", column)
	}
	slices.SortFunc(m.order, func(a, b int) int {
		direction := compare(m.records[a], m.records[b])
		if descending {
			direction = -direction
		}
		// Equal values always retain original ID order, even after sorting
		// first by a different column or reversing the chosen column.
		return cmp.Or(direction, cmp.Compare(a, b))
	})
	for index, ordinal := range m.order {
		m.position[ordinal] = index
	}
	return nil
}

func (m *stockModel) commitTarget(id ui.ID, text string) (int, error) {
	i, ok := m.byID[id]
	if !ok {
		return 0, fmt.Errorf("databrowser: unknown asset %q", id)
	}
	if m.records[i].locked {
		return 0, fmt.Errorf("databrowser: %s is locked for audit", id)
	}
	target, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || target < 1 || target > maxTarget {
		return 0, fmt.Errorf("databrowser: target must be a whole number from 1 to %d", maxTarget)
	}
	m.records[i].target = target
	return target, nil
}
