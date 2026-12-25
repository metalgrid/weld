package css

import (
	"fmt"
	"image/color"
)

// GradientDirection identifies the end edge of a two-stop gradient.
type GradientDirection uint8

const (
	GradientToBottom GradientDirection = iota
	GradientToRight
)

// Gradient is a compiled two-stop gradient, or an explicit none.
type Gradient struct {
	Direction GradientDirection
	From, To  color.NRGBA
	None      bool
}

// Shadow is compiled pixel geometry, or an explicit none. Its color is ranked
// separately in the shadow-color slot so a color change does not affect layout.
type Shadow struct {
	X, Y, Blur, Spread float32
	None               bool
}

func (Gradient) isPropertyValue() {}
func (Shadow) isPropertyValue()   {}

func (syntax propertySyntax) compileEffect(value TokenRange) ([]assignment, error) {
	slot := propertySlot("gradient")
	if syntax == shadowSyntax {
		slot = "shadow"
	}

	// The longest grammar has eight significant tokens. Preserve trivia
	// boundaries: adjacent tokens must not become one lexeme after expansion.
	var tokens [8]Token
	count, separated := 0, true
	for _, token := range value.tokens {
		if token.Kind == Whitespace || token.Kind == Comment {
			separated = true
			continue
		}
		if count == len(tokens) {
			return nil, &Diagnostic{token.Span, fmt.Sprintf("too many values for property %q", slot)}
		}
		// Shadows separate every field; gradients separate the two direction words.
		if !separated && (syntax == shadowSyntax || count == 2) {
			return nil, &Diagnostic{token.Span, fmt.Sprintf("expected a separator between values for property %q", slot)}
		}
		tokens[count] = token
		count++
		separated = false
	}
	raw := func(t Token) string { return value.source[t.Span.Start:t.Span.End] }
	invalid := func(span Span) error {
		return &Diagnostic{span, fmt.Sprintf("invalid value for property %q", slot)}
	}
	if count == 1 && tokens[0].Kind == Ident && propertyLowerASCII(raw(tokens[0])) == "none" {
		if syntax == shadowSyntax {
			return []assignment{{slot, Shadow{None: true}}}, nil
		}
		return []assignment{{slot, Gradient{None: true}}}, nil
	}

	if syntax == shadowSyntax {
		if count != 5 {
			return nil, invalid(value.Span())
		}
		// Match the offset, blur and spread limits in ui.Shadow.Validate.
		var px [4]float32
		for i, token := range tokens[:4] {
			signed := i < 2
			n, ok := parsePropertyLength(token.Kind, raw(token), signed)
			if !ok || (signed && (n < -128 || n > 128)) || (!signed && n > 64) {
				return nil, invalid(token.Span)
			}
			px[i] = n
		}
		ink, ok := colorSyntax.parse(tokens[4].Kind, raw(tokens[4])).(rgbaValue)
		if !ok {
			return nil, invalid(tokens[4].Span)
		}
		return []assignment{{slot, Shadow{X: px[0], Y: px[1], Blur: px[2], Spread: px[3]}}, {"shadow-color", ink}}, nil
	}

	if count != len(tokens) || tokens[0].Kind != Function || propertyLowerASCII(raw(tokens[0])) != "linear-gradient(" ||
		tokens[1].Kind != Ident || propertyLowerASCII(raw(tokens[1])) != "to" || tokens[2].Kind != Ident ||
		tokens[3].Kind != Comma || tokens[5].Kind != Comma || tokens[7].Kind != Close || raw(tokens[7]) != ")" {
		return nil, invalid(value.Span())
	}
	var gradient Gradient
	switch propertyLowerASCII(raw(tokens[2])) {
	case "bottom":
		gradient.Direction = GradientToBottom
	case "right":
		gradient.Direction = GradientToRight
	default:
		return nil, invalid(tokens[2].Span)
	}
	for i, stop := range [...]*color.NRGBA{&gradient.From, &gradient.To} {
		token := tokens[4+2*i]
		ink, ok := colorSyntax.parse(token.Kind, raw(token)).(rgbaValue)
		if !ok {
			return nil, invalid(token.Span)
		}
		*stop = ink.nrgba()
	}
	return []assignment{{slot, gradient}}, nil
}

// Gradient returns the compiled gradient. An absent slot returns false; an
// explicit none returns true with None set.
func (s Style) Gradient() (Gradient, bool) {
	v, ok := s.values["gradient"].(Gradient)
	return v, ok
}

// Shadow returns the compiled shadow geometry. An absent slot returns false;
// an explicit none returns true with None set.
func (s Style) Shadow() (Shadow, bool) {
	v, ok := s.values["shadow"].(Shadow)
	return v, ok
}
