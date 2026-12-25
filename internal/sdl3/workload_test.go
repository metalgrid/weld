package sdl3

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	workloadWidth   = 1920
	workloadHeight  = 1080
	workloadColumns = 20
	workloadRows    = 50
	workloadLabels  = workloadColumns * workloadRows
	workloadRowStep = 20
	workloadOffsets = workloadRowStep // One row pitch, in one-pixel steps.
	workloadFont    = 14
)

// scrollWorkload owns a bounded set of frames in 1× logical pixel coordinates.
// All frames contain the same commands in the same order, even at clipped edges.
type scrollWorkload struct {
	frames [workloadOffsets][]ui.PaintCommand
}

// newScrollWorkload measures each distinct label once, then prepares every offset.
// Use Platform.MeasureText for native comparisons; the CPU fixture can supply a stub.
func newScrollWorkload(measure func(string, string, float32) (ui.Size, error)) (*scrollWorkload, error) {
	if measure == nil {
		return nil, errors.New("sdl3 workload: missing text measurer")
	}
	background := ui.PaintCommand{
		Type: ui.PaintRect, Rect: ui.Rect{Width: workloadWidth, Height: workloadHeight}, Color: ui.Color{A: 255},
	}

	// The child extends past the parent's left and top edges, but narrows its
	// right and bottom edges. The intersection cuts through edge labels.
	grid := ui.NewPaintContext(ui.Point{})
	grid.SetClip(ui.Rect{X: 44, Y: 44, Width: 1810, Height: 1006})
	grid = grid.Child(ui.Point{})
	grid.SetClip(ui.Rect{X: 24, Y: 32, Width: 1809, Height: 993})
	for i := range workloadLabels {
		label := fmt.Sprintf("%03d", i)
		size, err := measure(label, "", workloadFont)
		if err != nil {
			return nil, fmt.Errorf("sdl3 workload: measure %s: %w", label, err)
		}
		for _, v := range []float32{size.Width, size.Height} {
			if !(v > 0) || float64(v) != math.Trunc(float64(v)) || math.IsInf(float64(v), 0) {
				return nil, fmt.Errorf("sdl3 workload: expected positive integer text dimensions for %s, got %+v", label, size)
			}
		}
		grid.Add(ui.PaintCommand{
			Type: ui.PaintText, Text: label, FontSize: workloadFont,
			Color: ui.Color{R: 255, G: 255, B: 255, A: 255},
			Rect: ui.Rect{
				X: float32(32 + 94*(i%workloadColumns)), Y: float32(40 + workloadRowStep*(i/workloadColumns)),
				Width: size.Width, Height: size.Height,
			},
		})
	}

	base := append([]ui.PaintCommand{background}, grid.Commands()...)
	workload := &scrollWorkload{}
	workload.frames[0] = base
	for offset := 1; offset < workloadOffsets; offset++ {
		commands := slices.Clone(base)
		for i := range commands[1:] {
			commands[i+1].Rect.Y -= float32(offset)
		}
		workload.frames[offset] = commands
	}
	return workload, nil
}

// commands returns a reusable, read-only frame (including its clip pointers).
func (w *scrollWorkload) commands(offset int) ([]ui.PaintCommand, error) {
	if offset < 0 || offset >= workloadOffsets {
		return nil, fmt.Errorf("sdl3 workload: unsupported scroll offset %d", offset)
	}
	if w == nil || len(w.frames[offset]) != 1+workloadLabels {
		return nil, errors.New("sdl3 workload: missing prepared frame")
	}
	return w.frames[offset], nil
}

var _ = Describe("Scrolling benchmark workload", func() {
	It("prebuilds the same 1,000 labels and intersected clips at every integer offset", func() {
		calls := 0
		workload, err := newScrollWorkload(func(label, path string, size float32) (ui.Size, error) {
			Expect(label).To(Equal(fmt.Sprintf("%03d", calls)))
			Expect(path).To(BeEmpty())
			Expect(size).To(Equal(float32(14)))
			calls++
			return ui.Size{Width: 24, Height: 16}, nil
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(1000))
		base, err := workload.commands(0)
		Expect(err).NotTo(HaveOccurred())
		Expect(base).To(HaveLen(1001))
		Expect(base[0]).To(Equal(ui.PaintCommand{
			Type: ui.PaintRect, Rect: ui.Rect{Width: 1920, Height: 1080}, Color: ui.Color{A: 255},
		}))
		clip := ui.Rect{X: 44, Y: 44, Width: 1789, Height: 981}
		for i, command := range base[1:] {
			Expect(command).To(Equal(ui.PaintCommand{
				Type: ui.PaintText, Text: fmt.Sprintf("%03d", i), FontSize: 14,
				Color: ui.Color{R: 255, G: 255, B: 255, A: 255}, Clip: &clip,
				Rect: ui.Rect{X: float32(32 + 94*(i%20)), Y: float32(40 + 20*(i/20)), Width: 24, Height: 16},
			}))
		}
		for offset := range workloadOffsets {
			commands, err := workload.commands(offset)
			Expect(err).NotTo(HaveOccurred())
			Expect(commands).To(HaveLen(1001))
			Expect(commands[0]).To(Equal(base[0]))
			for i, command := range commands[1:] {
				command.Rect.Y += float32(offset)
				Expect(command == base[i+1]).To(BeTrue(), "offset %d, label %d", offset, i)
			}
			again, err := workload.commands(offset)
			Expect(err).NotTo(HaveOccurred())
			Expect(&again[0] == &commands[0]).To(BeTrue())
		}
		for _, offset := range []int{-1, workloadOffsets} {
			_, err := workload.commands(offset)
			Expect(err).To(MatchError(ContainSubstring("unsupported scroll offset")))
		}
	})

	It("rejects missing, failed, or invalid text measurements", func() {
		_, err := newScrollWorkload(nil)
		Expect(err).To(MatchError(ContainSubstring("missing text measurer")))
		cause := errors.New("measurement failed")
		_, err = newScrollWorkload(func(string, string, float32) (ui.Size, error) { return ui.Size{}, cause })
		Expect(err).To(MatchError(cause))
		for _, width := range []float32{0, -1, 1.5, float32(math.NaN()), float32(math.Inf(1))} {
			_, err = newScrollWorkload(func(string, string, float32) (ui.Size, error) {
				return ui.Size{Width: width, Height: 16}, nil
			})
			Expect(err).To(MatchError(ContainSubstring("positive integer text dimensions")))
		}
	})
})
