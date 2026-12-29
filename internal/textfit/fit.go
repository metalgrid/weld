// Package textfit selects and measures a label for a shared width budget. It
// leaves font resolution, placement, clipping, and paint commands to callers.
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
	return measure.fitMeasured(text, font, size, width, full, font == "")
}

// FitLabel permits ellipsis for text in registered faces as well as the default face.
func (measure Measurer) FitLabel(text, font string, size, width float32) (string, ui.Size, error) {
	if text == "" || width <= 0 {
		return "", ui.Size{}, nil
	}
	full, err := measure(text, font, size)
	if err != nil {
		return "", ui.Size{}, err
	}
	return measure.fitMeasured(text, font, size, width, full, true)
}

func (measure Measurer) fitMeasured(text, font string, size, width float32, full ui.Size, ellipsisAllowed bool) (string, ui.Size, error) {
	if text == "" || width <= 0 {
		return "", ui.Size{}, nil
	}
	m := full
	if m.Width > width && ellipsisAllowed {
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
		var fitted, lastNonSpaceRun string
		var lastNonSpaceSize ui.Size
		for lo < hi {
			mid := (lo + hi + 1) / 2
			run := string(prefix[:mid]) + ellipsis
			candidate, err := measureRun(run)
			if err != nil {
				return "", ui.Size{}, err
			}
			if candidate.Width <= width {
				lo, fitted, m = mid, run, candidate
				if prefix[mid-1] != ' ' {
					lastNonSpaceRun, lastNonSpaceSize = run, candidate
				}
			} else {
				hi = mid - 1
			}
		}
		// Trimming may return to an earlier fitting probe. Only the longest
		// fitting prefix without trailing spaces can match the trimmed winner.
		if lo == 0 || prefix[lo-1] == ' ' {
			fitted = strings.TrimRight(string(prefix[:lo]), " ") + ellipsis
			if fitted == lastNonSpaceRun {
				m = lastNonSpaceSize
			} else {
				var err error
				m, err = measureRun(fitted)
				if err != nil {
					return "", ui.Size{}, err
				}
			}
		}
		text = fitted
	}
	if m.Width <= 0 || m.Width > width {
		return "", ui.Size{}, nil
	}
	return text, m, nil
}
