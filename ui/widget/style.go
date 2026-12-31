package widget

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// Style supplies the visual and text defaults for a widget. Use [DefaultStyle]
// as a starting point. Padding is uniform; see [FileTheme.HostStyle] for how
// unequal CSS padding is projected into Style.
type Style struct {
	TextColor       ui.Color
	BackgroundColor ui.Color
	SelectionColor  ui.Color
	FontPath        string // Embedded or registered face name, not a file path.
	FontSize        float32
	Padding         float32
	Margin          ui.Edges
	IndicatorSize   float32
	ItemGap         float32
	Background      *ui.NineTile
	BorderRadius    float32
	Gradient        *ui.Gradient
	Shadow          *ui.Shadow
	ShadowColor     ui.Color
}

// styleMetadata supplies optional selector and state metadata to every widget.
type styleMetadata struct {
	typeName     string
	classes      []string
	defaultStyle Style
	state        ui.StateMetadata
	hostBinding  *hostCSSBinding
}

// StyleMetadata returns the widget's selector type and a copy of its current
// class list. File themes use the metadata captured when they were attached.
func (m *styleMetadata) StyleMetadata() ui.StyleMetadata {
	return ui.StyleMetadata{Type: m.typeName, Classes: slices.Clone(m.classes)}
}

// StateMetadata returns the widget's current interaction state.
func (m *styleMetadata) StateMetadata() ui.StateMetadata {
	return m.state
}

// SetStateMetadata updates transient interaction state, normally supplied by
// the UI router. It does not update the widget's application-owned value.
func (m *styleMetadata) SetStateMetadata(state ui.StateMetadata) {
	m.state = state
}

// SetStyleClasses replaces the widget's selector classes. Set classes before
// attaching a file theme. To pick up later changes, attach a new file theme;
// [FileTheme.Reload] rereads CSS but does not resnapshot selector identities.
func (m *styleMetadata) SetStyleClasses(classes ...string) {
	m.classes = slices.Clone(classes)
}

// DefaultStyle returns the initial widget style.
func DefaultStyle() Style {
	return Style{
		TextColor:       ui.Color{R: 245, G: 245, B: 245, A: 255},
		BackgroundColor: ui.Color{R: 70, G: 90, B: 140, A: 255},
		SelectionColor:  ui.Color{R: 100, G: 130, B: 190, A: 255},
		FontSize:        16,
		Padding:         8,
		IndicatorSize:   16,
		ItemGap:         8,
	}
}

// layoutInsets returns the margin and outward shadow space around content.
// Shadow.Bounds includes the original rectangle, so a zero-sized input
// rectangle exposes each outward extension without duplicating shadow math.
func (s Style) layoutInsets() ui.Edges {
	if s.Shadow == nil {
		return s.Margin
	}
	bounds := s.Shadow.Bounds(ui.Rect{})
	shadow := ui.Edges{
		Top:    -bounds.Y,
		Right:  bounds.Width + bounds.X,
		Bottom: bounds.Height + bounds.Y,
		Left:   -bounds.X,
	}
	return s.Margin.Add(shadow)
}

func (s Style) contentConstraints(constraints ui.Constraints) ui.Constraints {
	insets := s.layoutInsets()
	return ui.Constraints{
		Min: ui.Size{
			Width:  max(0, constraints.Min.Width-insets.Horizontal()),
			Height: max(0, constraints.Min.Height-insets.Vertical()),
		},
		Max: ui.Size{
			Width:  max(0, constraints.Max.Width-insets.Horizontal()),
			Height: max(0, constraints.Max.Height-insets.Vertical()),
		},
	}
}

func (s Style) outerSize(size ui.Size) ui.Size {
	insets := s.layoutInsets()
	return ui.Size{
		Width:  size.Width + insets.Horizontal(),
		Height: size.Height + insets.Vertical(),
	}
}

func (s Style) contentPoint(local ui.Point) ui.Point {
	origin := s.contentOrigin()
	return ui.Point{X: local.X - origin.X, Y: local.Y - origin.Y}
}

func (s Style) contentOrigin() ui.Point {
	insets := s.layoutInsets()
	return ui.Point{X: insets.Left, Y: insets.Top}
}

func (s Style) paintBackground(context *ui.PaintContext, rect ui.Rect) {
	s.paintRect(context, rect, s.BackgroundColor)
}

func (s Style) hasBackgroundImage() bool {
	return s.Background != nil && s.Background.Path != ""
}

// shadowForPaint returns the shadow payload, inheriting the fill radius when unset.
func (s Style) shadowForPaint(radius float32) ui.Shadow {
	shadow := *s.Shadow
	if shadow.Radius == 0 {
		shadow.Radius = radius
	}
	return shadow
}

func (s Style) paintRectShadow(context *ui.PaintContext, rect ui.Rect) {
	if s.Shadow != nil {
		context.Add(ui.PaintCommand{Type: ui.PaintShadow, Rect: rect, Color: s.ShadowColor, Shadow: s.shadowForPaint(s.BorderRadius)})
	}
}

// paintRect emits the background primitives shared by surfaces and direct
// rectangle paint paths. Nine-slice images take precedence over gradients.
func (s Style) paintRect(context *ui.PaintContext, rect ui.Rect, color ui.Color) {
	s.paintRectShadow(context, rect)
	if s.hasBackgroundImage() {
		context.Add(ui.PaintCommand{Type: ui.PaintNineTile, Rect: rect, NineTile: new(*s.Background)})
		return
	}
	if s.BorderRadius > 0 {
		context.Add(ui.PaintCommand{
			Type:        ui.PaintRoundedRect,
			Rect:        rect,
			Color:       color,
			RoundedRect: ui.RoundedRect{Radius: s.BorderRadius},
		})
	}
	if s.Gradient != nil {
		context.Add(ui.PaintCommand{
			Type:        ui.PaintGradient,
			Rect:        rect,
			Color:       color,
			RoundedRect: ui.RoundedRect{Radius: s.BorderRadius},
			Gradient:    *s.Gradient,
		})
		return
	}
	if s.BorderRadius > 0 {
		return
	}
	context.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: rect, Color: color})
}

// withHostSlots overlays the compiled host fields that Style can represent.
// Missing values retain defaults, including missing individual padding sides.
func (s Style) withHostSlots(slots presentation.Slots) (Style, error) {
	return s.withHostSlotsFor(slots, "")
}

func (s Style) withHostSlotsFor(slots presentation.Slots, typeName string) (Style, error) {
	return s.withHostSlotsForBox(slots, typeName, false)
}

func (s Style) withHostSlotsForBox(slots presentation.Slots, typeName string, fixedBox bool) (Style, error) {
	if color, ok := slots.Color("color"); ok {
		s.TextColor = color
	}
	if color, ok := slots.Color("background-color"); ok {
		s.BackgroundColor = color
	}
	if color, ok := slots.Color("selection-color"); ok {
		s.SelectionColor = color
	}
	if gradient, ok := slots.Gradient(); ok {
		s.Gradient = gradient
	}
	if shadow, ok := slots.Shadow(); ok {
		s.Shadow = shadow
	}
	if color, ok := slots.Color("shadow-color"); ok {
		s.ShadowColor = color
	}
	if name, ok := slots.FontFamily(); ok {
		s.FontPath = name
	}
	if typeName == "button" {
		if _, ok := slots.SkinName(); ok {
			s.Background = nil
		}
	}
	s.FontSize = slots.Pixels("font-size", s.FontSize)
	s.ItemGap = slots.Pixels("gap", s.ItemGap)
	s.IndicatorSize = slots.Pixels("indicator-size", s.IndicatorSize)
	s.BorderRadius = slots.Pixels("border-radius", s.BorderRadius)
	s.Margin = ui.Edges{
		Top:    slots.Pixels("margin-top", s.Margin.Top),
		Right:  slots.Pixels("margin-right", s.Margin.Right),
		Bottom: slots.Pixels("margin-bottom", s.Margin.Bottom),
		Left:   slots.Pixels("margin-left", s.Margin.Left),
	}
	padding, _ := paddingFromSlots(slots, uniformPadding(s.Padding))
	if padding == uniformPadding(padding.Top) {
		s.Padding = padding.Top
	} else {
		switch typeName {
		case "button", "input", "password", "paragraph", "text-area":
			// These controls consume the four resolved edges during CSS layout.
		case "label":
			// Only fitted labels consume the four edges rather than scalar padding.
			if _, aligned := slots.Alignment("justify-content"); !aligned && !fixedBox {
				return Style{}, errors.New("widget: nonuniform effective padding is not supported")
			}
		default:
			return Style{}, errors.New("widget: nonuniform effective padding is not supported")
		}
	}
	return s.resolvedCopy()
}

func uniformPadding(px float32) ui.Edges {
	return ui.Edges{Top: px, Right: px, Bottom: px, Left: px}
}

// paddingFromSlots reports whether any side overrode the fallback.
func paddingFromSlots(slots presentation.Slots, fallback ui.Edges) (ui.Edges, bool) {
	top, hasTop := slots.Length("padding-top")
	right, hasRight := slots.Length("padding-right")
	bottom, hasBottom := slots.Length("padding-bottom")
	left, hasLeft := slots.Length("padding-left")
	if hasTop {
		fallback.Top = top.PX
	}
	if hasRight {
		fallback.Right = right.PX
	}
	if hasBottom {
		fallback.Bottom = bottom.PX
	}
	if hasLeft {
		fallback.Left = left.PX
	}
	return fallback, hasTop || hasRight || hasBottom || hasLeft
}

// resolvedCopy prepares a complete typed style without changing its source.
func (s Style) resolvedCopy() (Style, error) {
	// A slice without an image path is not a background.
	if s.Background != nil && s.Background.Path == "" {
		s.Background = nil
	}
	if err := s.validate(); err != nil {
		return Style{}, err
	}
	return s.clone(), nil
}

// hasFiniteDimensions checks values that can come from typed Go callers.
func (s Style) hasFiniteDimensions() bool {
	edgesFinite := func(e ui.Edges) bool {
		return finiteDimension(e.Top) && finiteDimension(e.Right) && finiteDimension(e.Bottom) && finiteDimension(e.Left)
	}
	return finiteDimension(s.FontSize) && finiteDimension(s.Padding) && finiteDimension(s.IndicatorSize) && finiteDimension(s.ItemGap) &&
		edgesFinite(s.Margin) && (s.Background == nil || edgesFinite(s.Background.Slice))
}

func finiteDimension(n float32) bool {
	return !math.IsNaN(float64(n)) && !math.IsInf(float64(n), 0)
}

func (s Style) validate() error {
	if !s.hasFiniteDimensions() {
		return errors.New("widget: style dimensions must be finite")
	}
	var errs []error
	if s.FontSize <= 0 {
		errs = append(errs, errors.New("widget: font size must be positive"))
	}
	if s.Padding < 0 {
		errs = append(errs, errors.New("widget: padding must not be negative"))
	}
	if s.IndicatorSize < 0 {
		errs = append(errs, errors.New("widget: indicator size must not be negative"))
	}
	if s.ItemGap < 0 {
		errs = append(errs, errors.New("widget: item gap must not be negative"))
	}
	if err := s.Margin.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("widget: invalid margin: %w", err))
	}
	if s.Background != nil {
		if err := s.Background.Slice.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("widget: invalid background: %w", err))
		}
	}
	if err := (ui.RoundedRect{Radius: s.BorderRadius}).Validate(); err != nil {
		errs = append(errs, fmt.Errorf("widget: invalid border radius: %w", err))
	}
	if s.Gradient != nil {
		if err := s.Gradient.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("widget: invalid gradient: %w", err))
		}
	}
	if s.Shadow != nil {
		if err := s.Shadow.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("widget: invalid shadow: %w", err))
		}
	}
	return errors.Join(errs...)
}
