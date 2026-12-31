package css

import (
	"strings"
	"unicode/utf8"
)

const maxResourceNameBytes = 4096

// A resource name is an opaque registry key, never a path. Only an explicit
// background-image: none produces the empty value.
type resourceNameValue string

func (resourceNameValue) isPropertyValue() {}

func parseResourceName(kind Kind, raw string) resourceNameValue {
	if kind != String {
		return ""
	}
	// The lexer already checked the quotes. Do not decode escapes or fold
	// case: the bytes inside the quotes are the lookup key.
	name := raw[1 : len(raw)-1]
	if len(name) > maxResourceNameBytes || !utf8.ValidString(name) ||
		strings.ContainsAny(name, "/\\:\x00") || strings.TrimSpace(name) == "" {
		return ""
	}
	return resourceNameValue(strings.Clone(name))
}

func compileBackgroundImage(value TokenRange) ([]assignment, error) {
	// Match tokens rather than re-lexing the expanded text: adjacent tokens
	// from var() need not spell a single genuine function token.
	var tokens [3]Token
	count := 0
	for _, token := range value.tokens {
		if token.Kind == Whitespace || token.Kind == Comment {
			continue
		}
		if count == len(tokens) {
			return nil, &Diagnostic{token.Span, "too many values for property \"background-image\""}
		}
		tokens[count] = token
		count++
	}
	raw := func(t Token) string { return value.source[t.Span.Start:t.Span.End] }
	if count == 1 && tokens[0].Kind == Ident && raw(tokens[0]) == "none" {
		return []assignment{{backgroundImageSlot, resourceNameValue("")}}, nil
	}
	if count != len(tokens) || tokens[0].Kind != Function || raw(tokens[0]) != "skin(" ||
		tokens[2].Kind != Close || raw(tokens[2]) != ")" {
		return nil, &Diagnostic{value.Span(), "invalid value for property \"background-image\": expected skin() or none"}
	}
	name := parseResourceName(tokens[1].Kind, raw(tokens[1]))
	if name == "" {
		return nil, &Diagnostic{tokens[1].Span, "invalid skin name for property \"background-image\""}
	}
	return []assignment{{backgroundImageSlot, name}}, nil
}
