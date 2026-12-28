package sdl3

import (
	"fmt"
	"image"
	"testing"

	"github.com/metalgrid/weld/ui"
)

func checkGPUPaths(r *gpuPaintRenderer) error {
	commands, err := pathScene(1)
	if err != nil {
		return err
	}
	for _, factor := range []float32{1, 1.5, 2, 1} {
		scale, err := newGPUPaintScale(ui.Size{Width: 128 / factor, Height: 64 / factor}, image.Pt(128, 64))
		if err != nil {
			return err
		}
		draws, err := prepareGPUPaint(commands, 128, 64, &scale)
		if err != nil {
			return err
		}
		got, err := r.renderDraws(draws)
		if err != nil {
			return err
		}
		if err := checkPathScene(got, float64(factor), scale.logical.Width); err != nil {
			return fmt.Errorf("sdl3 gpu: %w", err)
		}
	}
	return nil
}

func BenchmarkPathPreparation(b *testing.B) {
	commands, err := pathScene(1)
	if err != nil {
		b.Fatal(err)
	}
	var prep gpuPaintPreparation
	b.ReportAllocs()
	var records int
	for b.Loop() {
		if err := prep.prepare(commands, 128, 64, nil); err != nil {
			b.Fatal(err)
		}
		records = len(prep.draws[1].path.frame.data)
		prep.reset()
	}
	b.ReportMetric(float64(records*16), "edge-bytes/frame")
}
