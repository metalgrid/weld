// Package lineflow fits grapheme-aligned text runs into logical lines.
package lineflow

import (
	"errors"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/metalgrid/weld/ui"
)

const runLimit = 256

// Options describes the available line width and the selected face.
// Continue can stop work after a complete line, without adding an ellipsis.
// MaxLines requests an ellipsis if there is another line.
type Options struct {
	Width, Size    float32
	Font           string
	MaxLines       int
	Continue       func(Line, bool) bool
	Wrap           bool
	PreserveSpaces bool
}

// Run keeps source offsets in bytes, even for a replacement glyph.
type Run struct {
	Text       string
	Start, End int
	X          float32
	Size       ui.Size
}

// Line excludes the hard break from its half-open source range.
type Line struct {
	Start, End int
	Width      float32
	Runs       []Run
}

type layout struct {
	Options
	text    string
	measure ui.TextMeasurer
}

// Layout returns lines in source order. The caller supplies complete UTF-8
// text. Every measurement and paint payload fits the renderer's run budget.
func Layout(text string, options Options, measure ui.TextMeasurer) ([]Line, error) {
	l := layout{options, text, measure}
	if measure == nil || l.Width < 0 || l.Size <= 0 || !finite(l.Width) || !finite(l.Size) || l.MaxLines < 0 {
		return nil, errors.New("lineflow: invalid layout parameters")
	}
	var lines []Line
	for start := 0; ; {
		line, next, err := l.line(start)
		if err != nil {
			return nil, err
		}
		if next <= len(text) && len(lines)+1 == l.MaxLines {
			if err = l.ellipsize(&line); err != nil {
				return nil, err
			}
		}
		lines = append(lines, line)
		more := next <= len(text) && len(lines) != l.MaxLines
		if (l.Continue != nil && !l.Continue(line, more)) || !more {
			return lines, nil
		}
		start = next
	}
}

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

func (l *layout) metrics(text string) (ui.Size, error) {
	if text == "" {
		return ui.Size{}, nil
	}
	size, err := l.measure(text, l.Font, l.Size)
	if err != nil {
		return ui.Size{}, err
	}
	if !finite(size.Width) || !finite(size.Height) || size.Width < 0 || size.Height < 0 {
		return ui.Size{}, errors.New("lineflow: invalid text metrics")
	}
	return size, nil
}

func hard(s string) bool {
	switch s {
	case "\r", "\n", "\r\n", "\u0085", "\u2028", "\u2029":
		return true
	}
	return false
}

func space(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r != '\u00a0' && r != '\u202f' && r != '\u2007' && unicode.IsSpace(r) && !hard(s)
}

// Gather one renderer-sized run. A single oversized cluster gets a display
// substitute, never a partial sequence. Hard breaks consume no paint bytes.
func (l *layout) chunk(start int) (Run, int) {
	r := Run{Start: start, End: start}
	iter := graphemes.FromString(l.text[start:])
	for iter.Next() {
		s := iter.Value()
		if hard(s) {
			return r, len(s)
		}
		if len(s) > runLimit || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			if r.End == start {
				r.Text = "�"
				r.End = start + iter.End()
			}
			break
		}
		if iter.End() > runLimit {
			break
		}
		r.End = start + iter.End()
		r.Text = l.text[start:r.End]
	}
	return r, 0
}

// fit finds a complete prefix. Measure whole strings, not a sum of glyph
// advances, so shaping and kerning agree with the resulting paint command.
func (l *layout) fit(r Run, width float32) (Run, error) {
	full, err := l.metrics(r.Text)
	if err != nil {
		return Run{}, err
	}
	if !l.Wrap || full.Width <= width {
		r.Size = full
		return r, nil
	}
	var ends [runLimit]int
	count := 0
	it := graphemes.FromString(r.Text)
	for it.Next() {
		ends[count] = it.End()
		count++
	}
	// A ligature can make a longer prefix narrower. Check candidates
	// from longest to shortest within the bounded run.
	for i := count - 2; i >= 0; i-- {
		n := ends[i]
		size, err := l.metrics(r.Text[:n])
		if err != nil {
			return Run{}, err
		}
		if size.Width <= width {
			return Run{Start: r.Start, End: r.Start + n, Text: r.Text[:n], Size: size}, nil
		}
	}
	return Run{Start: r.Start, End: r.Start}, nil
}

func (l *layout) line(start int) (Line, int, error) {
	line := Line{Start: start, End: start}
	lastBreak := -1
	for {
		raw, breakBytes := l.chunk(line.End)
		run, err := l.fit(raw, l.Width-line.Width)
		if err != nil {
			return Line{}, 0, err
		}
		if run.End == start && run.End < raw.End {
			// A narrow viewport still consumes a complete grapheme.
			it := graphemes.FromString(raw.Text)
			it.Next()
			run.Text = it.Value()
			run.End = start + it.End()
			if len(raw.Text) != raw.End-raw.Start {
				run.End = raw.End
			}
			run.Size, err = l.metrics(run.Text)
			if err != nil {
				return Line{}, 0, err
			}
		}
		if run.Text != "" {
			run.X = line.Width
			line.Runs = append(line.Runs, run)
			line.Width += run.Size.Width
			line.End = run.End
			if !finite(line.Width) {
				return Line{}, 0, errors.New("lineflow: line width overflow")
			}
			if l.Wrap {
				it := graphemes.FromString(run.Text)
				for it.Next() {
					if space(it.Value()) {
						lastBreak = run.Start + it.End()
					}
				}
			}
		}
		if run.End < raw.End {
			next := line.End
			it := graphemes.FromString(l.text[next:])
			if it.Next() && space(it.Value()) && !l.PreserveSpaces {
				// An overflow at a separator does not split the preceding word.
				for {
					next += len(it.Value())
					if !it.Next() || !space(it.Value()) {
						break
					}
				}
				if next == len(l.text) {
					next++
				} else if hard(it.Value()) {
					next += len(it.Value())
				}
			} else if lastBreak > start {
				next = lastBreak
			}
			end := min(next, line.End)
			if !l.PreserveSpaces {
				end = start + visibleEnd(l.text[start:end])
			}
			if end < line.End {
				ok, err := l.trim(&line, end, l.Width)
				if err != nil {
					return Line{}, 0, err
				}
				if !ok {
					return line, line.End, nil
				}
			}
			return line, next, nil
		}
		if breakBytes != 0 {
			return line, line.End + breakBytes, nil
		}
		if line.End == len(l.text) {
			return line, line.End + 1, nil
		}
	}
}

// visibleEnd removes complete breakable separators, not parts of a cluster.
func visibleEnd(text string) int {
	end := 0
	it := graphemes.FromString(text)
	for it.Next() {
		if !space(it.Value()) {
			end = it.End()
		}
	}
	return end
}

// Removing context can widen a shaped word. Keep the original measured
// prefix when the proposed word break would overflow.
func (l *layout) trim(line *Line, end int, width float32) (bool, error) {
	for i := len(line.Runs) - 1; i >= 0; i-- {
		last := line.Runs[i]
		if last.Start >= end {
			continue
		}
		if end < last.End {
			last.Text = last.Text[:end-last.Start]
			last.End = end
			size, err := l.metrics(last.Text)
			if err != nil {
				return false, err
			}
			last.Size = size
		}
		if last.X+last.Size.Width > width {
			return false, nil
		}
		line.Width = last.X + last.Size.Width
		line.End = end
		line.Runs[i] = last
		line.Runs = line.Runs[:i+1]
		return true, nil
	}
	*line = Line{Start: line.Start, End: line.Start}
	return true, nil
}

func (l *layout) ellipsize(line *Line) error {
	const mark = "…"
	size, err := l.metrics(mark)
	if err != nil {
		return err
	}
	if size.Width > l.Width {
		*line = Line{Start: line.Start, End: line.Start}
		return nil
	}
	for len(line.Runs) > 0 {
		last := line.Runs[len(line.Runs)-1]
		if last.X+size.Width > l.Width {
			line.Width = last.X
			line.End = last.Start
			line.Runs = line.Runs[:len(line.Runs)-1]
			continue
		}
		prefix, err := l.fit(last, l.Width-size.Width-last.X)
		if err != nil {
			return err
		}
		end := prefix.End
		if prefix.End-prefix.Start == len(prefix.Text) {
			end = prefix.Start + visibleEnd(prefix.Text)
		}
		ok, err := l.trim(line, end, l.Width-size.Width)
		if err != nil {
			return err
		}
		if !ok {
			line.Width = last.X
			line.End = last.Start
			line.Runs = line.Runs[:len(line.Runs)-1]
			continue
		}
		break
	}
	// Prefer one shaped run. At the byte limit or with wider kerning,
	// the separately measured marker remains a valid fallback.
	if n := len(line.Runs); n > 0 {
		last := &line.Runs[n-1]
		if len(last.Text)+len(mark) <= runLimit {
			joined := last.Text + mark
			metrics, err := l.metrics(joined)
			if err != nil {
				return err
			}
			if last.X+metrics.Width <= l.Width {
				last.Text, last.Size = joined, metrics
				line.Width = last.X + metrics.Width
				return nil
			}
		}
	}
	line.Runs = append(line.Runs, Run{Text: mark, Start: line.End, End: line.End, X: line.Width, Size: size})
	line.Width += size.Width
	return nil
}
