// Package animationplay owns UI-thread playback and its private paint marker.
// It does not own timers, presentation, or backend resources.
package animationplay

import (
	"errors"
	"math"
	"math/big"
	"sort"
	"time"

	"github.com/metalgrid/weld/internal/animationasset"
)

// Playback is one widget's clock over a shared, immutable sequence.
type Playback[T any] struct {
	sequence *animationasset.Sequence[T]
	ends     []time.Duration
	rate     *big.Rat // Nil is the default rate of 1.
	plays    uint64   // Zero is indefinite.
	position position
	paused   bool
	anchor   time.Time
	clock    func() time.Time // Non-nil only while visibly running.
}

type position struct {
	offset    time.Duration
	fraction  *big.Rat // Fraction of one source nanosecond, or nil.
	remaining uint64   // Includes the current pass; zero is indefinite.
	done      bool
}

// Sample describes the candidate for one paint attempt, not a commitment.
type Sample[T any] struct {
	Image    T
	position position
}

// New starts with autoplay intent but no clock until visible presentation.
func New[T any](sequence *animationasset.Sequence[T]) Playback[T] {
	p := Playback[T]{sequence: sequence, plays: sequence.TotalPlays()}
	p.position.remaining = p.plays
	p.ends = make([]time.Duration, sequence.FrameCount())
	var end time.Duration
	for i := range p.ends {
		_, delay := sequence.Frame(i)
		end += delay // The asset validates the duration of a full pass.
		p.ends[i] = end
	}
	return p
}

// Play resumes the held position or restarts a completed sequence.
func (p *Playback[T]) Play() {
	p.checkpoint()
	if p.position.done {
		p.position = position{remaining: p.plays}
	}
	p.paused = false
}

// Pause holds the current playback position.
func (p *Playback[T]) Pause() {
	p.checkpoint()
	p.paused = true
	p.clock = nil
}

// Stop holds the first frame and resets the pass count.
func (p *Playback[T]) Stop() {
	p.paused = true
	p.position = position{remaining: p.plays}
	p.clock = nil
}

// SetLoop replaces the file's pass count with indefinite or one-pass playback.
func (p *Playback[T]) SetLoop(loop bool) {
	p.checkpoint()
	p.plays = 0
	if !loop {
		p.plays = 1
	}
	p.position.remaining = p.plays
}

// SetSpeed changes the rate without changing the playhead.
func (p *Playback[T]) SetSpeed(rate float64) error {
	if !(rate > 0) || math.IsInf(rate, 1) {
		return errors.New("widget: animated image speed must be positive and finite")
	}
	p.checkpoint()
	p.rate = nil
	if rate != 1 {
		p.rate = new(big.Rat).SetFloat64(rate)
	}
	return nil
}

// HeldImage returns the last committed snapshot, for paint outside a window.
func (p *Playback[T]) HeldImage() T {
	image, _ := p.sequence.Frame(p.index(p.position))
	return image
}

// Sample selects a frame without starting or changing the clock.
func (p *Playback[T]) Sample(now time.Time, reduced bool) Sample[T] {
	if reduced {
		image, _ := p.sequence.Frame(0)
		return Sample[T]{Image: image, position: p.position}
	}
	pos := p.at(now)
	image, _ := p.sequence.Frame(p.index(pos))
	return Sample[T]{Image: image, position: pos}
}

// Present commits a visible snapshot. A newly visible clock starts after
// presentation; an established one keeps counting time spent rendering.
// A zero deadline means playback has no further visual change to schedule.
func (p *Playback[T]) Present(sample Sample[T], sampledAt, presentedAt time.Time, clock func() time.Time) (running bool, deadline time.Time) {
	p.position = sample.position
	if p.paused || p.position.done || len(p.ends) <= 1 {
		p.clock = nil
		return false, time.Time{}
	}
	p.anchor = sampledAt
	if p.clock == nil {
		p.anchor = presentedAt
	}
	p.clock = clock
	if p.position.remaining == 0 && p.rate != nil && p.rate.IsInt() {
		var pass, remainder big.Int
		pass.SetInt64(int64(p.ends[len(p.ends)-1]))
		if remainder.Mod(p.rate.Num(), &pass).Sign() == 0 {
			// Each observable nanosecond advances whole passes. Keep the
			// clock for controls, but the infinite sequence cannot change frames.
			return true, time.Time{}
		}
	}
	i := p.index(p.position)
	if i == len(p.ends)-1 && p.position.remaining == 1 {
		// The last frame already holds. Observe completion lazily on the
		// next control or paint, rather than waking to draw the same frame.
		return true, time.Time{}
	}
	return true, p.anchor.Add(p.until(p.ends[i] - p.position.offset))
}

// Freeze holds the playhead without changing the user's playback intent.
func (p *Playback[T]) Freeze(now time.Time) {
	p.position = p.at(now)
	p.clock = nil
}

func (p *Playback[T]) checkpoint() {
	if p.clock != nil {
		now := p.clock()
		p.position = p.at(now)
		p.anchor = now
		if p.position.done {
			p.clock = nil
		}
	}
}

func (p *Playback[T]) index(pos position) int {
	if pos.done {
		return len(p.ends) - 1
	}
	return sort.Search(len(p.ends), func(i int) bool { return p.ends[i] > pos.offset })
}

func (p *Playback[T]) at(now time.Time) position {
	pos := p.position
	if p.clock == nil || !now.After(p.anchor) {
		return pos
	}
	pass := p.ends[len(p.ends)-1]
	elapsed := now.Sub(p.anchor)
	if p.rate == nil && pos.fraction == nil {
		// The unsigned sum accommodates two positive durations without overflow.
		total := uint64(pos.offset) + uint64(elapsed)
		return pos.advance(total/uint64(pass), time.Duration(total%uint64(pass)), nil)
	}

	// A positive finite float64 can scale elapsed time beyond any integer
	// range, or below one nanosecond. Use its exact rational value so
	// repeated presentations never lose the fractional source time.
	total := new(big.Rat).SetInt64(int64(elapsed))
	if p.rate != nil {
		total.Mul(total, p.rate)
	}
	total.Add(total, new(big.Rat).SetInt64(int64(pos.offset)))
	if pos.fraction != nil {
		total.Add(total, pos.fraction)
	}
	den := total.Denom()
	passNumerator := new(big.Int).Mul(den, big.NewInt(int64(pass)))
	passes, rem := new(big.Int).QuoRem(total.Num(), passNumerator, new(big.Int))
	if pos.remaining != 0 && !passes.IsUint64() {
		return position{done: true}
	}
	offset, frac := new(big.Int).QuoRem(rem, den, new(big.Int))
	var fraction *big.Rat
	if frac.Sign() != 0 {
		fraction = new(big.Rat).SetFrac(frac, den)
	}
	if pos.remaining == 0 {
		return pos.advance(0, time.Duration(offset.Int64()), fraction)
	}
	return pos.advance(passes.Uint64(), time.Duration(offset.Int64()), fraction)
}

func (pos position) advance(passes uint64, offset time.Duration, fraction *big.Rat) position {
	if pos.remaining != 0 {
		if passes >= pos.remaining {
			return position{done: true}
		}
		pos.remaining -= passes
	}
	pos.offset, pos.fraction = offset, fraction
	return pos
}

func (p *Playback[T]) until(whole time.Duration) time.Duration {
	if p.rate == nil {
		return whole // Ceiling is unchanged by subtracting a fraction below one.
	}
	wait := new(big.Rat).SetInt64(int64(whole))
	if p.position.fraction != nil {
		wait.Sub(wait, p.position.fraction)
	}
	wait.Quo(wait, p.rate)
	ns, rem := new(big.Int).QuoRem(wait.Num(), wait.Denom(), new(big.Int))
	if rem.Sign() > 0 {
		ns.Add(ns, big.NewInt(1))
	}
	if !ns.IsInt64() {
		return math.MaxInt64
	}
	return time.Duration(ns.Int64())
}
