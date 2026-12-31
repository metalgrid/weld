// Package css adapts a CSS lexer for Weld's bounded stylesheet syntax. It does
// not interpret selectors, property values, or variable references.
package css

import (
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/tdewolff/parse/v2"
	lexer "github.com/tdewolff/parse/v2/css"
)

const (
	// MaxSourceBytes bounds both the lexer input and the number of tokens.
	MaxSourceBytes = 256 * 1024
	// MaxNesting counts open braces, brackets, parentheses, and functions together.
	MaxNesting = 32
)

// Span is a half-open range of byte offsets into the original source.
type Span struct {
	Start int
	End   int
}

// Kind is a token category used by the adapter. The raw spelling, including
// escapes and case, is always available from the token's span.
type Kind uint8

const (
	Other Kind = iota
	Ident
	CustomProperty
	Function // Includes the opening parenthesis.
	String
	Hash
	Number
	Dimension
	Percentage
	Whitespace
	Comment
	Colon
	Semicolon
	Comma
	Open  // A standalone opening delimiter.
	Close // A closing delimiter, including a function's closing parenthesis.
	atKeyframes
)

// Token identifies one lexeme in the original source.
type Token struct {
	Kind Kind
	Span Span
}

// Document retains the source and all tokens, including whitespace and comments.
// Tokens partition Source in order, without gaps or overlaps.
type Document struct {
	Source string
	Tokens []Token
}

// Diagnostic describes the first error detected by Lex. Its span may be empty,
// for example when a closing delimiter is missing at EOF.
type Diagnostic struct {
	Span    Span
	Message string
}

func (d *Diagnostic) Error() string {
	return fmt.Sprintf("css: bytes %d:%d: %s", d.Span.Start, d.Span.End, d.Message)
}

// Lex tokenizes source without normalization, returning no document on error.
// It rejects malformed lexical input, unbalanced delimiters, at-rules, HTML
// comment markers, opaque URL tokens, and hex escapes terminated by CRLF.
// Weld's selector and value validation must still run before applying styles.
func Lex(source string) (Document, error) {
	if len(source) > MaxSourceBytes {
		return Document{}, &Diagnostic{Span{MaxSourceBytes, len(source)}, "source byte limit exceeded"}
	}
	for offset, r := range source {
		switch r {
		case 0:
			return Document{}, &Diagnostic{Span{offset, offset + 1}, "NUL byte is not allowed"}
		case utf8.RuneError:
			if _, size := utf8.DecodeRuneInString(source[offset:]); size == 1 {
				return Document{}, &Diagnostic{Span{offset, offset + 1}, "invalid UTF-8"}
			}
		}
	}

	input := parse.NewInputString(source)
	l := lexer.NewLexer(input)
	doc := Document{Source: source}
	var closers [MaxNesting]byte
	depth := 0
	for start := 0; ; {
		tt, raw := l.Next()
		end := input.Offset()
		span := Span{start, end}
		if tt == lexer.ErrorToken {
			if start != len(source) || end != start || !errors.Is(l.Err(), io.EOF) {
				return Document{}, &Diagnostic{Span{start, start}, "lexer stopped before the end of source"}
			}
			if depth != 0 {
				return Document{}, &Diagnostic{span, fmt.Sprintf("unexpected EOF; expected %q", closers[depth-1])}
			}
			return doc, nil
		}
		if end <= start || end > len(source) || string(raw) != source[start:end] {
			return Document{}, &Diagnostic{Span{start, start}, "lexer did not preserve source bytes"}
		}
		if tt != lexer.CommentToken {
			if escape, ok := crlfHexEscape(source, span); ok {
				return Document{}, &Diagnostic{escape, "CRLF after a hex escape is not supported"}
			}
		}
		text := source[start:end]
		kind := tokenKind(tt)
		switch tt {
		case lexer.BadStringToken:
			return Document{}, &Diagnostic{span, "unescaped newline in string"}
		case lexer.StringToken:
			// The upstream lexer also returns StringToken for strings cut off by EOF.
			if !closedString(text) {
				return Document{}, &Diagnostic{span, "unterminated string at EOF"}
			}
		case lexer.CommentToken:
			// An unterminated comment also gets a regular token from the lexer.
			if len(text) < 4 || text[len(text)-2:] != "*/" {
				return Document{}, &Diagnostic{span, "unterminated comment at EOF"}
			}
		case lexer.BadURLToken:
			return Document{}, &Diagnostic{span, "malformed URL token"}
		case lexer.URLToken:
			return Document{}, &Diagnostic{span, "URL tokens are not supported"}
		case lexer.AtKeywordToken:
			if propertyLowerASCII(text) != "@keyframes" {
				return Document{}, &Diagnostic{span, "unsupported rule syntax"}
			}
			kind = atKeyframes
		case lexer.CDOToken, lexer.CDCToken:
			return Document{}, &Diagnostic{span, "unsupported rule syntax"}
		case lexer.DelimToken:
			if text == `\` {
				return Document{}, &Diagnostic{span, "invalid escape"}
			}
		}
		switch kind {
		case Open, Function:
			if depth == MaxNesting {
				return Document{}, &Diagnostic{span, "nesting limit exceeded"}
			}
			switch text[len(text)-1] {
			case '(':
				closers[depth] = ')'
			case '[':
				closers[depth] = ']'
			case '{':
				closers[depth] = '}'
			}
			depth++
		case Close:
			if depth == 0 || text[0] != closers[depth-1] {
				return Document{}, &Diagnostic{span, "unexpected closing delimiter"}
			}
			depth--
		}
		doc.Tokens = append(doc.Tokens, Token{kind, span})
		start = end
	}
}

// The pinned lexer consumes only CR as hex escape whitespace. The LF then
// ends a bad string token or begins a whitespace token after a name.
func crlfHexEscape(source string, span Span) (Span, bool) {
	cr := span.End - 1
	if source[cr] == '\n' {
		cr--
	}
	if cr < span.Start || cr+1 >= len(source) || source[cr:cr+2] != "\r\n" {
		return Span{}, false
	}

	digits := cr
	for digits > span.Start && cr-digits < 6 {
		c := source[digits-1]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f') {
			break
		}
		digits--
	}
	if digits == cr {
		return Span{}, false
	}

	// Only the last backslash in an odd-length run can start an escape.
	slashes := digits
	for slashes > span.Start && source[slashes-1] == '\\' {
		slashes--
	}
	if (digits-slashes)%2 == 0 {
		return Span{}, false
	}
	return Span{digits - 1, cr + 2}, true
}

func closedString(text string) bool {
	if len(text) < 2 || text[0] != text[len(text)-1] {
		return false
	}
	// An odd run of backslashes before the last quote escapes that quote.
	beforeQuote := len(text) - 2
	for beforeQuote > 0 && text[beforeQuote] == '\\' {
		beforeQuote--
	}
	return (len(text)-2-beforeQuote)%2 == 0
}

func tokenKind(tt lexer.TokenType) Kind {
	switch tt {
	case lexer.IdentToken:
		return Ident
	case lexer.CustomPropertyNameToken:
		return CustomProperty
	case lexer.FunctionToken:
		return Function
	case lexer.StringToken:
		return String
	case lexer.HashToken:
		return Hash
	case lexer.NumberToken:
		return Number
	case lexer.DimensionToken:
		return Dimension
	case lexer.PercentageToken:
		return Percentage
	case lexer.WhitespaceToken:
		return Whitespace
	case lexer.CommentToken:
		return Comment
	case lexer.ColonToken:
		return Colon
	case lexer.SemicolonToken:
		return Semicolon
	case lexer.CommaToken:
		return Comma
	case lexer.LeftBraceToken, lexer.LeftBracketToken, lexer.LeftParenthesisToken:
		return Open
	case lexer.RightBraceToken, lexer.RightBracketToken, lexer.RightParenthesisToken:
		return Close
	default:
		return Other
	}
}
