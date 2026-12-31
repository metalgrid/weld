package css

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const maxTransitionTime = 60 * time.Second

// Easing is a canonical CSS timing keyword.
type Easing string

var supportedEasings = [...]Easing{"linear", "ease", "ease-in", "ease-out", "ease-in-out"}

// Transition describes the timing for one paint property.
type Transition struct {
	Duration, Delay time.Duration
	Easing          Easing
}

var transitionTargets = [...]string{
	"color", "background-color", "selection-color", "border-color", "shadow-color", "border-radius", "gradient",
}

// Transitions is a comparable set of property timings. Its zero value is an
// empty set, representing an explicit none when present in a style.
type Transitions struct {
	// Index by canonical property so equivalent lists compare equal regardless
	// of their order. A nonempty easing marks a present entry, even at 0ms.
	entries [len(transitionTargets)]Transition
}

func (Transitions) isPropertyValue() {}

// Lookup returns the timing for a canonical property name. A nil or empty set
// and an unlisted property return a zero Transition and false.
func (t *Transitions) Lookup(name string) (Transition, bool) {
	if t != nil {
		if i := slices.Index(transitionTargets[:], name); i >= 0 {
			entry := t.entries[i]
			return entry, entry.Easing != ""
		}
	}
	return Transition{}, false
}

// HasTransitions excludes both missing declarations and explicit none.
func (s Style) HasTransitions() bool {
	t, ok := s.values[transitionSlot].(Transitions)
	return ok && t != (Transitions{})
}

func (s Style) TransitionsColor() bool {
	_, ok := s.Transitions().Lookup("color")
	return ok
}

// Transitions returns a copy of the transition timings, or nil if undeclared.
// An explicit none returns a nonnil set with no entries.
func (s Style) Transitions() *Transitions {
	v, ok := s.values[transitionSlot].(Transitions)
	if !ok {
		return nil
	}
	return new(v)
}

func (v TokenRange) compileTransition() ([]assignment, error) {
	var transitions Transitions
	var fields [4]Token
	n, separated := 0, true
	// Parse the last item at EOF, just as a comma ends a non-final item.
	for i := range v.Len() + 1 {
		if i == v.Len() || v.Token(i).Kind == Comma {
			if i == v.Len() && transitions == (Transitions{}) && n == 1 &&
				fields[0].Kind == Ident && v.transitionText(fields[0]) == "none" {
				break
			}
			slot, entry, err := v.parseTransitionEntry(fields[:n])
			if err != nil {
				return nil, err
			}
			if transitions.entries[slot].Easing != "" {
				return nil, &Diagnostic{fields[0].Span, "duplicate transition property"}
			}
			transitions.entries[slot] = entry
			n, separated = 0, true
			continue
		}

		token := v.Token(i)
		if token.Kind == Whitespace || token.Kind == Comment {
			separated = true
			continue
		}
		if n == len(fields) {
			return nil, &Diagnostic{token.Span, "too many fields in transition entry"}
		}
		if !separated {
			return nil, &Diagnostic{token.Span, "expected a separator between transition fields"}
		}
		fields[n] = token
		n++
		separated = false
	}
	return []assignment{{transitionSlot, transitions}}, nil
}

func (v TokenRange) parseTransitionEntry(fields []Token) (int, Transition, error) {
	if len(fields) == 0 {
		return 0, Transition{}, &Diagnostic{v.Span(), "empty transition entry"}
	}
	name := fields[0]
	slot := slices.Index(transitionTargets[:], v.transitionText(name))
	if name.Kind != Ident || slot < 0 {
		return 0, Transition{}, &Diagnostic{name.Span, "unsupported transition property"}
	}
	if len(fields) < 2 {
		return 0, Transition{}, &Diagnostic{name.Span, "missing transition duration"}
	}
	duration, ok := v.transitionTime(fields[1])
	if !ok {
		return 0, Transition{}, &Diagnostic{fields[1].Span, "transition duration must be between 0ms and 60s"}
	}
	entry := Transition{Duration: duration, Easing: "ease"}
	fields = fields[2:]
	if len(fields) > 0 && fields[0].Kind == Ident {
		token := fields[0]
		curve := Easing(v.transitionText(token))
		if !slices.Contains(supportedEasings[:], curve) {
			return 0, Transition{}, &Diagnostic{token.Span, "unsupported transition easing"}
		}
		entry.Easing = curve
		fields = fields[1:]
	}
	if len(fields) > 0 {
		if len(fields) > 1 {
			return 0, Transition{}, &Diagnostic{fields[1].Span, "unexpected field after transition delay"}
		}
		entry.Delay, ok = v.transitionTime(fields[0])
		if !ok {
			return 0, Transition{}, &Diagnostic{fields[0].Span, "transition delay must be between 0ms and 60s"}
		}
	}
	return slot, entry, nil
}

func (v TokenRange) transitionText(token Token) string {
	return propertyLowerASCII(v.source[token.Span.Start:token.Span.End])
}

func (v TokenRange) transitionTime(token Token) (time.Duration, bool) {
	if token.Kind != Dimension {
		return 0, false
	}
	raw := v.transitionText(token)
	number, ok := strings.CutSuffix(raw, "ms")
	unit := time.Millisecond
	if !ok {
		number, ok = strings.CutSuffix(raw, "s")
		if !ok {
			return 0, false
		}
		unit = time.Second
	}
	parts := propertyDecimal.FindStringSubmatch(number)
	if parts == nil || (number[0] == '-' && strings.ContainsAny(parts[1], "123456789")) {
		return 0, false
	}
	n, err := strconv.ParseFloat(number, 64)
	if err != nil || n > float64(maxTransitionTime/unit) {
		return 0, false
	}
	// Round to the nearest nanosecond to keep equivalent ms and s spellings
	// comparable even when their floating-point products differ slightly.
	return time.Duration(math.Round(n * float64(unit))), true
}
