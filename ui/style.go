package ui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/metalgrid/weld/internal/css"
)

// StyleMetadata describes the type and classes available to style selectors.
type StyleMetadata struct {
	Type    string
	Classes []string
}

// StyleMetadataProvider optionally exposes selector metadata for an element.
type StyleMetadataProvider interface {
	StyleMetadata() StyleMetadata
}

// InlineStyleProvider optionally exposes inline declarations for an element.
type InlineStyleProvider interface {
	InlineStyle() string
}

// StyleDeclarations contains declaration values keyed by CSS property name.
type StyleDeclarations map[string]string

type declarationOccurrence struct {
	property string
	value    string
}

// StyleSheet is a parsed bounded stylesheet.
type StyleSheet struct {
	cascade     css.RawCascade
	occurrences [][]declarationOccurrence
}

// ParseStyleSheet parses selectors and declaration blocks without interpreting values.
func ParseStyleSheet(source string) (*StyleSheet, error) {
	sheet := &StyleSheet{}
	var errs []error
	for position := 0; position < len(source); {
		for position < len(source) && isStyleSpace(source[position]) {
			position++
		}
		if position == len(source) {
			break
		}
		if source[position] == '}' {
			errs = append(errs, fmt.Errorf("style: unexpected closing brace"))
			position++
			continue
		}
		openOffset := strings.IndexByte(source[position:], '{')
		if openOffset < 0 {
			errs = append(errs, fmt.Errorf("style: missing declaration block"))
			break
		}
		open := position + openOffset
		closeOffset := strings.IndexByte(source[open+1:], '}')
		if closeOffset < 0 {
			errs = append(errs, fmt.Errorf("style: unterminated declaration block"))
			break
		}
		close := open + 1 + closeOffset
		selectors, selectorErr := parseSelectorList(source[position:open])
		declarations, occurrences, declarationErr := parseDeclarations(source[open+1 : close])
		if selectorErr != nil {
			errs = append(errs, selectorErr)
		}
		if declarationErr != nil {
			errs = append(errs, declarationErr)
		}
		if selectorErr == nil && declarationErr == nil {
			sheet.cascade = append(sheet.cascade, css.RawRule{Selectors: selectors, Declarations: declarations})
			sheet.occurrences = append(sheet.occurrences, occurrences)
		}
		position = close + 1
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return sheet, nil
}

// Validate checks every stylesheet declaration occurrence with validate.
func (s *StyleSheet) Validate(validate func(property, value string) error) error {
	if s == nil {
		return nil
	}
	var errs []error
	for _, occurrences := range s.occurrences {
		if err := validateDeclarationOccurrences(occurrences, validate); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// ValidateInlineStyle checks every inline declaration occurrence with validate.
func ValidateInlineStyle(source string, validate func(property, value string) error) error {
	_, occurrences, err := parseDeclarations(source)
	if err != nil {
		return err
	}
	return validateDeclarationOccurrences(occurrences, validate)
}

func validateDeclarationOccurrences(occurrences []declarationOccurrence, validate func(property, value string) error) error {
	var errs []error
	for _, occurrence := range occurrences {
		if err := validate(occurrence.property, occurrence.value); err != nil {
			errs = append(errs, fmt.Errorf("style: %s: %w", occurrence.property, err))
		}
	}
	return errors.Join(errs...)
}

// Resolve applies defaults, matching stylesheet rules, and inline declarations in cascade order.
func (s *StyleSheet) Resolve(element Element, defaults StyleDeclarations, inline string) (StyleDeclarations, error) {
	result := maps.Clone(defaults)
	if result == nil {
		result = make(StyleDeclarations)
	}
	if s != nil && element != nil {
		metadata := styleMetadataFor(element)
		state := StateMetadata{}
		if provider, ok := element.(StateMetadataProvider); ok {
			state = provider.StateMetadata()
		}
		s.cascade.Apply(result, css.Subject{
			Type: metadata.Type, Classes: metadata.Classes,
			Hover: state.Hover, Focus: state.Focus, Active: state.Active, Disabled: state.Disabled,
		}, func() string { return string(element.ID()) })
	}
	inlineDeclarations, _, err := parseDeclarations(inline)
	if err != nil {
		return nil, fmt.Errorf("style: inline declarations: %w", err)
	}
	maps.Copy(result, inlineDeclarations)
	return result, nil
}

func styleMetadataFor(element Element) StyleMetadata {
	if provider, ok := element.(StyleMetadataProvider); ok {
		return provider.StyleMetadata()
	}
	return StyleMetadata{}
}

func parseSelectorList(source string) ([]css.RawSelector, error) {
	var selectors []css.RawSelector
	var errs []error
	for text := range strings.SplitSeq(source, ",") {
		parsed, err := parseSelector(text)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		selectors = append(selectors, parsed)
	}
	if len(selectors) == 0 && len(errs) == 0 {
		errs = append(errs, errors.New("style: empty selector"))
	}
	return selectors, errors.Join(errs...)
}

func parseSelector(source string) (css.RawSelector, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return css.RawSelector{}, errors.New("style: empty selector")
	}
	var result css.RawSelector
	position := 0
	if source[0] != '#' && source[0] != '.' && source[0] != ':' {
		end := styleIdentifierEnd(source, 0)
		if end == 0 {
			return css.RawSelector{}, fmt.Errorf("style: invalid selector %q", source)
		}
		result.SetType(source[:end])
		position = end
	}
	for position < len(source) {
		kind := source[position]
		position++
		end := styleIdentifierEnd(source, position)
		if end == position {
			return css.RawSelector{}, fmt.Errorf("style: invalid selector %q", source)
		}
		name := source[position:end]
		position = end
		switch kind {
		case '#':
			if !result.SetID(name) {
				return css.RawSelector{}, fmt.Errorf("style: multiple IDs in selector %q", source)
			}
		case '.':
			result.AddClass(name)
		case ':':
			if !result.AddState(name) {
				return css.RawSelector{}, fmt.Errorf("style: unsupported pseudo-class %q", name)
			}
		default:
			return css.RawSelector{}, fmt.Errorf("style: unsupported selector %q", source)
		}
	}
	return result, nil
}

func styleIdentifierEnd(source string, start int) int {
	position := start
	for position < len(source) && isStyleIdentifier(source[position]) {
		position++
	}
	return position
}

func isStyleIdentifier(value byte) bool {
	return value == '-' || value == '_' || value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9'
}

func isStyleSpace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r'
}

func parseDeclarations(source string) (StyleDeclarations, []declarationOccurrence, error) {
	declarations := make(StyleDeclarations)
	var occurrences []declarationOccurrence
	var errs []error
	for declaration := range strings.SplitSeq(source, ";") {
		declaration = strings.TrimSpace(declaration)
		if declaration == "" {
			continue
		}
		property, value, ok := strings.Cut(declaration, ":")
		property = strings.ToLower(strings.TrimSpace(property))
		value = strings.TrimSpace(value)
		if !ok || property == "" || value == "" {
			errs = append(errs, fmt.Errorf("style: malformed declaration %q", declaration))
			continue
		}
		if !isStyleIdentifierString(property) {
			errs = append(errs, fmt.Errorf("style: invalid property %q", property))
			continue
		}
		occurrences = append(occurrences, declarationOccurrence{property: property, value: value})
		addStyleDeclaration(declarations, property, value)
	}
	return declarations, occurrences, errors.Join(errs...)
}

func addStyleDeclaration(declarations StyleDeclarations, property, value string) {
	switch property {
	case "color":
		property = "text-color"
	case "font-family":
		property = "font-path"
	case "background":
		declarations["background-path"] = value
		return
	case "margin", "background-slice":
		if expanded, ok := expandStyleEdges(property, value); ok {
			maps.Copy(declarations, expanded)
			return
		}
	}
	declarations[property] = value
}

func expandStyleEdges(property, value string) (StyleDeclarations, bool) {
	fields := slices.Collect(strings.FieldsSeq(value))
	if len(fields) < 1 || len(fields) > 4 {
		return nil, false
	}
	var top, right, bottom, left string
	switch len(fields) {
	case 1:
		top, right, bottom, left = fields[0], fields[0], fields[0], fields[0]
	case 2:
		top, right, bottom, left = fields[0], fields[1], fields[0], fields[1]
	case 3:
		top, right, bottom, left = fields[0], fields[1], fields[2], fields[1]
	case 4:
		top, right, bottom, left = fields[0], fields[1], fields[2], fields[3]
	}
	return StyleDeclarations{
		property + "-top":    top,
		property + "-right":  right,
		property + "-bottom": bottom,
		property + "-left":   left,
	}, true
}

func isStyleIdentifierString(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		if !isStyleIdentifier(value[i]) {
			return false
		}
	}
	return true
}
