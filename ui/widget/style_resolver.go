package widget

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// hostCSSBinding identifies a registered host across theme changes and reloads.
// A nil binding leaves ordinary layout on the legacy stylesheet path.
type hostCSSBinding struct {
	bindings *presentation.Bindings
	key      string
	defaults *Style // File themes use the same frozen defaults for layout and validation.
}

func newHostCSSBinding(bindings *presentation.Bindings, key, typeName string) (*hostCSSBinding, error) {
	if bindings == nil {
		return nil, errors.New("widget: compiled host requires presentation bindings")
	}
	frame, ok := bindings.Snapshot()
	if !ok {
		return nil, errors.New("widget: compiled host requires a published CSS snapshot")
	}
	host, ok := frame.Lookup(key, 0)
	if !ok {
		return nil, fmt.Errorf("widget: compiled host key %.32q is not registered (%d bytes)", key, len(key))
	}
	binding := hostCSSBinding{bindings: bindings, key: key}
	if typeName == "switch" {
		if _, err := binding.lookup(frame, presentation.Checked); err != nil {
			return nil, err
		}
		// Named parts are shared by all states of a registered subject.
		for _, part := range [...]string{"track", "thumb"} {
			if _, ok := host.PartSlots(part); !ok {
				return nil, fmt.Errorf("widget: compiled switch key %.32q is missing part %q", key, part)
			}
		}
	}
	binding.key = strings.Clone(key)
	return &binding, nil
}

// attachHostCSS replaces the attachment only after validating the new host.
func (m *styleMetadata) attachHostCSS(bindings *presentation.Bindings, key string) error {
	binding, err := newHostCSSBinding(bindings, key, m.typeName)
	if err != nil {
		return err
	}
	m.hostBinding = binding
	return nil
}

func (b *hostCSSBinding) defaultStyle(fallback Style) Style {
	if b.defaults != nil {
		return *b.defaults
	}
	return fallback
}

func (b *hostCSSBinding) frame() presentation.Frame {
	// The attachment requires a publication, and publications cannot disappear.
	frame, _ := b.bindings.Snapshot()
	return frame
}

func (b *hostCSSBinding) lookup(frame presentation.Frame, state presentation.State) (presentation.Binding, error) {
	if binding, ok := frame.Lookup(b.key, state); ok {
		return binding, nil
	}
	return presentation.Binding{}, fmt.Errorf("widget: compiled host key %.32q has no registered state %#x", b.key, state)
}

func (m *styleMetadata) interactionState() presentation.State {
	metadata := m.state
	var state presentation.State
	if metadata.Hover {
		state |= presentation.Hovered
	}
	if metadata.Focus {
		state |= presentation.Focused
	}
	if metadata.Active {
		state |= presentation.Pressed
	}
	if metadata.Disabled {
		state |= presentation.Disabled
	}
	return state
}

func checkedState(checked bool) presentation.State {
	if checked {
		return presentation.Checked
	}
	return 0
}

func (m *styleMetadata) resolveStyle(context *ui.LayoutContext, element ui.Element, target *Style) error {
	return m.resolveStyleWithChecked(context, element, target, false)
}

// resolveHostStyle projects the current compiled host fields for an attachment.
func (m *styleMetadata) resolveHostStyle(element ui.Element, checked bool) (Style, error) {
	b := m.hostBinding
	binding, err := b.lookup(b.frame(), m.interactionState()|checkedState(checked))
	if err != nil {
		return Style{}, fmt.Errorf("widget: resolve style %.32q: %w", element.ID(), err)
	}
	style, err := b.defaultStyle(m.defaultStyle).withHostSlots(binding.Slots(presentation.Host))
	if err != nil {
		return Style{}, fmt.Errorf("widget: resolve style %.32q: %w", element.ID(), err)
	}
	return style, nil
}

func (m *styleMetadata) resolveStyleWithChecked(context *ui.LayoutContext, element ui.Element, target *Style, checked bool) error {
	if m.hostBinding != nil {
		style, err := m.resolveHostStyle(element, checked)
		if err != nil {
			return err
		}
		*target = style
		return nil
	}

	inline := m.inline
	if provider, ok := element.(ui.InlineStyleProvider); ok {
		inline = provider.InlineStyle()
	}
	if inline == "" && (context == nil || context.StyleSheet == nil) {
		*target = m.defaultStyle.clone()
		return nil
	}
	if context != nil && context.StyleSheet != nil {
		if err := context.StyleSheet.Validate(m.defaultStyle.validateDeclaration); err != nil {
			return fmt.Errorf("widget: invalid stylesheet for %q: %w", element.ID(), err)
		}
	}
	if err := ui.ValidateInlineStyle(inline, m.defaultStyle.validateDeclaration); err != nil {
		return fmt.Errorf("widget: invalid inline style for %q: %w", element.ID(), err)
	}

	// Resolve each origin separately so a background from a constructor or
	// stylesheet does not erase a gradient from a later origin.
	resolved := m.defaultStyle.clone()
	if context != nil && context.StyleSheet != nil {
		declarations, err := context.StyleSheet.Resolve(element, nil, "")
		if err != nil {
			return fmt.Errorf("widget: resolve style %q: %w", element.ID(), err)
		}
		if err := resolved.applyDeclarations(declarations); err != nil {
			return fmt.Errorf("widget: resolve style %q: %w", element.ID(), err)
		}
	}
	if inline != "" {
		inlineContext := &ui.LayoutContext{}
		declarations, err := inlineContext.StyleSheet.Resolve(element, nil, inline)
		if err != nil {
			return fmt.Errorf("widget: resolve style %q: %w", element.ID(), err)
		}
		if err := resolved.applyDeclarations(declarations); err != nil {
			return fmt.Errorf("widget: resolve style %q: %w", element.ID(), err)
		}
	}
	if err := resolved.validate(); err != nil {
		return err
	}
	*target = resolved
	return nil
}

func (s Style) declarations() ui.StyleDeclarations {
	declarations := make(ui.StyleDeclarations)
	if s.TextColor != (ui.Color{}) {
		declarations["text-color"] = formatStyleColor(s.TextColor)
	}
	if s.BackgroundColor != (ui.Color{}) {
		declarations["background-color"] = formatStyleColor(s.BackgroundColor)
	}
	if s.SelectionColor != (ui.Color{}) {
		declarations["selection-color"] = formatStyleColor(s.SelectionColor)
	}
	if s.FontPath != "" {
		declarations["font-path"] = s.FontPath
	}
	if s.FontSize != 0 {
		declarations["font-size"] = formatStyleNumber(s.FontSize)
	}
	if s.Padding != 0 {
		declarations["padding"] = formatStyleNumber(s.Padding)
	}
	if s.Margin != (ui.Edges{}) {
		declarations["margin-top"] = formatStyleNumber(s.Margin.Top)
		declarations["margin-right"] = formatStyleNumber(s.Margin.Right)
		declarations["margin-bottom"] = formatStyleNumber(s.Margin.Bottom)
		declarations["margin-left"] = formatStyleNumber(s.Margin.Left)
	}
	if s.IndicatorSize != 0 {
		declarations["indicator-size"] = formatStyleNumber(s.IndicatorSize)
	}
	if s.ItemGap != 0 {
		declarations["item-gap"] = formatStyleNumber(s.ItemGap)
	}
	if s.Background != nil {
		declarations["background-path"] = s.Background.Path
		declarations["background-slice-top"] = formatStyleNumber(s.Background.Slice.Top)
		declarations["background-slice-right"] = formatStyleNumber(s.Background.Slice.Right)
		declarations["background-slice-bottom"] = formatStyleNumber(s.Background.Slice.Bottom)
		declarations["background-slice-left"] = formatStyleNumber(s.Background.Slice.Left)
	}
	if s.BorderRadius != 0 {
		declarations["border-radius"] = formatStyleNumber(s.BorderRadius)
	}
	if s.Gradient != nil {
		declarations["gradient"] = formatStyleGradient(*s.Gradient)
	}
	if s.Shadow != nil {
		declarations["shadow"] = formatStyleShadow(*s.Shadow, s.ShadowColor)
		declarations["shadow-color"] = formatStyleColor(s.ShadowColor)
	} else if s.ShadowColor != (ui.Color{}) {
		declarations["shadow-color"] = formatStyleColor(s.ShadowColor)
	}
	return declarations
}

func (s Style) clone() Style {
	if s.Background != nil {
		s.Background = new(*s.Background)
	}
	if s.Gradient != nil {
		s.Gradient = new(*s.Gradient)
	}
	if s.Shadow != nil {
		s.Shadow = new(*s.Shadow)
	}
	return s
}

// equal reports whether two styles resolve to the same declarations.
func (s Style) equal(other Style) bool {
	return maps.Equal(s.declarations(), other.declarations())
}

// validateDeclaration checks one declaration against a known-valid style.
// The final cascaded style is validated separately.
func (_ Style) validateDeclaration(property, value string) error {
	resolved := DefaultStyle()
	if err := resolved.applyDeclaration(property, value); err != nil {
		return err
	}
	return resolved.validate()
}

func (s *Style) applyDeclarations(declarations ui.StyleDeclarations) error {
	clearBackground := false
	for property, value := range declarations {
		if (property == "background" || property == "background-path") && strings.EqualFold(strings.TrimSpace(value), "none") {
			clearBackground = true
			break
		}
	}
	var errs []error
	for _, property := range slices.Sorted(maps.Keys(declarations)) {
		if clearBackground && (property == "gradient" || property == "background-gradient") {
			continue
		}
		value := declarations[property]
		if err := s.applyDeclaration(property, value); err != nil {
			errs = append(errs, fmt.Errorf("widget: invalid %s declaration %q: %w", property, value, err))
		}
	}
	if clearBackground {
		s.Background = nil
		s.Gradient = nil
	}
	if s.Background != nil && s.Background.Path == "" {
		s.Background = nil
	}
	return errors.Join(errs...)
}

func (s *Style) applyDeclaration(property, value string) error {
	var err error
	var number float32
	var edges ui.Edges
	var color ui.Color
	switch property {
	case "text-color", "color":
		color, err = parseStyleColor(value)
		if err == nil {
			s.TextColor = color
		}
	case "background-color":
		color, err = parseStyleColor(value)
		if err == nil {
			s.BackgroundColor = color
		}
	case "selection-color":
		color, err = parseStyleColor(value)
		if err == nil {
			s.SelectionColor = color
		}
	case "font-path", "font-family":
		if value == "none" {
			s.FontPath = ""
		} else {
			s.FontPath = value
		}
	case "font-size":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.FontSize = number
		}
	case "padding":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.Padding = number
		}
	case "margin":
		edges, err = parseStyleEdges(value)
		if err == nil {
			s.Margin = edges
		}
	case "margin-top":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.Margin.Top = number
		}
	case "margin-right":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.Margin.Right = number
		}
	case "margin-bottom":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.Margin.Bottom = number
		}
	case "margin-left":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.Margin.Left = number
		}
	case "indicator-size":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.IndicatorSize = number
		}
	case "item-gap":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.ItemGap = number
		}
	case "border-radius":
		number, err = parseStyleNumber(value)
		if err == nil {
			s.BorderRadius = number
		}
	case "gradient", "background-gradient":
		if strings.EqualFold(strings.TrimSpace(value), "none") {
			s.Gradient = nil
		} else {
			gradient, parseErr := parseStyleGradient(value)
			err = parseErr
			if err == nil {
				s.Gradient = new(gradient)
			}
		}
	case "shadow", "box-shadow":
		if strings.EqualFold(strings.TrimSpace(value), "none") {
			s.Shadow = nil
		} else {
			shadow, color, hasColor, parseErr := parseStyleShadow(value)
			err = parseErr
			if err == nil {
				s.Shadow = new(shadow)
				if hasColor {
					s.ShadowColor = color
				}
			}
		}
	case "shadow-color":
		color, err = parseStyleColor(value)
		if err == nil {
			s.ShadowColor = color
		}
	case "shadow-radius":
		number, err = parseStyleNumber(value)
		if err == nil {
			if s.Shadow == nil {
				s.Shadow = new(ui.Shadow{})
			}
			s.Shadow.Radius = number
		}
	case "background", "background-path":
		if strings.EqualFold(strings.TrimSpace(value), "none") {
			s.Background = nil
			s.Gradient = nil
		} else {
			if s.Background == nil {
				s.Background = &ui.NineTile{}
			}
			s.Background.Path = value
		}
	case "background-slice":
		edges, err = parseStyleEdges(value)
		if err == nil {
			if s.Background == nil {
				s.Background = &ui.NineTile{}
			}
			s.Background.Slice = edges
		}
	case "background-slice-top":
		number, err = parseStyleNumber(value)
		if err == nil {
			if s.Background == nil {
				s.Background = &ui.NineTile{}
			}
			s.Background.Slice.Top = number
		}
	case "background-slice-right":
		number, err = parseStyleNumber(value)
		if err == nil {
			if s.Background == nil {
				s.Background = &ui.NineTile{}
			}
			s.Background.Slice.Right = number
		}
	case "background-slice-bottom":
		number, err = parseStyleNumber(value)
		if err == nil {
			if s.Background == nil {
				s.Background = &ui.NineTile{}
			}
			s.Background.Slice.Bottom = number
		}
	case "background-slice-left":
		number, err = parseStyleNumber(value)
		if err == nil {
			if s.Background == nil {
				s.Background = &ui.NineTile{}
			}
			s.Background.Slice.Left = number
		}
	default:
		return fmt.Errorf("widget: unsupported declaration %q", property)
	}
	return err
}

func parseStyleColor(value string) (ui.Color, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "transparent":
		return ui.Color{}, nil
	case "black":
		return ui.Color{A: 255}, nil
	case "white":
		return ui.Color{R: 255, G: 255, B: 255, A: 255}, nil
	case "red":
		return ui.Color{R: 255, A: 255}, nil
	case "green":
		return ui.Color{G: 128, A: 255}, nil
	case "blue":
		return ui.Color{B: 255, A: 255}, nil
	}
	if len(value) < 2 || value[0] != '#' {
		return ui.Color{}, fmt.Errorf("invalid color %q", value)
	}
	hex := value[1:]
	if len(hex) == 3 || len(hex) == 4 {
		var expanded strings.Builder
		for i := range len(hex) {
			expanded.WriteByte(hex[i])
			expanded.WriteByte(hex[i])
		}
		hex = expanded.String()
	}
	if len(hex) != 6 && len(hex) != 8 {
		return ui.Color{}, fmt.Errorf("invalid color %q", value)
	}
	var channels [4]uint8
	for i := 0; i < len(hex)/2; i++ {
		parsed, err := strconv.ParseUint(hex[i*2:i*2+2], 16, 8)
		if err != nil {
			return ui.Color{}, fmt.Errorf("invalid color %q: %w", value, err)
		}
		channels[i] = uint8(parsed)
	}
	alpha := uint8(255)
	if len(hex) == 8 {
		alpha = channels[3]
	}
	return ui.Color{R: channels[0], G: channels[1], B: channels[2], A: alpha}, nil
}

func parseStyleNumber(value string) (float32, error) {
	value = strings.TrimSpace(value)
	if trimmed, ok := strings.CutSuffix(value, "px"); ok {
		value = strings.TrimSpace(trimmed)
	}
	parsed, err := strconv.ParseFloat(value, 32)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, fmt.Errorf("invalid number %q", value)
	}
	return float32(parsed), nil
}

func parseStyleEdges(value string) (ui.Edges, error) {
	fields := slices.Collect(strings.FieldsSeq(value))
	if len(fields) < 1 || len(fields) > 4 {
		return ui.Edges{}, fmt.Errorf("invalid edges %q", value)
	}
	numbers := make([]float32, len(fields))
	for i, field := range fields {
		number, err := parseStyleNumber(field)
		if err != nil {
			return ui.Edges{}, err
		}
		numbers[i] = number
	}
	var edges ui.Edges
	switch len(numbers) {
	case 1:
		edges = ui.Edges{Top: numbers[0], Right: numbers[0], Bottom: numbers[0], Left: numbers[0]}
	case 2:
		edges = ui.Edges{Top: numbers[0], Right: numbers[1], Bottom: numbers[0], Left: numbers[1]}
	case 3:
		edges = ui.Edges{Top: numbers[0], Right: numbers[1], Bottom: numbers[2], Left: numbers[1]}
	case 4:
		edges = ui.Edges{Top: numbers[0], Right: numbers[1], Bottom: numbers[2], Left: numbers[3]}
	}
	if err := edges.Validate(); err != nil {
		return ui.Edges{}, err
	}
	return edges, nil
}

func formatStyleColor(color ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", color.R, color.G, color.B, color.A)
}

func formatStyleNumber(number float32) string {
	return strconv.FormatFloat(float64(number), 'f', -1, 32)
}

func parseStyleGradient(value string) (ui.Gradient, error) {
	value = strings.TrimSpace(value)
	const prefix = "linear-gradient("
	inner := value
	if _, ok := strings.CutPrefix(strings.ToLower(value), prefix); ok {
		withoutClose, ok := strings.CutSuffix(value, ")")
		if !ok {
			return ui.Gradient{}, fmt.Errorf("invalid gradient %q", value)
		}
		inner = strings.TrimSpace(withoutClose[len(prefix):])
	} else if strings.Contains(strings.ToLower(value), "linear-gradient") {
		return ui.Gradient{}, fmt.Errorf("invalid gradient %q", value)
	}
	parts := slices.Collect(strings.SplitSeq(inner, ","))
	if len(parts) < 2 || len(parts) > 3 {
		return ui.Gradient{}, fmt.Errorf("invalid gradient %q: expected two stops", value)
	}
	if len(parts) == 2 && strings.HasPrefix(strings.ToLower(strings.TrimSpace(parts[0])), "to ") {
		if _, err := parseGradientDirection(parts[0]); err != nil {
			return ui.Gradient{}, err
		}
		return ui.Gradient{}, fmt.Errorf("invalid gradient %q: expected two stops", value)
	}
	direction := ui.GradientToBottom
	colorStart := 0
	if len(parts) == 3 {
		parsedDirection, err := parseGradientDirection(parts[0])
		if err != nil {
			return ui.Gradient{}, err
		}
		direction = parsedDirection
		colorStart = 1
	}
	from, err := parseStyleColor(parts[colorStart])
	if err != nil {
		return ui.Gradient{}, fmt.Errorf("invalid gradient: %w", err)
	}
	to, err := parseStyleColor(parts[colorStart+1])
	if err != nil {
		return ui.Gradient{}, fmt.Errorf("invalid gradient: %w", err)
	}
	gradient := ui.Gradient{From: from, To: to, Direction: direction}
	if err := gradient.Validate(); err != nil {
		return ui.Gradient{}, err
	}
	return gradient, nil
}

func parseGradientDirection(value string) (ui.GradientDirection, error) {
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), " ", "-")
	switch normalized {
	case "to-bottom":
		return ui.GradientToBottom, nil
	case "to-right":
		return ui.GradientToRight, nil
	default:
		return ui.GradientDirection(0), fmt.Errorf("widget: invalid gradient direction %q", value)
	}
}

func parseStyleShadow(value string) (ui.Shadow, ui.Color, bool, error) {
	fields := slices.Collect(strings.FieldsSeq(value))
	if len(fields) < 2 {
		return ui.Shadow{}, ui.Color{}, false, fmt.Errorf("widget: invalid shadow %q", value)
	}
	numbers := make([]float32, 0, 5)
	var color ui.Color
	hasColor := false
	for _, field := range fields {
		if parsed, parseErr := parseStyleColor(field); parseErr == nil {
			if hasColor {
				return ui.Shadow{}, ui.Color{}, false, fmt.Errorf("widget: invalid shadow %q: multiple colors", value)
			}
			color = parsed
			hasColor = true
			continue
		}
		number, parseErr := parseStyleNumber(field)
		if parseErr != nil {
			return ui.Shadow{}, ui.Color{}, false, fmt.Errorf("widget: invalid shadow %q: %w", value, parseErr)
		}
		numbers = append(numbers, number)
	}
	if len(numbers) < 2 || len(numbers) > 5 {
		return ui.Shadow{}, ui.Color{}, false, fmt.Errorf("widget: invalid shadow %q: expected two to five numbers", value)
	}
	shadow := ui.Shadow{Offset: ui.Point{X: numbers[0], Y: numbers[1]}}
	if len(numbers) > 2 {
		shadow.Blur = numbers[2]
	}
	if len(numbers) > 3 {
		shadow.Spread = numbers[3]
	}
	if len(numbers) > 4 {
		shadow.Radius = numbers[4]
	}
	if err := shadow.Validate(); err != nil {
		return ui.Shadow{}, ui.Color{}, false, fmt.Errorf("widget: invalid shadow %q: %w", value, err)
	}
	return shadow, color, hasColor, nil
}

func formatStyleGradient(gradient ui.Gradient) string {
	direction := fmt.Sprintf("direction-%d", gradient.Direction)
	switch gradient.Direction {
	case ui.GradientToBottom:
		direction = "to bottom"
	case ui.GradientToRight:
		direction = "to right"
	}
	return fmt.Sprintf("linear-gradient(%s, %s, %s)", direction, formatStyleColor(gradient.From), formatStyleColor(gradient.To))
}

func formatStyleShadow(shadow ui.Shadow, color ui.Color) string {
	values := []string{
		formatStyleNumber(shadow.Offset.X),
		formatStyleNumber(shadow.Offset.Y),
		formatStyleNumber(shadow.Blur),
		formatStyleNumber(shadow.Spread),
	}
	if shadow.Radius != 0 {
		values = append(values, formatStyleNumber(shadow.Radius))
	}
	values = append(values, formatStyleColor(color))
	return strings.Join(values, " ")
}
