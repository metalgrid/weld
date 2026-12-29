package widget

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

const virtualCaptionMaxBytes = 256

// virtualCaption fits a single line without measuring or retaining the model's
// full text. Callers paint the returned caption with textcell.SnapWindow.
func virtualCaption(measure ui.TextMeasurer, style textcell.CaptionStyle, bounds ui.Rect, run textcell.Run) (textcell.Caption, error) {
	const ellipsis = "…"
	text := run.Text
	probeLimit := virtualCaptionMaxBytes
	truncated := len(text) > virtualCaptionMaxBytes
	if truncated {
		end := virtualCaptionMaxBytes - len(ellipsis)
		for range utf8.UTFMax - 1 {
			if utf8.RuneStart(text[end]) {
				break
			}
			end--
		}
		text = strings.TrimRight(text[:end], " ")
		probeLimit = len(text) + len(ellipsis)
	}
	if !utf8.ValidString(text) || strings.ContainsAny(text, "\x00\r\n") {
		return textcell.Caption{}, errors.New("widget: virtual caption requires single-line UTF-8 text")
	}
	if truncated {
		run.Text = text + ellipsis
	} else {
		run.Text = strings.Clone(text)
	}

	caption := style.Place(bounds, run)
	fit := textfit.Measurer(func(candidate, font string, size float32) (ui.Size, error) {
		// A width probe can append another marker to the capped text. Reject
		// it before calling the renderer so the byte limit also holds there.
		if len(candidate) > probeLimit {
			return ui.Size{Width: float32(math.Inf(1))}, nil
		}
		if measure == nil {
			return ui.Size{}, errors.New("no text measurer")
		}
		return measure(candidate, font, size)
	})
	if err := caption.FitLabel(fit); err != nil {
		return textcell.Caption{}, fmt.Errorf("widget: fit virtual caption: %w", err)
	}
	return caption, nil
}
