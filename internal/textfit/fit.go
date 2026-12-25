// Package textfit selects and measures a label for a shared width budget. It
// leaves font resolution, placement, clipping, and paint commands to callers.
// To match Prism, a retained Button should place and round the label in absolute
// logical window coordinates, after including parent and content offsets. Keep
// the content clip unrounded and in the same space. Do not pass an absolute
// position to PaintContext.Add with a nonzero origin; it translates positions.
package textfit

import (
	"strings"

	"github.com/metalgrid/weld/ui"
)

// Measurer measures full runs using the caller's font and measurement service.
type Measurer ui.TextMeasurer

// Fit measures the full label once, then fits it to the available width.
// Empty text and nonpositive widths require no measurement.
func (measure Measurer) Fit(text, font string, size, width float32) (string, ui.Size, error) {
	if text == "" || width <= 0 {
		return "", ui.Size{}, nil
	}
	full, err := measure(text, font, size)
	if err != nil {
		return "", ui.Size{}, err
	}
	return measure.FitMeasured(text, font, size, width, full)
}

// FitMeasured uses the full label's existing measurement for this font and
// size. Only the default font (an empty font ID) is eligible for truncation.
// An empty result with no error means there is no drawable label.
func (measure Measurer) FitMeasured(text, font string, size, width float32, full ui.Size) (string, ui.Size, error) {
	if text == "" || width <= 0 {
		return "", ui.Size{}, nil
	}
	m := full
	if m.Width > width && font == "" {
		const ellipsis = "…"
		measureRun := func(run string) (ui.Size, error) {
			if run == text {
				return full, nil
			}
			return measure(run, font, size)
		}

		// Search complete runes and keep the last fitting probe's metrics.
		prefix := []rune(text)
		lo, hi := 0, len(prefix)
		var fitted string
		for lo < hi {
			mid := (lo + hi + 1) / 2
			run := string(prefix[:mid]) + ellipsis
			candidate, err := measureRun(run)
			if err != nil {
				return "", ui.Size{}, err
			}
			if candidate.Width <= width {
				lo, fitted, m = mid, run, candidate
			} else {
				hi = mid - 1
			}
		}
		// Measure the final run only if there was no winning probe or trimming
		// changes its text. Alignment needs the size of the run we actually draw.
		if lo == 0 || prefix[lo-1] == ' ' {
			fitted = strings.TrimRight(string(prefix[:lo]), " ") + ellipsis
			var err error
			m, err = measureRun(fitted)
			if err != nil {
				return "", ui.Size{}, err
			}
		}
		text = fitted
	}
	if m.Width <= 0 || m.Width > width {
		return "", ui.Size{}, nil
	}
	return text, m, nil
}
