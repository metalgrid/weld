// Package animationasset decodes bounded, immutable animations for Weld's
// internal consumers. It does not own playback state or renderer resources.
package animationasset

import (
	"image"
	"time"
)

// Handle is a comparable reference to a sequence. Embed it to let internal
// consumers resolve the sequence without exposing a public frame API.
type Handle[T any] struct{ sequence *Sequence[T] }

func (h Handle[T]) animationAssetHandle() Handle[T] { return h }

type source[T any] interface{ animationAssetHandle() Handle[T] }

// Resolve returns a read-only sequence. An invalid handle resolves to nil.
func Resolve[T any](animation source[T]) *Sequence[T] {
	if animation == nil {
		return nil
	}
	return animation.animationAssetHandle().sequence
}

type frame[T any] struct {
	image    T
	duration time.Duration
}

// Sequence holds the full-canvas snapshots of one pass. Its methods accept a
// nil receiver, which represents an invalid animation.
type Sequence[T any] struct {
	size       image.Point
	frames     []frame[T]
	totalPlays uint64
}

// Size returns the canvas size.
func (s *Sequence[T]) Size() image.Point {
	if s == nil {
		return image.Point{}
	}
	return s.size
}

// FrameCount returns the number of frames in one pass.
func (s *Sequence[T]) FrameCount() int {
	if s == nil {
		return 0
	}
	return len(s.frames)
}

// TotalPlays returns the number of passes including the first; zero indicates
// indefinite playback for a valid sequence.
func (s *Sequence[T]) TotalPlays() uint64 {
	if s == nil {
		return 0
	}
	return s.totalPlays
}

// Frame returns the snapshot and positive effective duration at index. An
// invalid index returns the zero snapshot and a zero duration.
func (s *Sequence[T]) Frame(index int) (T, time.Duration) {
	if s == nil || index < 0 || index >= len(s.frames) {
		var zero T
		return zero, 0
	}
	f := s.frames[index]
	return f.image, f.duration
}
