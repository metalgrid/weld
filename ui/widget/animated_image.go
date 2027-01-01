package widget

import (
	"github.com/metalgrid/weld/internal/animationasset"
	"github.com/metalgrid/weld/internal/animationplay"
	"github.com/metalgrid/weld/ui"
)

// AnimatedImage displays an animation without handling input. Each widget
// has independent playback; several widgets may share one animation. Mutate
// the widget on its window thread, as with other retained elements.
type AnimatedImage struct {
	image    Image
	playback animationplay.Playback[ui.Image]
}

// NewAnimatedImage creates a centered, contain-fitted, linearly filtered
// image. Playback starts after the first visible presentation. Layout rejects
// an invalid animation.
func NewAnimatedImage(id ui.ID, animation ui.Animation) *AnimatedImage {
	sequence := animationasset.Resolve(animation)
	first, _ := sequence.Frame(0)
	return &AnimatedImage{image: *NewImage(id, first), playback: animationplay.New(sequence)}
}

// ID returns the stable image identifier.
func (i *AnimatedImage) ID() ui.ID { return i.image.ID() }

// SetFit stages a fitting mode. Layout rejects an unknown mode.
func (i *AnimatedImage) SetFit(fit ImageFit) { i.image.SetFit(fit) }

// SetAlignment stages an alignment. Layout rejects an unknown alignment.
func (i *AnimatedImage) SetAlignment(alignment ImageAlignment) { i.image.SetAlignment(alignment) }

// SetFilter stages a sampling filter. Layout rejects an unknown filter.
func (i *AnimatedImage) SetFilter(filter ui.ImageFilter) { i.image.SetFilter(filter) }

// Play resumes playback or starts over if playback completed.
func (i *AnimatedImage) Play() { i.playback.Play() }

// Pause holds the current playback position.
func (i *AnimatedImage) Pause() { i.playback.Pause() }

// Stop holds the first frame and resets playback.
func (i *AnimatedImage) Stop() { i.playback.Stop() }

// SetLoop replaces the file's loop count. True loops indefinitely; false
// stops at the end of the current pass, holding the final frame.
func (i *AnimatedImage) SetLoop(loop bool) { i.playback.SetLoop(loop) }

// SetSpeed changes the playback rate without changing the current position.
// A rate of 1 uses the file's timing. Other rates must be positive and finite.
func (i *AnimatedImage) SetSpeed(rate float64) error { return i.playback.SetSpeed(rate) }

// Layout fits the animation canvas using the same rules as Image.
func (i *AnimatedImage) Layout(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
	return i.image.Layout(ctx, bounds)
}

// Paint records the image at the most recently laid out destination.
func (i *AnimatedImage) Paint(ctx *ui.PaintContext) { i.image.paint.draw(ctx, &i.playback) }

// HandleEvent ignores input for an animated image.
func (i *AnimatedImage) HandleEvent(*ui.EventContext, ui.Event) bool { return false }
