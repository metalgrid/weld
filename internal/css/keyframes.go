package css

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type keyframeRule struct {
	name  TokenRange
	stops []keyframeBlock
}

type keyframeBlock struct {
	position     TokenRange
	declarations []Declaration
}

func (p *parser) keyframeRule() (keyframeRule, error) {
	p.pos++
	p.skipTrivia()
	if p.kind() != Ident || strings.EqualFold(p.raw(), "none") {
		return keyframeRule{}, p.fail("expected a keyframes name other than none")
	}
	rule := keyframeRule{name: p.view(p.pos, p.pos+1)}
	p.pos++
	p.skipTrivia()
	if p.raw() != "{" {
		return keyframeRule{}, p.fail("expected '{' after keyframes name")
	}
	p.pos++
	for p.skipTrivia(); p.raw() != "}"; p.skipTrivia() {
		if err := p.countRule(); err != nil {
			return keyframeRule{}, err
		}
		if p.kind() != Ident && p.kind() != Percentage {
			return keyframeRule{}, p.fail("expected from, to or a keyframe percentage")
		}
		sp := p.view(p.pos, p.pos+1)
		p.pos++
		p.skipTrivia()
		if p.raw() != "{" {
			return keyframeRule{}, p.fail("expected '{' after keyframe position")
		}
		p.pos++
		declarations, _, err := p.declarationBlock()
		if err != nil {
			return keyframeRule{}, err
		}
		rule.stops = append(rule.stops, keyframeBlock{sp, declarations})
	}
	p.pos++
	return rule, nil
}

type sourcedKeyframes struct {
	source Source
	rule   keyframeRule
}

type paintMask uint8

func (m paintMask) has(index int) bool { return m&(1<<index) != 0 }

type keyframes struct {
	mask  paintMask
	stops []keyframeStop
}

type keyframeStop struct {
	percent float64
	paint   [len(transitionTargets)]propertyValue
}

func (r TokenRange) keyframePercent() (float64, bool) {
	if r.Token(0).Kind == Percentage {
		raw := r.Text()
		return keyframeNumber(raw[:len(raw)-1])
	}
	switch propertyLowerASCII(r.Text()) {
	case "from":
		return 0, true
	case "to":
		return 100, true
	default:
		return 0, false
	}
}

// keyframeNumber classifies endpoints using the exact decimal spelling before
// rounding the time for sampling. Work is bounded by the token length, not
// the magnitude of the exponent.
func keyframeNumber(raw string) (float64, bool) {
	mantissa, exponent := raw, ""
	if i := strings.IndexAny(raw, "eE"); i >= 0 {
		mantissa, exponent = raw[:i], raw[i+1:]
	}
	negative := strings.HasPrefix(mantissa, "-")
	whole, fraction, _ := strings.Cut(strings.TrimLeft(mantissa, "+-"), ".")
	digits := whole + fraction
	significant := strings.TrimLeft(digits, "0")
	if significant == "" {
		return 0, true
	}
	if negative {
		return 0, false
	}
	shift := 0
	if exponent != "" {
		// An exponent larger than the token cannot be canceled by the mantissa.
		limit := len(raw) + 3
		var err error
		shift, err = strconv.Atoi(exponent)
		if err != nil {
			shift = limit
			if strings.HasPrefix(exponent, "-") {
				shift = -limit
			}
		}
		shift = max(-limit, min(limit, shift))
	}
	decimalPoint := len(whole) - (len(digits) - len(significant)) + shift
	if decimalPoint >= 3 {
		return 100, decimalPoint == 3 && strings.TrimRight(significant, "0") == "1"
	}
	// Normalize before conversion so a long mantissa and compensating
	// exponent do not depend on ParseFloat's internal exponent limits.
	normalized := significant[:1] + "." + significant[1:] + "e" + strconv.Itoa(decimalPoint-1)
	n, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return 0, false
	}
	// Interior positions may round to an endpoint but must not supply it.
	return max(math.SmallestNonzeroFloat64, min(math.Nextafter(100, 0), n)), true
}

// Compile all definitions, including shadowed and unused definitions. A
// definition has only the palette's root variable scope, never a target's.
func (c *cascadeCompiler) compileKeyframes(root variableScope, shared map[string]*keyframes) error {
	if len(c.rawKeyframes) != 0 {
		c.keyframes = make(map[string]*keyframes, len(c.rawKeyframes))
	}
	for _, definition := range c.rawKeyframes {
		frames, err := c.compileKeyframeRule(definition, root)
		if err != nil {
			return err
		}
		c.keyframes[definition.rule.name.Text()] = frames
	}
	if shared != nil {
		// Use one identity for semantically equal definitions across palettes.
		// Comparing at load time avoids rescanning stops for every retained
		// host that uses the animation during a palette switch.
		for name, frames := range c.keyframes {
			if other := shared[name]; other != nil && other.mask == frames.mask && slices.Equal(other.stops, frames.stops) {
				c.keyframes[name] = other
			} else {
				shared[name] = frames
			}
		}
	}
	for _, pending := range c.animationRefs {
		if err := c.linkAnimation(pending.assignment, pending.source, pending.span); err != nil {
			return err
		}
	}
	return nil
}

func (c *cascadeCompiler) compileKeyframeRule(definition sourcedKeyframes, root variableScope) (*keyframes, error) {
	source, rule := definition.source, definition.rule
	out := &keyframes{stops: make([]keyframeStop, 0, len(rule.stops))}
	seen := make(map[float64]struct{}, len(rule.stops))
	for _, block := range rule.stops {
		pos := block.position.Span()
		if err := c.charge(1+len(transitionTargets)+len(block.declarations), source, pos); err != nil {
			return nil, err
		}
		percent, ok := block.position.keyframePercent()
		if !ok {
			return nil, source.diagnostic(pos, "keyframe position must be from, to or a percentage between 0% and 100%")
		}
		if _, ok := seen[percent]; ok {
			return nil, source.diagnostic(pos, "duplicate keyframe position")
		}
		seen[percent] = struct{}{}
		stop := keyframeStop{percent: percent}
		var mask paintMask
		for _, d := range block.declarations {
			name := d.Name().Text()
			slot, _, _ := lookupProperty(name)
			index := slices.Index(transitionTargets[:], string(slot))
			if index < 0 {
				return nil, source.diagnostic(d.Name().Span(), fmt.Sprintf("unsupported keyframe property %q", name))
			}
			value := d.Value()
			dynamic, err := c.validateReferences(source, value)
			if err != nil {
				return nil, err
			}
			var original *Span
			if dynamic {
				value, err = expandVariables(value, root.values, &c.expansion)
				if err != nil {
					return nil, source.locate(err, nil)
				}
				original = new(d.Value().Span())
			}
			assignments, err := compileProperty(name, value)
			if err != nil {
				return nil, source.locate(err, original)
			}
			paint := assignments[0].value
			// Enforce the renderer's radius bound before any sample can publish it.
			if slot == "border-radius" && paint.(lengthValue).px > 64 {
				return nil, source.diagnostic(d.Value().Span(), "invalid border radius: must be between 0 and 64px")
			}
			mask |= 1 << index
			stop.paint[index] = paint
		}
		if mask == 0 || len(out.stops) != 0 && mask != out.mask {
			return nil, source.diagnostic(pos, "every keyframe stop must declare the same nonempty set of paint properties")
		}
		out.mask = mask
		out.stops = append(out.stops, stop)
	}
	if _, ok := seen[0]; !ok {
		return nil, source.diagnostic(rule.name.Span(), "keyframes require both 0% and 100% endpoints")
	}
	if _, ok := seen[100]; !ok {
		return nil, source.diagnostic(rule.name.Span(), "keyframes require both 0% and 100% endpoints")
	}
	slices.SortFunc(out.stops, func(a, b keyframeStop) int { return cmp.Compare(a.percent, b.percent) })
	return out, nil
}
