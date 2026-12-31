package css

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A propertySlot is a canonical longhand name, not necessarily the name that
// the stylesheet used. The cascade ranks assignments to the same slot together.
type propertySlot string

const (
	cursorSlot          propertySlot = "cursor"
	fontFamilySlot      propertySlot = "font-family"
	backgroundImageSlot propertySlot = "background-image"
	transitionSlot      propertySlot = "transition"
	animationSlot       propertySlot = "animation"
)

// affectsGeometry reports whether a change to the slot affects layout.
// A geometry change may also require repainting.
func (s propertySlot) affectsGeometry() bool {
	switch s {
	case "color", "background-color", "selection-color", "border-color", "border-radius", "gradient", "shadow-color", cursorSlot, backgroundImageSlot, transitionSlot, animationSlot:
		return false
	default:
		return true
	}
}

type assignment struct {
	slot  propertySlot
	value propertyValue
}

// Every property value is comparable, so the cascade can compare assignments
// without considering alternate spellings or retaining the source buffers.
type propertyValue interface{ isPropertyValue() }

type rgbaValue struct{ r, g, b, a uint8 } // Straight (not premultiplied) alpha.
type lengthValue struct {
	px   float32
	auto bool // Only the sizing slots accept auto; zero pixels is a separate value.
}
type factorValue float32
type keywordValue string

func (rgbaValue) isPropertyValue()    {}
func (lengthValue) isPropertyValue()  {}
func (factorValue) isPropertyValue()  {}
func (keywordValue) isPropertyValue() {}

type propertySyntax uint8

const (
	colorSyntax propertySyntax = iota
	lengthSyntax
	sizeSyntax
	factorSyntax
	alignItemsSyntax
	justifyContentSyntax
	gradientSyntax
	shadowSyntax
	cursorSyntax
	fontFamilySyntax
	backgroundImageSyntax
	transitionSyntax
	animationSyntax
)

// lookupProperty checks names without requiring a value or variable scope.
func lookupProperty(name string) (propertySlot, propertySyntax, [4]propertySlot) {
	slot := propertySlot(propertyLowerASCII(name))
	var syntax propertySyntax
	var sides [4]propertySlot
	switch slot {
	case "text-color", "color", "background-color", "selection-color", "border-color", "shadow-color":
		if slot == "text-color" {
			slot = "color"
		}
		syntax = colorSyntax
	case "gradient":
		syntax = gradientSyntax
	case "shadow":
		syntax = shadowSyntax
	case "padding":
		syntax = lengthSyntax
		sides = [4]propertySlot{"padding-top", "padding-right", "padding-bottom", "padding-left"}
	case "margin":
		syntax = lengthSyntax
		sides = [4]propertySlot{"margin-top", "margin-right", "margin-bottom", "margin-left"}
	case "item-gap", "gap", "indicator-size", "font-size", "border-radius", "border-width",
		"padding-top", "padding-right", "padding-bottom", "padding-left",
		"margin-top", "margin-right", "margin-bottom", "margin-left":
		if slot == "item-gap" {
			slot = "gap"
		}
		syntax = lengthSyntax
	case "width", "height", "min-width", "min-height", "max-width", "max-height":
		syntax = sizeSyntax
	case "flex-grow", "flex-shrink":
		syntax = factorSyntax
	case "align-items":
		syntax = alignItemsSyntax
	case "justify-content":
		syntax = justifyContentSyntax
	case cursorSlot:
		syntax = cursorSyntax
	case fontFamilySlot:
		syntax = fontFamilySyntax
	case backgroundImageSlot:
		syntax = backgroundImageSyntax
	case transitionSlot:
		syntax = transitionSyntax
	case animationSlot:
		syntax = animationSyntax
	default:
		return "", 0, sides
	}
	return slot, syntax, sides
}

// compileProperty interprets an already expanded declaration value. On error
// it returns no assignments. Unknown names point at the value range because
// this leaf does not receive a span for the name.
func compileProperty(name string, value TokenRange) ([]assignment, error) {
	slot, syntax, sides := lookupProperty(name)
	if slot == "" {
		return nil, &Diagnostic{value.Span(), fmt.Sprintf("unknown property %q", name)}
	}

	switch syntax {
	case gradientSyntax, shadowSyntax:
		return syntax.compileEffect(value)
	case backgroundImageSyntax:
		return compileBackgroundImage(value)
	case transitionSyntax:
		return value.compileTransition()
	case animationSyntax:
		return value.compileAnimation()
	}

	limit := 1
	if sides[0] != "" {
		limit = len(sides)
	}
	var values [4]propertyValue
	count, separated := 0, true
	for _, token := range value.tokens {
		if token.Kind == Whitespace || token.Kind == Comment {
			separated = true
			continue
		}
		if count == limit {
			return nil, &Diagnostic{token.Span, fmt.Sprintf("too many values for property %q", name)}
		}
		if !separated {
			return nil, &Diagnostic{token.Span, fmt.Sprintf("expected a separator between values for property %q", name)}
		}
		raw := value.source[token.Span.Start:token.Span.End]
		v := syntax.parse(token.Kind, raw)
		if v == nil {
			return nil, &Diagnostic{token.Span, fmt.Sprintf("invalid value for property %q", name)}
		}
		values[count] = v
		count++
		separated = false
	}
	if count == 0 {
		return nil, &Diagnostic{value.Span(), fmt.Sprintf("missing value for property %q", name)}
	}
	if limit == 1 {
		// Case folding may leave slot backed by the entire stylesheet.
		return []assignment{{propertySlot(strings.Clone(string(slot))), values[0]}}, nil
	}

	// CSS side order is top, right, bottom, left. Missing sides mirror the
	// opposite side, with a single value used for all four.
	if count < 2 {
		values[1] = values[0]
	}
	if count < 3 {
		values[2] = values[0]
	}
	if count < 4 {
		values[3] = values[1]
	}
	return []assignment{{sides[0], values[0]}, {sides[1], values[1]}, {sides[2], values[2]}, {sides[3], values[3]}}, nil
}

func (syntax propertySyntax) parse(kind Kind, raw string) propertyValue {
	switch syntax {
	case colorSyntax:
		if kind == Ident && propertyLowerASCII(raw) == "transparent" {
			return rgbaValue{}
		}
		if kind == Hash {
			if c, ok := parseHexPropertyColor(raw); ok {
				return c
			}
		}
	case sizeSyntax, lengthSyntax:
		if syntax == sizeSyntax && kind == Ident && propertyLowerASCII(raw) == "auto" {
			return lengthValue{auto: true}
		}
		if n, ok := parsePropertyLength(kind, raw, false); ok {
			return lengthValue{px: n}
		}
	case factorSyntax:
		if kind == Number {
			if n, ok := parsePropertyNumber(raw, false); ok {
				return factorValue(n)
			}
		}
	case alignItemsSyntax, justifyContentSyntax:
		if kind != Ident {
			return nil
		}
		switch propertyLowerASCII(raw) {
		case "start", "flex-start":
			return keywordValue("start")
		case "end", "flex-end":
			return keywordValue("end")
		case "center":
			return keywordValue("center")
		case "stretch":
			if syntax == alignItemsSyntax {
				return keywordValue("stretch")
			}
		case "space-between":
			if syntax == justifyContentSyntax {
				return keywordValue("space-between")
			}
		case "space-around":
			if syntax == justifyContentSyntax {
				return keywordValue("space-around")
			}
		case "space-evenly":
			if syntax == justifyContentSyntax {
				return keywordValue("space-evenly")
			}
		}
	case fontFamilySyntax:
		if name := parseResourceName(kind, raw); name != "" {
			return name
		}
	case cursorSyntax:
		if kind != Ident {
			return nil
		}
		switch keyword := propertyLowerASCII(raw); keyword {
		case "auto", "default", "pointer", "text", "ew-resize", "ns-resize", "grab", "grabbing", "not-allowed", "progress":
			// A lowercase token may still point into the source or expansion buffer.
			return keywordValue(strings.Clone(keyword))
		}
	}
	return nil
}

func parseHexPropertyColor(raw string) (rgbaValue, bool) {
	digits, ok := strings.CutPrefix(raw, "#")
	if !ok {
		return rgbaValue{}, false
	}
	n, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return rgbaValue{}, false
	}
	switch len(digits) {
	case 3:
		return rgbaValue{uint8(n>>8) * 17, uint8(n>>4&15) * 17, uint8(n&15) * 17, 255}, true
	case 4:
		return rgbaValue{uint8(n>>12) * 17, uint8(n>>8&15) * 17, uint8(n>>4&15) * 17, uint8(n&15) * 17}, true
	case 6:
		return rgbaValue{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, true
	case 8:
		return rgbaValue{uint8(n >> 24), uint8(n >> 16), uint8(n >> 8), uint8(n)}, true
	default:
		return rgbaValue{}, false
	}
}

func parsePropertyLength(kind Kind, raw string, signed bool) (float32, bool) {
	switch kind {
	case Number:
	case Dimension:
		var ok bool
		raw, ok = strings.CutSuffix(propertyLowerASCII(raw), "px")
		if !ok {
			return 0, false
		}
	default:
		return 0, false
	}
	return parsePropertyNumber(raw, signed)
}

// Checking CSS decimal syntax first prevents Go-only spellings (such as hex
// floats and digit separators) from slipping through a Dimension with a px suffix.
var propertyDecimal = regexp.MustCompile(`^([+-]?(?:[0-9]*\.)?[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

func parsePropertyNumber(raw string, signed bool) (float32, bool) {
	parts := propertyDecimal.FindStringSubmatch(raw)
	if parts == nil {
		return 0, false
	}
	// Reject negatives even if they would underflow to signed zero. An actual
	// signed zero, on the other hand, is equivalent to zero pixels or factor.
	if !signed && raw[0] == '-' && strings.ContainsAny(parts[1], "123456789") {
		return 0, false
	}
	// The eventual layout and paint values are float32. Reject overflow here,
	// rather than passing on a finite float64 that later converts to infinity.
	n, err := strconv.ParseFloat(raw, 32)
	if err != nil {
		return 0, false
	}
	if n == 0 {
		return 0, true
	}
	return float32(n), true
}

func propertyLowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}
