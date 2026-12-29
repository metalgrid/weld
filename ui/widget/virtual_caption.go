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

	// Use the shared fitter's default-font ellipsis policy, while measuring
	// every candidate with the actual face. Other callers keep their policy.
	font := run.Font
	run.Font = ""
	caption := style.Place(bounds, run)
	fit := textfit.Measurer(func(candidate, _ string, size float32) (ui.Size, error) {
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
	if err := caption.Fit(fit, nil); err != nil {
		return textcell.Caption{}, fmt.Errorf("widget: fit virtual caption: %w", err)
	}
	if font == "" {
		return caption, nil
	}

	// A Caption only exposes its fitted run through paint. Read the payload
	// from a private command buffer and put back the face used to measure it.
	var snapshot ui.PaintContext
	caption.Paint(&snapshot, textcell.SnapWindow)
	commands := snapshot.Commands()
	if len(commands) == 0 {
		return textcell.Caption{}, nil
	}
	command := commands[0]
	run.Font, run.Text = font, command.Text
	run.Size = ui.Size{Width: command.Rect.Width, Height: command.Rect.Height}
	return style.Place(bounds, run), nil
}
