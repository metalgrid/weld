package main

import (
	"fmt"
	"slices"
)

type lane uint8

const (
	inbox lane = iota
	review
	laneCount
)

var laneNames = [laneCount]string{"Inbox", "Review"}

type cardID string

type card struct {
	id    cardID
	title string
}

type cardRef struct {
	lane lane
	id   cardID
}

type insertion struct {
	lane   lane
	before cardID // Empty means append, including to an empty lane.
}

type operation uint8

const (
	moveUp operation = iota
	moveDown
	transfer
)

// boardModel is the only owner of card membership and order. The application
// thread uses it for both windows; a drag source never removes a card.
type boardModel struct {
	rows [laneCount][]card
}

func newBoardModel() boardModel {
	var m boardModel
	for i, title := range []string{
		"Draft the exhibit map", "Check print proofs", "Label the archive boxes",
		"Collect field recordings", "Book the freight lift", "Review seating plan",
		"Confirm the loan dates", "Pack the model stands", "Proof the wall text",
		"Test the listening booth", "Prepare large-print guides", "Inventory spare cables",
		"Photograph the mockup", "Approve the welcome panel", "Schedule the walkthrough",
		"Check caption contrast", "Run the projection test", "Update the floor signs",
		"Verify the lighting cues", "Check the access route", "Send the opening brief",
		"Proof the visitor cards", "Review the press kit", "Record the final credits",
	} {
		where := inbox
		if i >= 14 {
			where = review
		}
		m.rows[where] = append(m.rows[where], card{cardID(fmt.Sprintf("%02d", i+1)), title})
	}
	return m
}

func (m *boardModel) index(ref cardRef) int {
	if ref.lane >= laneCount || ref.id == "" {
		return -1
	}
	return slices.IndexFunc(m.rows[ref.lane], func(row card) bool { return row.id == ref.id })
}

func (m *boardModel) canMove(source cardRef, target insertion) bool {
	_, _, ok := m.moveIndices(source, target)
	return ok
}

// moveIndices resolves the insertion against the current order, accounting for
// the removal when both positions belong to the same lane.
func (m *boardModel) moveIndices(source cardRef, target insertion) (from, to int, ok bool) {
	from = m.index(source)
	if from < 0 || target.lane >= laneCount {
		return 0, 0, false
	}
	to = len(m.rows[target.lane])
	if target.before != "" {
		to = m.index(cardRef{target.lane, target.before})
		if to < 0 {
			return 0, 0, false
		}
	}
	if source.lane == target.lane {
		if to > from {
			to--
		}
		if to == from {
			return 0, 0, false
		}
	}
	return from, to, true
}

func (m *boardModel) move(source cardRef, target insertion) bool {
	from, to, ok := m.moveIndices(source, target)
	if !ok {
		return false
	}
	row := m.rows[source.lane][from]
	m.rows[source.lane] = slices.Delete(m.rows[source.lane], from, from+1)
	m.rows[target.lane] = slices.Insert(m.rows[target.lane], to, row)
	return true
}

func (m *boardModel) commandTarget(source cardRef, op operation) (insertion, bool) {
	at := m.index(source)
	if at < 0 {
		return insertion{}, false
	}
	rows := m.rows[source.lane]
	switch op {
	case moveUp:
		if at > 0 {
			return insertion{source.lane, rows[at-1].id}, true
		}
	case moveDown:
		if at+2 < len(rows) {
			return insertion{source.lane, rows[at+2].id}, true
		}
		if at+1 < len(rows) {
			return insertion{lane: source.lane}, true
		}
	case transfer:
		return insertion{lane: 1 - source.lane}, true
	}
	return insertion{}, false
}
