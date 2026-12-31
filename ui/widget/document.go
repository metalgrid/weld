package widget

import (
	"strings"
	"unicode/utf8"
)

const (
	documentHistoryEdits = 100
	documentHistoryBytes = 8 << 20
)

// DocumentState stores the committed text, selection, and edit history for
// one TextArea. Its zero value is an empty document with the caret at zero.
// A state must not be shared by multiple editors.
type DocumentState struct {
	value    TextState
	reset    uint64
	onChange func(string)

	history      []documentEdit
	historyBytes int
	applied      int // Entries after this cursor are available to redo.
}

type documentSelection struct{ anchor, active int }

type documentEdit struct {
	start          int
	removed, added string
	before, after  documentSelection
}

// Text returns the committed document text.
func (s *DocumentState) Text() string { return s.value.Text() }

// SetText replaces the committed text, moves the caret to the end, and clears
// undo and redo history without notifying the editor's change callback. It
// normalizes line endings to LF and replaces NUL and malformed UTF-8 bytes
// with U+FFFD.
func (s *DocumentState) SetText(text string) {
	text = normalizeDocument(text)
	if text != s.value.text {
		s.value.SetText(strings.Clone(text))
	} else {
		s.value.moveEnd(false)
	}
	s.clearHistory()
	s.reset++
}

// Selection returns the anchor and active end as UTF-8 byte offsets.
func (s *DocumentState) Selection() (anchor, active int) { return s.value.Selection() }

// SetSelection sets the anchor and active end without reordering them. Both
// UTF-8 byte offsets must be extended grapheme boundaries in the document.
func (s *DocumentState) SetSelection(anchor, active int) error {
	return s.value.SetSelection(anchor, active)
}

// CanUndo reports whether a committed edit can be undone.
func (s *DocumentState) CanUndo() bool { return s.applied > 0 }

// CanRedo reports whether an undone edit can be reapplied.
func (s *DocumentState) CanRedo() bool { return s.applied < len(s.history) }

// Undo reverses the most recent applied edit and restores its prior selection.
// It calls the attached editor's change callback on success and returns false
// when no edit is available to undo.
func (s *DocumentState) Undo() bool {
	if !s.CanUndo() {
		return false
	}
	s.applied--
	edit := s.history[s.applied]
	s.splice(edit.start, edit.start+len(edit.added), edit.removed)
	s.value.updateSelection(edit.before.anchor, edit.before.active, true)
	s.notifyChange()
	return true
}

// Redo reapplies the next undone edit and restores its resulting selection.
// It calls the attached editor's change callback on success and returns false
// when no edit is available to redo.
func (s *DocumentState) Redo() bool {
	if !s.CanRedo() {
		return false
	}
	edit := s.history[s.applied]
	s.applied++
	s.splice(edit.start, edit.start+len(edit.removed), edit.added)
	s.value.updateSelection(edit.after.anchor, edit.after.active, true)
	s.notifyChange()
	return true
}

// replace commits a splice at valid grapheme boundaries. A replacement with
// identical bytes collapses the selection but is not a document edit.
func (s *DocumentState) replace(start, end int, insert string) bool {
	insert = normalizeDocument(insert)
	removed := s.value.text[start:end]
	if removed == insert {
		s.value.moveCaret(end, false)
		return false
	}

	anchor, active := s.Selection()
	s.splice(start, end, insert)
	caret := s.caretAtOrAfter(start + len(insert))
	s.value.updateSelection(caret, caret, true)

	if len(removed) > documentHistoryBytes || len(insert) > documentHistoryBytes-len(removed) {
		// Earlier edits cannot be replayed across an unrecorded splice.
		s.clearHistory()
	} else {
		s.record(documentEdit{
			start:   start,
			removed: strings.Clone(removed),
			added:   strings.Clone(insert),
			before:  documentSelection{anchor, active},
			after:   documentSelection{caret, caret},
		})
	}
	s.notifyChange()
	return true
}

func (s *DocumentState) caretAtOrAfter(offset int) int {
	text := s.value.text
	if offset == 0 || offset == len(text) {
		return offset
	}
	// LF is always a grapheme boundary in normalized text. Scan just the
	// affected line to account for clusters that joined across the splice.
	start := strings.LastIndexByte(text[:offset], '\n') + 1
	end := len(text)
	if next := strings.IndexByte(text[offset:], '\n'); next >= 0 {
		end = offset + next
	}
	line := TextState{text: text[start:end]}
	return start + line.graphemeAtOrAfter(offset-start)
}

// splice uses byte offsets, including when undo removes inserted bytes from
// the middle of a grapheme that formed after the original edit.
func (s *DocumentState) splice(start, end int, insert string) {
	text := s.value.text
	// Build independent storage even when the result is a lone substring of
	// the old value or of the caller's insertion.
	var next strings.Builder
	next.Grow(len(text) - (end - start) + len(insert))
	next.WriteString(text[:start])
	next.WriteString(insert)
	next.WriteString(text[end:])
	s.value.text = next.String()
}

func (s *DocumentState) record(edit documentEdit) {
	for _, discarded := range s.history[s.applied:] {
		s.historyBytes -= len(discarded.removed) + len(discarded.added)
	}
	clear(s.history[s.applied:])
	s.history = s.history[:s.applied]

	s.historyBytes += len(edit.removed) + len(edit.added)
	drop := 0
	for len(s.history)-drop >= documentHistoryEdits || s.historyBytes > documentHistoryBytes {
		discarded := s.history[drop]
		s.historyBytes -= len(discarded.removed) + len(discarded.added)
		drop++
	}
	if drop > 0 {
		kept := copy(s.history, s.history[drop:])
		clear(s.history[kept:])
		s.history = s.history[:kept]
	}
	s.history = append(s.history, edit)
	s.applied = len(s.history)
}

func (s *DocumentState) clearHistory() {
	s.history = nil
	s.historyBytes = 0
	s.applied = 0
}

func (s *DocumentState) notifyChange() {
	// Callbacks may edit the document synchronously; nothing is left to update.
	if notify := s.onChange; notify != nil {
		notify(s.value.text)
	}
}

func normalizeDocument(text string) string {
	var normalized strings.Builder
	unchanged := 0
	for offset, r := range text {
		replacement, size := '\n', 1
		switch r {
		case '\r':
			if offset+1 < len(text) && text[offset+1] == '\n' {
				size++ // Consume the LF as part of CRLF.
			}
		case '\u0085', '\u2028', '\u2029':
			size = utf8.RuneLen(r)
		case 0:
			replacement = utf8.RuneError
		case utf8.RuneError:
			if _, width := utf8.DecodeRuneInString(text[offset:]); width != 1 {
				continue // An encoded U+FFFD is already valid.
			}
			replacement = utf8.RuneError
		default:
			continue
		}
		if unchanged == 0 {
			normalized.Grow(len(text))
		}
		normalized.WriteString(text[unchanged:offset])
		normalized.WriteRune(replacement)
		unchanged = offset + size
	}
	if unchanged == 0 {
		return text
	}
	normalized.WriteString(text[unchanged:])
	return normalized.String()
}
