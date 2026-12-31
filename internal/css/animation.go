package css

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

type animation struct {
	name   string
	timing Transition
	count  uint64 // Zero denotes infinite for a named animation.
	frames *keyframes
}

func (animation) isPropertyValue() {}

func (v TokenRange) compileAnimation() ([]assignment, error) {
	var fields [5]Token
	n, separated := 0, true
	for _, token := range v.tokens {
		if token.Kind == Whitespace || token.Kind == Comment {
			separated = true
			continue
		}
		if n == len(fields) {
			return nil, &Diagnostic{token.Span, "too many fields in animation"}
		}
		if !separated {
			return nil, &Diagnostic{token.Span, "expected a separator between animation fields"}
		}
		fields[n] = token
		n++
		separated = false
	}
	if n == 0 || fields[0].Kind != Ident {
		return nil, &Diagnostic{v.Span(), "expected an animation name or none"}
	}
	name := fields[0]
	if v.transitionText(name) == "none" {
		if n != 1 {
			return nil, &Diagnostic{v.Span(), "animation none cannot have timing fields"}
		}
		return []assignment{{animationSlot, animation{}}}, nil
	}
	if n < 2 {
		return nil, &Diagnostic{name.Span, "missing animation duration"}
	}
	duration, ok := v.transitionTime(fields[1])
	if !ok || duration <= 0 {
		return nil, &Diagnostic{fields[1].Span, "animation duration must be positive and at most 60s"}
	}
	a := animation{
		name:   strings.Clone(v.source[name.Span.Start:name.Span.End]),
		timing: Transition{Duration: duration, Easing: "ease"}, count: 1,
	}
	rest := fields[2:n]
	if len(rest) != 0 && rest[0].Kind == Ident {
		curve := Easing(v.transitionText(rest[0]))
		if slices.Contains(supportedEasings[:], curve) {
			a.timing.Easing = curve
			rest = rest[1:]
		} else if curve != "infinite" {
			return nil, &Diagnostic{rest[0].Span, "unsupported animation easing"}
		}
	}
	if len(rest) != 0 && rest[0].Kind == Dimension {
		a.timing.Delay, ok = v.transitionTime(rest[0])
		if !ok {
			return nil, &Diagnostic{rest[0].Span, "animation delay must be between 0ms and 60s"}
		}
		rest = rest[1:]
	}
	if len(rest) != 0 {
		token := rest[0]
		raw := v.transitionText(token)
		if token.Kind == Ident && raw == "infinite" {
			a.count = 0
		} else {
			count, err := strconv.ParseUint(strings.TrimPrefix(raw, "+"), 10, 64)
			if token.Kind != Number || err != nil || count == 0 {
				return nil, &Diagnostic{token.Span, "animation iteration count must be a positive integer or infinite"}
			}
			a.count = count
		}
		if len(rest) != 1 {
			return nil, &Diagnostic{rest[1].Span, "unexpected field after animation iteration count"}
		}
	}
	return []assignment{{animationSlot, a}}, nil
}

type animationReference struct {
	assignment *assignment
	source     Source
	span       Span
}

func (c *cascadeCompiler) linkAnimation(entry *assignment, source Source, span Span) error {
	a := entry.value.(animation)
	if a.name == "" {
		return nil
	}
	frames := c.keyframes[a.name]
	if frames == nil {
		return source.diagnostic(span, fmt.Sprintf("undefined keyframes %q", a.name))
	}
	a.frames = frames
	entry.value = a
	return nil
}

func (s Style) animation() animation {
	a, _ := s.values[animationSlot].(animation)
	return a
}

// HasMotion reports whether a style specifies playback or a transition.
func (s Style) HasMotion() bool { return s.HasTransitions() || s.animation().frames != nil }

// AnimatesColor includes transitions and keyframes that can affect foreground.
func (s Style) AnimatesColor() bool {
	a := s.animation()
	return s.TransitionsColor() || a.frames != nil && a.frames.mask.has(0)
}

// StageMotion samples transitions and keyframes for layout. A new animation
// produces its phase-zero paint (normal paint during delay) and a wake relative
// to presentation. Existing motion keeps its absolute timing.
func (s Style) StageMotion(now time.Time, previous Style, last Sample, defaults, before *PaintDefaults, fresh bool) (Sample, time.Time, time.Duration) {
	a := s.animation()
	var start, animationWake time.Time
	var activate bool
	var keyframePaint paintMask
	var percent float64
	if a.frames != nil {
		activate = fresh || a != previous.animation()
		if activate || last.runningAnimation {
			start = last.animationStart
			if activate {
				start = now.Add(a.timing.Delay)
			}
			animationWake, percent, keyframePaint = a.sampleTime(now, start)
		}
	}

	out := Sample{Style: s}
	var wake time.Time
	if !fresh {
		// A keyframe owns its slots until it ends, and releases them directly
		// to current normal paint, not to an underlying transition.
		blocked := keyframePaint
		if last.runningAnimation && !now.Before(last.animationStart) {
			// A frame can skip the entire active interval after presenting
			// only the delay. The animation still displaced those tracks.
			blocked |= last.animationPaint
		}
		out, wake = s.sampleTransitions(now, previous, last, defaults, before, blocked)
	}
	out.runningAnimation = !animationWake.IsZero()
	out.pendingAnimation = activate
	out.animationStart = start
	if out.runningAnimation {
		out.animationPaint = a.frames.mask
	}
	if keyframePaint != 0 {
		if len(out.tracks) == 0 {
			out.Style.values = maps.Clone(s.values)
		}
		a.frames.sample(out.Style.values, a.timing.Easing, percent)
		out.active |= keyframePaint
	}
	if activate {
		return out, wake, animationWake.Sub(now)
	}
	if !animationWake.IsZero() && (wake.IsZero() || animationWake.Before(wake)) {
		wake = animationWake
	}
	return out, wake, 0
}

// PresentAnimation anchors a staged activation without changing its paint or
// touching its transition tracks. An established animation keeps its start.
func (s Sample) PresentAnimation(at time.Time) Sample {
	if s.pendingAnimation {
		s.pendingAnimation = false
		s.animationStart = at.Add(s.Style.animation().timing.Delay)
	}
	return s
}

func (a animation) sampleTime(now, start time.Time) (time.Time, float64, paintMask) {
	elapsed := now.Sub(start)
	if elapsed < 0 {
		return start, 0, 0
	}
	duration := a.timing.Duration
	iteration := uint64(elapsed / duration)
	if a.count != 0 && iteration >= a.count {
		return time.Time{}, 0, 0
	}
	phase := elapsed % duration
	next := paintSampleInterval
	// Do not multiply count by duration unless the remaining playback fits
	// in the next sample interval. Short loops need no extra wake per cycle.
	if a.count != 0 && a.count-iteration <= uint64((next+phase)/duration) {
		next = time.Duration(a.count-iteration)*duration - phase
	}
	return now.Add(next), 100 * float64(phase) / float64(duration), a.frames.mask
}

func (k *keyframes) sample(values map[propertySlot]propertyValue, curve Easing, percent float64) {
	i, exact := slices.BinarySearchFunc(k.stops, percent, func(s keyframeStop, p float64) int {
		return cmp.Compare(s.percent, p)
	})
	if exact {
		for j, value := range k.stops[i].paint {
			if k.mask.has(j) {
				values[propertySlot(transitionTargets[j])] = value
			}
		}
		return
	}
	from, to := &k.stops[i-1], &k.stops[i]
	t := eased(curve, (percent-from.percent)/(to.percent-from.percent))
	for j, value := range from.paint {
		if k.mask.has(j) {
			values[propertySlot(transitionTargets[j])] = mixKeyframePaint(value, to.paint[j], t)
		}
	}
}

func mixKeyframePaint(from, to propertyValue, t float64) propertyValue {
	if from == to {
		return from
	}
	if a, ok := from.(Gradient); ok {
		b := to.(Gradient)
		if a.None || b.None || a.Direction != b.Direction {
			// There is no shared gradient geometry to interpolate.
			if t < .5 {
				return from
			}
			return to
		}
	}
	return mixPaint(from, to, t)
}
