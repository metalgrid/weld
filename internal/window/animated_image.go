package window

import (
	"time"

	"github.com/metalgrid/weld/internal/animationplay"
	"github.com/metalgrid/weld/ui"
)

const (
	imageDeadline        = "animated-images"
	imageWaitGranularity = time.Millisecond // SDL event waits have millisecond resolution.
)

type imagePlayback = animationplay.Playback[ui.Image]
type imageSample = animationplay.Sample[ui.Image]

type imagePlaybackState struct {
	active    map[*imagePlayback]struct{}
	sampled   map[*imagePlayback]imageSample
	paintOnly bool
}

// sampleImages uses the final command list, not the widget's paint context.
// A parent may have appended commands under a tighter clip or omitted them.
func (w *window) sampleImages(commands []ui.PaintCommand, size ui.Size, now time.Time) []ui.PaintCommand {
	s := &w.images
	n := 0
	for i := range commands {
		command := &commands[i]
		p := animationplay.Take(command)
		if p != nil {
			if command.Type != ui.PaintImage || command.Image == nil || !visibleImage(*command, size) {
				continue
			}
			sample, ok := s.sampled[p]
			if !ok {
				sample = p.Sample(now, w.motion.reduced)
				if !w.motion.reduced {
					if s.sampled == nil {
						s.sampled = make(map[*imagePlayback]imageSample)
					}
					s.sampled[p] = sample
				}
			}
			if command.Image.Image != sample.Image {
				command.Image = new(ui.ImageDraw{Image: sample.Image, Filter: command.Image.Filter})
			}
		}
		if n != i {
			commands[n] = *command
		}
		n++
	}
	clear(commands[n:])

	// If this draw is skipped, only the presentation retry should drive the
	// next attempt. The last presented clocks remain active until it commits.
	w.deadlines.Cancel(imageDeadline)
	return commands[:n]
}

func visibleImage(command ui.PaintCommand, size ui.Size) bool {
	r := command.Rect
	left, top, right, bottom := max(0, r.X), max(0, r.Y), min(size.Width, r.X+r.Width), min(size.Height, r.Y+r.Height)
	if c := command.RenderClip(); c != nil {
		left, top = max(left, c.X), max(top, c.Y)
		right, bottom = min(right, c.X+c.Width), min(bottom, c.Y+c.Height)
	}
	return right > left && bottom > top
}

func (w *window) presentImages(sampledAt time.Time) {
	s := &w.images
	if len(s.sampled) == 0 && len(s.active) == 0 {
		return
	}
	clock := w.motion.now
	if clock == nil {
		clock = time.Now
	}
	presentedAt := clock()
	for p := range s.active {
		if _, present := s.sampled[p]; !present {
			p.Freeze(presentedAt)
			delete(s.active, p)
		}
	}
	var next time.Time
	for p, sample := range s.sampled {
		running, at := p.Present(sample, sampledAt, presentedAt, clock)
		if running {
			if s.active == nil {
				s.active = make(map[*imagePlayback]struct{})
			}
			s.active[p] = struct{}{}
		} else {
			delete(s.active, p)
		}
		if !at.IsZero() && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	if !next.IsZero() && w.mailbox.Claim() {
		// A frame boundary can pass during every draw. Leave time to wait
		// after presentation without changing the source clock or replaying
		// the skipped frames.
		floor := presentedAt.Add(imageWaitGranularity)
		if next.Before(floor) {
			next = floor
		}
		w.deadlines.Schedule(imageDeadline, next, w.repaintImages)
	}
}

func (w *window) repaintImages(time.Time) error {
	if w.mailbox.Claim() {
		if !w.dirty {
			w.images.paintOnly = true
		}
		w.dirty = true
	}
	return nil
}

func (w *window) freezeImages() {
	clear(w.images.sampled)
	if len(w.images.active) != 0 {
		now := w.motion.time()
		for p := range w.images.active {
			p.Freeze(now)
		}
		clear(w.images.active)
	}
	w.deadlines.Cancel(imageDeadline)
}
