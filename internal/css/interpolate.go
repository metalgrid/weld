package css

import (
	"image/color"
	"maps"
	"math"
	"time"
)

// PaintDefaults supplies host values when a state omits a declaration.
// Parts use the host paint selected for each endpoint.
type PaintDefaults struct {
	Text, Background, Selection, Shadow color.NRGBA
	Radius                              float32
	Gradient                            Gradient
}

func paintRGBA(c color.NRGBA) rgbaValue { return rgbaValue{c.R, c.G, c.B, c.A} }

func (s Style) endpoint(slot propertySlot, d *PaintDefaults) propertyValue {
	if v := s.values[slot]; v != nil || d == nil {
		return v
	}
	switch slot {
	case "color":
		return paintRGBA(d.Text)
	case "background-color":
		return paintRGBA(d.Background)
	case "selection-color":
		return paintRGBA(d.Selection)
	case "border-color":
		return rgbaValue{}
	case "shadow-color":
		return paintRGBA(d.Shadow)
	case "border-radius":
		return lengthValue{px: d.Radius}
	case "gradient":
		return d.Gradient
	}
	return nil
}

// Sample keeps the last presented paint and only the unfinished tracks.
// It never retains an earlier sample or changes a compiled style.
type Sample struct {
	Style  Style
	tracks []paintTrack
	active paintMask

	runningAnimation bool
	pendingAnimation bool
	animationStart   time.Time
	animationPaint   paintMask
}

// ActivelySamples reports whether motion supplies this property's paint, even
// when it matches the normal style. It includes a displayed transition sample
// held through a retarget delay, but not a delay before motion has supplied paint.
func (s Sample) ActivelySamples(property string) bool {
	for i, target := range transitionTargets {
		if target == property {
			return s.active.has(i)
		}
	}
	return false
}

// WithoutBorderRadius returns a paint style that lets the caller supply the
// radius, without modifying the original style.
func (s Style) WithoutBorderRadius() Style {
	if _, ok := s.Length("border-radius"); ok {
		s.values = maps.Clone(s.values)
		delete(s.values, "border-radius")
	}
	return s
}

type paintTrack struct {
	slot         propertySlot
	from, target propertyValue
	start        time.Time
	timing       Transition
}

func (s Sample) track(slot propertySlot) (paintTrack, bool) {
	for _, t := range s.tracks {
		if t.slot == slot {
			return t, true
		}
	}
	return paintTrack{}, false
}

// Sample applies the destination's transition list. A zero wake time means
// the result is final. Delays need only one wake at their end.
func (s Style) Sample(now time.Time, previous Style, last Sample, defaults *PaintDefaults) (Sample, time.Time) {
	return s.SampleFrom(now, previous, last, defaults, defaults)
}

// SampleFrom allows a part to inherit different paint in each state.
func (s Style) SampleFrom(now time.Time, previous Style, last Sample, defaults, before *PaintDefaults) (Sample, time.Time) {
	return s.sampleTransitions(now, previous, last, defaults, before, 0)
}

const paintSampleInterval = time.Second / 60

func (s Style) sampleTransitions(now time.Time, previous Style, last Sample, defaults, before *PaintDefaults, blocked paintMask) (Sample, time.Time) {
	out := Sample{Style: s}
	var wake time.Time
	list := s.Transitions()
	if list == nil {
		return out, wake
	}
	for i, timing := range list.entries {
		slot := propertySlot(transitionTargets[i])
		if timing.Easing == "" || blocked.has(i) {
			continue
		}
		target := s.endpoint(slot, defaults)
		old := previous.endpoint(slot, before)
		t, running := last.track(slot)
		// Leave an inherited slot under host control unless a transition is
		// returning to that fallback.
		if !running && s.values[slot] == nil && previous.values[slot] == nil {
			continue
		}
		if running {
			// A fallback can itself be moving. Compare its destination, not
			// its intermediate paint, when deciding whether to restart.
			old = t.target
		}
		if old != target {
			if running {
				old = last.Style.values[slot]
			}
			if old == target || old == nil || target == nil {
				continue
			}
			if g, ok := old.(Gradient); ok {
				next := target.(Gradient)
				if g.None || next.None || g.Direction != next.Direction {
					continue
				}
			}
			t = paintTrack{slot, old, target, now.Add(timing.Delay), timing}
		} else if !running {
			continue
		}
		elapsed := now.Sub(t.start)
		if elapsed >= t.timing.Duration {
			continue
		}
		next := t.start
		value := t.from
		if elapsed >= 0 {
			out.active |= 1 << i
			progress := float64(elapsed) / float64(t.timing.Duration)
			value = mixPaint(t.from, target, eased(t.timing.Easing, progress))
			next = now.Add(min(paintSampleInterval, t.timing.Duration-elapsed))
		} else if running && last.active.has(i) {
			// Keep the displayed sample in use while the retargeted track waits.
			out.active |= 1 << i
		}
		if wake.IsZero() || next.Before(wake) {
			wake = next
		}
		if len(out.tracks) == 0 {
			out.Style.values = maps.Clone(s.values)
		}
		out.Style.values[slot] = value
		out.tracks = append(out.tracks, t)
	}
	return out, wake
}

func mixPaint(a, b propertyValue, t float64) propertyValue {
	switch x := a.(type) {
	case lengthValue:
		y := b.(lengthValue)
		return lengthValue{px: float32((1-t)*float64(x.px) + t*float64(y.px))}
	case Gradient:
		y := b.(Gradient)
		return Gradient{Direction: y.Direction, From: mixColor(x.From, y.From, t), To: mixColor(x.To, y.To, t)}
	default:
		return paintRGBA(mixColor(a.(rgbaValue).nrgba(), b.(rgbaValue).nrgba(), t))
	}
}

// Interpolate premultiplied sRGB channels. Unpremultiply before handing
// colors back to the existing straight-alpha paint API.
func mixColor(a, b color.NRGBA, t float64) color.NRGBA {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	left, right := (1-t)*float64(a.A), t*float64(b.A)
	alpha := left + right
	if alpha < .5 {
		return color.NRGBA{}
	}
	channel := func(x, y uint8) uint8 { return uint8(math.Round((left*float64(x) + right*float64(y)) / alpha)) }
	return color.NRGBA{channel(a.R, b.R), channel(a.G, b.G), channel(a.B, b.B), uint8(math.Round(alpha))}
}

func eased(curve Easing, x float64) float64 {
	if x <= 0 || x >= 1 {
		return x
	}
	var x1, y1, x2, y2 float64
	switch curve {
	case "ease":
		x1, y1, x2, y2 = .25, .1, .25, 1
	case "ease-in":
		x1, y1, x2, y2 = .42, 0, 1, 1
	case "ease-out":
		x1, y1, x2, y2 = 0, 0, .58, 1
	case "ease-in-out":
		x1, y1, x2, y2 = .42, 0, .58, 1
	default:
		return x
	}
	// The CSS curves have monotone x. Invert x before evaluating y.
	cubic := func(t, a, b float64) float64 {
		u := 1 - t
		return 3*u*u*t*a + 3*u*t*t*b + t*t*t
	}
	lo, hi := 0.0, 1.0
	for range 24 {
		mid := (lo + hi) / 2
		if cubic(mid, x1, x2) < x {
			lo = mid
		} else {
			hi = mid
		}
	}
	return cubic((lo+hi)/2, y1, y2)
}
