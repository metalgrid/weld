package css

import "strings"

// rejectUnsupported checks token spellings that Lex does not reject on its
// own. Significant neighbors can be separated by any amount of trivia; this
// pass never treats a quoted or commented spelling as syntax.
func (p *parser) rejectUnsupported() error {
	var previous Token
	var previousRaw string
	for _, token := range p.input.tokens {
		raw := p.input.source[token.Span.Start:token.Span.End]
		switch token.Kind {
		case Whitespace, Comment:
			continue
		case Ident, CustomProperty, Function:
			// The lexer does not decode every escaped spelling of a URL function.
			if strings.Contains(raw, `\`) {
				return p.diagnostic(token.Span, "escapes in names and functions are not supported")
			}
		}
		switch {
		case token.Kind == Ident && previousRaw == "!" && strings.EqualFold(raw, "important"):
			return p.diagnostic(Span{previous.Span.Start, token.Span.End}, "!important is not supported")
		case token.Kind == Function && strings.EqualFold(raw, "url("):
			return p.diagnostic(token.Span, "URL functions are not supported")
		case raw == "(" && previous.Kind == Ident && strings.EqualFold(previousRaw, "url"):
			return p.diagnostic(Span{previous.Span.Start, token.Span.End}, "URL functions are not supported")
		case raw == "@":
			return p.diagnostic(token.Span, "at-rules are not supported")
		}
		previous, previousRaw = token, raw
	}
	return nil
}
