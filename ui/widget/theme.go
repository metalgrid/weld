package widget

import (
	"errors"
	"fmt"
	"strings"

	"github.com/metalgrid/weld/ui"
)

// Palette contains the colors used to build a Prism-inspired theme.
type Palette struct {
	TextColor       ui.Color
	BackgroundColor ui.Color
	SelectionColor  ui.Color
	ShadowColor     ui.Color
	GradientFrom    ui.Color
	GradientTo      ui.Color
}

// Theme is a named, stylesheet-backed set of widget declarations.
type Theme struct {
	Name       string
	Palette    Palette
	Stylesheet *ui.StyleSheet
	source     string
}

// NewTheme creates a theme from a stylesheet source.
func NewTheme(name, source string) (*Theme, error) {
	return NewThemeWithPalette(name, Palette{}, source)
}

// NewThemeWithPalette creates a theme with an explicit palette and stylesheet.
func NewThemeWithPalette(name string, palette Palette, source string) (*Theme, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("widget: theme name is required")
	}
	sheet, err := ui.ParseStyleSheet(source)
	if err != nil {
		return nil, fmt.Errorf("widget: parse theme %q: %w", name, err)
	}
	theme := &Theme{Name: name, Palette: palette, Stylesheet: sheet, source: source}
	if err := theme.Validate(); err != nil {
		return nil, err
	}
	return theme, nil
}

// Validate rejects a theme with missing or invalid declarations.
func (t *Theme) Validate() error {
	if t == nil {
		return errors.New("widget: theme is required")
	}
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("widget: theme name is required")
	}
	if t.Stylesheet == nil {
		return fmt.Errorf("widget: theme %q has no stylesheet", t.Name)
	}
	if err := t.Stylesheet.Validate((DefaultStyle()).validateDeclaration); err != nil {
		return fmt.Errorf("widget: invalid theme %q: %w", t.Name, err)
	}
	return nil
}

// ThemeState stores the active theme outside the element tree.
type ThemeState struct {
	theme *Theme
}

// NewThemeState creates external theme state with no active theme.
func NewThemeState() *ThemeState {
	return &ThemeState{}
}

// Theme returns the active theme, or nil when the default style fallback is used.
func (s *ThemeState) Theme() *Theme {
	if s == nil {
		return nil
	}
	return s.theme
}

// SetTheme replaces the active theme. A nil theme restores the default fallback.
// An invalid replacement leaves the previous theme active.
func (s *ThemeState) SetTheme(theme *Theme) error {
	if s == nil {
		return errors.New("widget: theme state is required")
	}
	if theme == nil {
		s.theme = nil
		return nil
	}
	if err := theme.Validate(); err != nil {
		return err
	}
	s.theme = theme
	return nil
}

// StyleSheet returns the active theme stylesheet for layout resolution.
func (s *ThemeState) StyleSheet() *ui.StyleSheet {
	if s == nil || s.theme == nil {
		return nil
	}
	return s.theme.Stylesheet
}

// LayoutContext installs the active theme stylesheet in context for this layout.
// Call it again for each layout after SetTheme replaces the active theme so a
// reused context and element tree observe the replacement.
func (s *ThemeState) LayoutContext(context *ui.LayoutContext) *ui.LayoutContext {
	if context == nil {
		context = &ui.LayoutContext{}
	}
	context.StyleSheet = s.StyleSheet()
	return context
}

// PrismLightPalette returns the light Prism-inspired palette.
func PrismLightPalette() Palette {
	return Palette{
		TextColor:       ui.Color{R: 24, G: 32, B: 48, A: 255},
		BackgroundColor: ui.Color{R: 224, G: 235, B: 250, A: 255},
		SelectionColor:  ui.Color{R: 45, G: 95, B: 210, A: 255},
		ShadowColor:     ui.Color{R: 28, G: 43, B: 74, A: 32},
		GradientFrom:    ui.Color{R: 255, G: 255, B: 255, A: 255},
		GradientTo:      ui.Color{R: 190, G: 215, B: 250, A: 255},
	}
}

// PrismDarkPalette returns the dark Prism-inspired palette.
func PrismDarkPalette() Palette {
	return Palette{
		TextColor:       ui.Color{R: 238, G: 242, B: 255, A: 255},
		BackgroundColor: ui.Color{R: 23, G: 32, B: 46, A: 255},
		SelectionColor:  ui.Color{R: 41, G: 75, B: 122, A: 255},
		ShadowColor:     ui.Color{R: 0, G: 0, B: 0, A: 72},
		GradientFrom:    ui.Color{R: 43, G: 57, B: 82, A: 255},
		GradientTo:      ui.Color{R: 23, G: 32, B: 46, A: 255},
	}
}

// PrismLightTheme returns a light Prism-inspired theme.
func PrismLightTheme() *Theme {
	return mustPrismTheme("prism-light", PrismLightPalette(), "to bottom")
}

// PrismDarkTheme returns a dark Prism-inspired theme.
func PrismDarkTheme() *Theme {
	return mustPrismTheme("prism-dark", PrismDarkPalette(), "to right")
}

// PrismLight and PrismDark are convenient shared built-in themes. Use the
// corresponding Theme function when an independent theme value is preferred.
var (
	PrismLight = PrismLightTheme()
	PrismDark  = PrismDarkTheme()
)

const prismThemeSelectors = "button, checkbox, dropdown, font-picker, font-size-picker, input, label, list, password, radio, radio-group, tabs, tree, slider, switch, progress-bar, data-table"

func mustPrismTheme(name string, palette Palette, direction string) *Theme {
	source := fmt.Sprintf(`%s {
	color: %s;
	background-color: %s;
	selection-color: %s;
	border-radius: 12;
	gradient: linear-gradient(%s, %s, %s);
	shadow: 0 4 6 1 %s;
	shadow-color: %s;
}`,
		prismThemeSelectors,
		formatStyleColor(palette.TextColor),
		formatStyleColor(palette.BackgroundColor),
		formatStyleColor(palette.SelectionColor),
		direction,
		formatStyleColor(palette.GradientFrom),
		formatStyleColor(palette.GradientTo),
		formatStyleColor(palette.ShadowColor),
		formatStyleColor(palette.ShadowColor),
	)
	theme, err := NewThemeWithPalette(name, palette, source)
	if err != nil {
		panic(fmt.Sprintf("widget: invalid built-in theme %q: %v", name, err))
	}
	return theme
}
