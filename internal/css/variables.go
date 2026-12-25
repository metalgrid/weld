package css

import (
	"fmt"
	"strings"
)

const (
	maxVariableDepth         = 32
	maxExpandedBytes         = 1 << 20
	maxVariableSubstitutions = 65536
	maxVariableScanBytes     = 8 << 20
)

// expansionBudget is zero-ready. Share it across all expansions in one compile
// transaction, and abandon that transaction on the first error.
type expansionBudget struct {
	bytes         int
	substitutions int
	scannedBytes  int
}

// expandVariables resolves a parsed value against its already-cascaded scope.
// A fallback is used only when its name is absent; errors in a selected value
// are not hidden by a fallback. Unselected fallbacks are not evaluated.
// Unchanged values retain their original spans. Changed values have synthetic
// spans, and Text is not safe to re-lex: adjacent tokens can spell a different
// token when concatenated. Any error is located in the original input value.
func expandVariables(input TokenRange, scope map[string]TokenRange, budget *expansionBudget) (TokenRange, error) {
	if budget == nil {
		return TokenRange{}, &Diagnostic{input.Span(), "variable expansion requires a transaction budget"}
	}
	e := variableExpander{scope: scope, budget: budget, active: make(map[string]bool)}
	changed, err := e.expand(input, 0)
	if err != nil {
		return TokenRange{}, err
	}
	if !changed {
		return input, nil
	}
	return TokenRange{e.source.String(), e.tokens}, nil
}

type variableExpander struct {
	scope  map[string]TokenRange
	budget *expansionBudget
	active map[string]bool
	source strings.Builder
	tokens []Token
}

func (e *variableExpander) expand(input TokenRange, depth int) (bool, *Diagnostic) {
	// The main loop and the disjoint reference lookaheads each scan at most
	// the bytes in this range. Charge again on revisits, even when a value
	// emits almost nothing (for example, because of an unused huge fallback).
	span := input.Span()
	size := span.End - span.Start
	if size > maxVariableScanBytes-e.budget.scannedBytes {
		return false, &Diagnostic{span, "variable expansion scan limit exceeded"}
	}
	e.budget.scannedBytes += size

	start := 0
	for i := 0; i < input.Len(); {
		token := input.Token(i)
		if token.Kind != Function || !strings.EqualFold(input.source[token.Span.Start:token.Span.End], "var(") {
			i++
			continue
		}
		ref, err := parseVariableReference(input, i)
		if err != nil {
			return false, err
		}
		if err := e.emit(TokenRange{input.source, input.tokens[start:i]}); err != nil {
			return false, err
		}
		if err := e.resolve(ref, depth); err != nil {
			return false, err
		}
		start, i = ref.end, ref.end
	}
	if start == 0 && depth == 0 {
		return false, nil
	}
	return start != 0, e.emit(TokenRange{input.source, input.tokens[start:]})
}

func (e *variableExpander) resolve(ref variableReference, depth int) *Diagnostic {
	if depth == maxVariableDepth {
		return &Diagnostic{ref.span, "variable expansion depth limit exceeded"}
	}
	if e.budget.substitutions == maxVariableSubstitutions {
		return &Diagnostic{ref.span, "variable substitution limit exceeded"}
	}
	e.budget.substitutions++

	value, found := e.scope[ref.name]
	if !found {
		if !ref.hasFallback {
			return &Diagnostic{ref.span, fmt.Sprintf("undefined variable %q", ref.name)}
		}
		_, err := e.expand(ref.fallback, depth+1)
		return err
	}
	if e.active[ref.name] {
		return &Diagnostic{ref.span, fmt.Sprintf("variable cycle involving %q", ref.name)}
	}
	e.active[ref.name] = true
	_, err := e.expand(value, depth+1)
	delete(e.active, ref.name)
	if err != nil {
		// The definition may come from a different source. Report its failure
		// at the reference in the caller's source rather than using its offsets.
		err.Span = ref.span
	}
	return err
}

func (e *variableExpander) emit(input TokenRange) *Diagnostic {
	span := input.Span()
	size := span.End - span.Start
	if size > maxExpandedBytes-e.budget.bytes {
		return &Diagnostic{span, "expanded variable byte limit exceeded"}
	}
	e.budget.bytes += size
	offset := e.source.Len() - span.Start
	e.source.WriteString(input.source[span.Start:span.End])
	for _, token := range input.tokens {
		token.Span.Start += offset
		token.Span.End += offset
		e.tokens = append(e.tokens, token)
	}
	return nil
}

type variableReference struct {
	name        string
	span        Span
	end         int
	fallback    TokenRange
	hasFallback bool
}

func parseVariableReference(input TokenRange, start int) (variableReference, *Diagnostic) {
	span := input.Token(start).Span
	name, comma, depth := "", -1, 0
	validName := true
	for i := start + 1; i < input.Len(); i++ {
		token := input.Token(i)
		raw := input.source[token.Span.Start:token.Span.End]
		if depth == 0 {
			if token.Kind == Close {
				span.End = token.Span.End
				if raw != ")" || !validName || len(name) <= 2 {
					return variableReference{}, &Diagnostic{span, "malformed var() arguments; expected a custom property name and optional fallback"}
				}
				ref := variableReference{name: name, span: span, end: i + 1, hasFallback: comma >= 0}
				if ref.hasFallback {
					ref.fallback = TokenRange{input.source, input.tokens[comma+1 : i]}
				}
				return ref, nil
			}
			if comma < 0 {
				switch token.Kind {
				case Whitespace, Comment:
				case Comma:
					comma = i
				case CustomProperty:
					validName = validName && name == "" && !strings.Contains(raw, `\`)
					name = raw
				default:
					validName = false
				}
			}
		}
		switch token.Kind {
		case Function, Open:
			depth++
		case Close:
			depth--
		}
	}
	span.End = input.Span().End
	return variableReference{}, &Diagnostic{span, "unterminated var() reference"}
}
