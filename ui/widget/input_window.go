package widget

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Editable text is displayed as a single run within the renderer's byte limit.
const inputWindowMaxBytes = 256

// inputWindow contains only display text. Its offsets are UTF-8 bytes in text,
// not offsets into the source. For composition, preeditStart marks the underline
// start and caret is the selection start. For committed text, preeditStart is
// the display end and caret and selectionEnd are the active and anchor ends.
// Shaping may merge these boundaries into larger clusters, so callers must
// resolve them against the shaped run.
type inputWindow struct {
	text                              string
	preeditStart, caret, selectionEnd int
}

// makeInputWindow keeps a contiguous run of whole source graphemes around the
// preedit cursor or, without a known cursor, at the end. It keeps the cluster
// at the cursor when present and favors preceding context over following text.
// A cluster spanning the join belongs to preedit for underline purposes.
// Unsafe controls, malformed bytes and oversize clusters get one replacement
// character each. Password windows instead show only bullets and ignore preedit.
// Neither source string is modified.
func makeInputWindow(committed string, edit preedit, mask bool) inputWindow {
	end := len(committed)
	if !mask && edit.text != "" {
		window, _ := makeCompositionWindow(committed, end, end, edit)
		return window
	}
	buffer := inputWindowBuffer{caret: end, mask: mask}
	buffer.scan(committed)
	return inputWindow{
		text: buffer.displayText(), preeditStart: buffer.bytes, caret: buffer.bytes, selectionEnd: buffer.bytes,
	}
}

// inputBoundary maps one visible grapheme edge, in UTF-8 bytes, from the
// original committed value to the display text.
type inputBoundary struct {
	source, display int
}

// makeSelectionWindow keeps the active endpoint visible even when the anchor
// is clipped. The map contains both edges of the window (one for empty text)
// and every grapheme edge between them. The caller validates the endpoints.
func makeSelectionWindow(committed string, anchor, active int, mask bool) (inputWindow, []inputBoundary) {
	buffer := inputWindowBuffer{caret: active, mask: mask}
	buffer.scan(committed)
	window := inputWindow{
		text:         buffer.displayText(),
		preeditStart: buffer.bytes,
		caret:        buffer.displayOffset(active, active > anchor),
		selectionEnd: buffer.displayOffset(anchor, anchor > active),
	}
	edges := make([]inputBoundary, buffer.count+1)
	edges[0].source = buffer.sourceStart
	offset := 0
	for i := range buffer.count {
		cluster := buffer.at(i)
		offset += len(cluster.display)
		edges[i+1] = inputBoundary{source: cluster.end, display: offset}
	}
	return window, edges
}

// makeCompositionWindow previews replacing the validated range with preedit.
// The retained suffix uses only space left in the window after preedit.
// The returned underline end excludes that suffix, except that a grapheme
// spanning the join is underlined whole.
func makeCompositionWindow(committed string, anchor, active int, edit preedit) (inputWindow, int) {
	start, end := min(anchor, active), max(anchor, active)
	preeditEnd := start + len(edit.text)
	caret, selectionEnd := preeditEnd, preeditEnd
	if edit.text != "" && edit.start >= 0 {
		caret = start + edit.byteOffset(int64(edit.start))
		selectionEnd = caret
		if edit.length > 0 {
			selectionEnd = start + edit.byteOffset(int64(edit.start)+int64(edit.length))
		}
	}

	buffer := inputWindowBuffer{caret: caret}
	if edit.text != "" {
		buffer.preeditEnd = preeditEnd
	}
	buffer.scan(committed[:start], edit.text, committed[end:])
	window := inputWindow{
		text:         buffer.displayText(),
		preeditStart: buffer.displayOffset(start, false),
		caret:        buffer.displayOffset(caret, false),
	}
	window.selectionEnd = window.caret
	if selectionEnd > caret {
		window.selectionEnd = buffer.displayOffset(selectionEnd, true)
	}
	underlineEnd := window.preeditStart
	if preeditEnd > start {
		underlineEnd = buffer.displayOffset(preeditEnd, true)
	}
	return window, underlineEnd
}

type inputWindowCluster struct {
	end     int // Byte offset in the sources, before display substitution.
	display string
}

// There is at least one display byte per cluster, so the ring is bounded by
// the byte budget even for arbitrarily large plain text or passwords.
type inputWindowBuffer struct {
	clusters               [inputWindowMaxBytes]inputWindowCluster
	first, count, bytes    int
	sourceStart, sourceEnd int
	caret                  int
	preeditEnd             int // Zero when there is no preedit to protect.
	mask                   bool
}

func (b *inputWindowBuffer) at(i int) *inputWindowCluster {
	return &b.clusters[(b.first+i)%len(b.clusters)]
}

func (b *inputWindowBuffer) displayText() string {
	var display strings.Builder
	display.Grow(b.bytes)
	for i := range b.count {
		display.WriteString(b.at(i).display)
	}
	return display.String()
}

func (b *inputWindowBuffer) scan(parts ...string) {
	text := strings.Join(parts, "") // One committed part already is contiguous.
	runStart := 0
	// Check each part separately so a malformed byte is independent even if
	// concatenation would turn two malformed fragments into a valid rune.
	// Valid runs may span a join and must be segmented together.
	base := 0
	for _, part := range parts {
		for i, r := range part {
			if r != utf8.RuneError {
				continue
			}
			if _, size := utf8.DecodeRuneInString(part[i:]); size == 1 {
				if !b.scanRun(text, runStart, base+i) || !b.add(base+i+1, "�") {
					return
				}
				runStart = base + i + 1
			}
		}
		base += len(part)
	}
	b.scanRun(text, runStart, len(text))
}

func (b *inputWindowBuffer) scanRun(text string, start, end int) bool {
	clusters := graphemes.FromString(text[start:end])
	for clusters.Next() {
		if !b.add(start+clusters.End(), clusters.Value()) {
			return false
		}
	}
	return true
}

func (b *inputWindowBuffer) add(end int, display string) bool {
	switch {
	case b.mask:
		display = "•"
	case len(display) > inputWindowMaxBytes:
		display = "�"
	default:
		for _, r := range display {
			if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' {
				display = "�"
				break
			}
		}
	}
	for b.bytes+len(display) > inputWindowMaxBytes {
		// A cluster starting at or after preeditEnd belongs only to the
		// suffix, even when the caret is exactly at that boundary.
		if b.sourceEnd > b.caret || (b.preeditEnd != 0 && b.sourceEnd >= b.preeditEnd) {
			return false
		}
		oldest := b.at(0)
		b.bytes -= len(oldest.display)
		b.sourceStart = oldest.end
		b.first = (b.first + 1) % len(b.clusters)
		b.count--
	}
	*b.at(b.count) = inputWindowCluster{end: end, display: display}
	b.count++
	b.bytes += len(display)
	b.sourceEnd = end
	return true
}

// displayOffset clamps to the window and rounds within source graphemes.
// Starts round down and nonempty selection ends round up.
func (b *inputWindowBuffer) displayOffset(source int, roundUp bool) int {
	start, offset := b.sourceStart, 0
	for i := range b.count {
		cluster := b.at(i)
		if source <= start || (source < cluster.end && !roundUp) {
			break
		}
		offset += len(cluster.display)
		start = cluster.end
	}
	return offset
}
