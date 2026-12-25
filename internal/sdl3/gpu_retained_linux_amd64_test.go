package sdl3

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"github.com/metalgrid/weld/ui"
)

func (r *gpuPaintTestResult) checkRetainedText(renderer *gpuPaintRenderer) error {
	cache := &renderer.atlas.retained
	cache.clear()
	backing := strings.Repeat("Wiii", 1<<16)
	first := ui.PaintCommand{Type: ui.PaintText, Text: backing[:4], FontSize: 17.625,
		Color: ui.Color{R: 255, A: 255}, Rect: ui.Rect{X: 4, Y: 4}}
	original, err := renderer.render([]ui.PaintCommand{first})
	if err != nil {
		return err
	}
	font, err := newGPUFontKey(first.FontPath, first.FontSize)
	if err != nil {
		return err
	}
	key := gpuRetainedKey{font: renderer.atlas.fontFor(font), text: first.Text}
	e := cache.entries[key]
	if e == nil || unsafe.StringData(e.Value.(*gpuRetainedText).key.text) == unsafe.StringData(first.Text) {
		return errors.New("retained text did not take ownership of the substring bytes")
	}

	changed := first
	changed.Rect = ui.Rect{X: 12, Y: 18}
	changed.Clip = new(ui.Rect{X: 14, Y: 20, Width: 17, Height: 14})
	changed.Color = ui.Color{G: 255, A: 182}
	changed.FontPath, changed.FontSize = GoRegularFontIdentifier, 17.626 // Same actual face and size.
	warm, err := renderer.render([]ui.PaintCommand{changed})
	if err != nil {
		return err
	}
	if cache.entries[key] != e || len(cache.entries) != 1 || bytes.Equal(original.Pix, warm.Pix) {
		return errors.New("changing origin, clip and tint did not replay the same retained text")
	}
	cache.clear()
	cold, err := renderer.render([]ui.PaintCommand{changed})
	if err != nil {
		return err
	}
	if !bytes.Equal(cold.Pix, warm.Pix) {
		return errors.New("warm text pixels differ from the cold draw at the new origin, clip and tint")
	}

	mono, larger, other := changed, changed, changed
	mono.FontPath = GoMonoFontIdentifier
	larger.FontSize++
	other.Text = "iiWW"
	if _, err := renderer.render([]ui.PaintCommand{changed, mono, larger, other}); err != nil {
		return err
	}
	if len(cache.entries) != 4 {
		return errors.New("changing face, size or content did not create distinct retained texts")
	}
	return r.checkRetainedPressure(renderer)
}

func (r *gpuPaintTestResult) checkRetainedPressure(renderer *gpuPaintRenderer) error {
	cache := &renderer.atlas.retained
	font, err := newGPUFontKey("", 14)
	if err != nil {
		return err
	}
	for _, tc := range []struct {
		name, prefix, suffix string
		batch, frames, want  int
	}{
		{name: "entries", batch: gpuRetainedMaxEntries, frames: 2, want: gpuRetainedMaxEntries},
		{name: "bytes", suffix: strings.Repeat(" ", gpuAtlasMaxUTF8-4), batch: gpuRetainedMaxBytes/gpuAtlasMaxUTF8 + 1, frames: 2, want: gpuRetainedMaxBytes / gpuAtlasMaxUTF8},
		{name: "vertices", prefix: strings.Repeat("I", gpuAtlasMaxUTF8-4), batch: gpuPaintMaxVertices / (6 * gpuAtlasMaxUTF8), frames: 3, want: gpuRetainedMaxVertices / (6 * gpuAtlasMaxUTF8)},
	} {
		cache.clear()
		commands := make([]ui.PaintCommand, tc.batch)
		var oldest gpuRetainedKey
		for frame := range tc.frames {
			for i := range commands {
				commands[i] = ui.PaintCommand{Type: ui.PaintText, Text: fmt.Sprintf("%s%04x%s", tc.prefix, frame*tc.batch+i, tc.suffix),
					FontSize: 14, Color: ui.Color{A: 255}, Rect: ui.Rect{X: 2, Y: -100}}
			}
			// These two visible runs bracket the batch. The last run in the
			// byte-pressure frame cannot be retained while its peers are live.
			commands[0].Rect.Y, commands[len(commands)-1].Rect.Y = 2, 28
			got, err := renderer.render(commands)
			if err != nil {
				return fmt.Errorf("%s pressure frame %d: %w", tc.name, frame, err)
			}
			handle := renderer.atlas.fontFor(font)
			if frame == 0 {
				oldest = gpuRetainedKey{font: handle, text: commands[0].Text}
				if cache.entries[oldest] == nil {
					return fmt.Errorf("%s pressure evicted an entry used by the current frame", tc.name)
				}
			}
			if len(cache.entries) > gpuRetainedMaxEntries || cache.bytes > gpuRetainedMaxBytes || cache.vertices > gpuRetainedMaxVertices ||
				frame == tc.frames-1 && (len(cache.entries) != tc.want || cache.entries[oldest] != nil) {
				return fmt.Errorf("%s pressure frame %d: unexpected cache occupancy (%d entries, %d bytes, %d vertices)",
					tc.name, frame, len(cache.entries), cache.bytes, cache.vertices)
			}
			if tc.name == "bytes" && frame == tc.frames-1 {
				last := commands[len(commands)-1]
				if cache.entries[gpuRetainedKey{font: handle, text: last.Text}] != nil {
					return errors.New("byte overflow did not fall back to transient text")
				}
				want, err := renderer.render([]ui.PaintCommand{commands[0], last})
				if err != nil {
					return err
				}
				if !bytes.Equal(want.Pix, got.Pix) {
					return errors.New("cache pressure changed retained or transient text pixels")
				}
			}
		}
	}
	return nil
}
