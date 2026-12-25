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
// not offsets into either source value. For composition, preeditStart marks
// the underline start and caret is the selection start; selectionEnd equals
// caret when there is no visible selection. Shaping may merge these boundaries
// into larger clusters, so callers must resolve them against the shaped run.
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
	if mask {
		edit = preedit{}
	}
	text := committed + edit.text
	caret := len(text)
	selectionEnd := caret
	if edit.text != "" && edit.start >= 0 {
		caret = len(committed) + edit.byteOffset(int64(edit.start))
		selectionEnd = caret
		if edit.length > 0 {
			selectionEnd = len(committed) + edit.byteOffset(int64(edit.start)+int64(edit.length))
		}
	}

	buffer := inputWindowBuffer{caret: caret, mask: mask}
	buffer.scan(text, len(committed))
	window := inputWindow{
		preeditStart: buffer.displayOffset(len(committed), false),
		caret:        buffer.displayOffset(caret, false),
	}
	window.selectionEnd = window.caret
	if selectionEnd > caret {
		window.selectionEnd = buffer.displayOffset(selectionEnd, true)
	}
	var display strings.Builder
	display.Grow(buffer.bytes)
	for i := range buffer.count {
		display.WriteString(buffer.at(i).display)
	}
	window.text = display.String()
	return window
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
	mask                   bool
}

func (b *inputWindowBuffer) at(i int) *inputWindowCluster {
	return &b.clusters[(b.first+i)%len(b.clusters)]
}

func (b *inputWindowBuffer) scan(text string, join int) {
	runStart := 0
	// Check each side separately so a malformed byte is independent even if
	// concatenation would turn two malformed fragments into a valid rune.
	// Valid runs themselves may span the join and must be segmented together.
	base := 0
	for _, part := range [2]string{text[:join], text[join:]} {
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
		if b.sourceEnd > b.caret {
			return false // Do not evict more left context once past the caret.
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
