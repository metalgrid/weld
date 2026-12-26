package widget

import (
	"errors"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Selection returns the anchor and active end as UTF-8 byte offsets. The
// active end is the caret. Equal offsets indicate a collapsed selection.
// A nil receiver returns two zero offsets.
func (s *TextState) Selection() (anchor, active int) {
	if s == nil {
		return 0, 0
	}
	return s.anchor, s.active
}

// SetSelection sets the anchor and active end without reordering them. Both
// offsets must lie on extended grapheme boundaries in the current text. Each
// malformed UTF-8 byte counts as its own grapheme. Invalid offsets or a nil
// receiver return an error without changing the state.
func (s *TextState) SetSelection(anchor, active int) error {
	if s == nil {
		return errors.New("widget: text state is required")
	}
	if !s.selectionBoundaries(min(anchor, active), max(anchor, active)) {
		return errors.New("widget: selection endpoints must be grapheme boundaries")
	}
	s.updateSelection(anchor, active, false)
	return nil
}

func (s *TextState) selectionBoundaries(low, high int) bool {
	if low < 0 || high > len(s.text) {
		return false
	}
	lowValid := low == 0
	if lowValid && (high == 0 || high == len(s.text)) {
		return true
	}
	for end := range s.graphemeEnds {
		if end >= low && !lowValid {
			if end != low {
				return false
			}
			lowValid = true
		}
		if end >= high {
			return end == high
		}
	}
	return false
}

func (s *TextState) updateSelection(anchor, active int, textChanged bool) {
	if textChanged {
		s.valueRevision++
	}
	// The revision keeps the caret visible after edits or active-end moves.
	if textChanged || s.active != active {
		s.revision++
	}
	if s.anchor != anchor || s.active != active {
		s.selectionRevision++
	}
	s.anchor, s.active = anchor, active
}

func (s *TextState) moveCaret(offset int, extend bool) {
	anchor := offset
	if extend {
		anchor = s.anchor
	}
	s.updateSelection(anchor, offset, false)
}

func (s *TextState) moveLeft(extend bool) {
	if s == nil {
		return
	}
	if !extend && s.anchor != s.active {
		s.moveCaret(min(s.anchor, s.active), false)
		return
	}
	s.moveCaret(s.graphemeBefore(s.active), extend)
}

func (s *TextState) moveRight(extend bool) {
	if s == nil {
		return
	}
	if !extend && s.anchor != s.active {
		s.moveCaret(max(s.anchor, s.active), false)
		return
	}
	s.moveCaret(s.graphemeAfter(s.active), extend)
}

func (s *TextState) moveHome(extend bool) {
	if s != nil {
		s.moveCaret(0, extend)
	}
}

func (s *TextState) moveEnd(extend bool) {
	if s != nil {
		s.moveCaret(len(s.text), extend)
	}
}

func (s *TextState) selectAll() {
	if s != nil {
		s.updateSelection(0, len(s.text), false)
	}
}

// The edit primitives report whether the text changed, not whether the
// selection changed. Replacing a selection with identical bytes still
// collapses it at the end of the replacement.
func (s *TextState) replaceSelection(text string) bool {
	if s == nil {
		return false
	}
	return s.replaceRange(min(s.anchor, s.active), max(s.anchor, s.active), text)
}

func (s *TextState) backspaceSelection() bool {
	if s == nil {
		return false
	}
	if s.anchor != s.active {
		return s.replaceSelection("")
	}
	return s.replaceRange(s.graphemeBefore(s.active), s.active, "")
}

func (s *TextState) deleteSelection() bool {
	if s == nil {
		return false
	}
	if s.anchor != s.active {
		return s.replaceSelection("")
	}
	return s.replaceRange(s.active, s.graphemeAfter(s.active), "")
}

func (s *TextState) replaceRange(start, end int, text string) bool {
	if s.text[start:end] == text {
		s.moveCaret(end, false)
		return false
	}
	s.text = s.text[:start] + text + s.text[end:]
	// The splice may join graphemes across either edge. Place the caret at the
	// end of a joined cluster if the insertion endpoint is now inside it.
	offset := s.graphemeAtOrAfter(start + len(text))
	s.updateSelection(offset, offset, true)
	return true
}

func (s *TextState) graphemeBefore(offset int) int {
	previous := 0
	if offset > 0 {
		for end := range s.graphemeEnds {
			if end >= offset {
				break
			}
			previous = end
		}
	}
	return previous
}

func (s *TextState) graphemeAfter(offset int) int {
	if offset == len(s.text) {
		return offset
	}
	return s.graphemeAtOrAfter(offset + 1)
}

func (s *TextState) graphemeAtOrAfter(offset int) int {
	if offset == 0 || offset == len(s.text) {
		return offset
	}
	for end := range s.graphemeEnds {
		if end >= offset {
			return end
		}
	}
	return len(s.text)
}

// graphemeEnds yields cluster end offsets without collecting a full boundary
// table. Segment valid UTF-8 runs separately so each malformed byte stands on
// its own and neighboring bytes are neither rewritten nor discarded.
func (s *TextState) graphemeEnds(yield func(int) bool) {
	start := 0
	scanRun := func(end int) bool {
		clusters := graphemes.FromString(s.text[start:end])
		for clusters.Next() {
			if !yield(start + clusters.End()) {
				return false
			}
		}
		return true
	}
	for i, r := range s.text {
		if r != utf8.RuneError {
			continue
		}
		if _, size := utf8.DecodeRuneInString(s.text[i:]); size == 1 {
			if !scanRun(i) || !yield(i+1) {
				return
			}
			start = i + 1
		}
	}
	scanRun(len(s.text))
}
