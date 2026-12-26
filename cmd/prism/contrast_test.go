package main

import (
	"fmt"
	"math"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism palette contrast", func() {
	const catppuccinThemeDir = "../../themes/catppuccin"
	for _, variant := range []struct {
		name  string
		dir   string
		theme css.Theme
	}{
		{"light", testThemeDir, css.ThemeLight},
		{"dark", testThemeDir, css.ThemeDark},
		{"Catppuccin Latte", catppuccinThemeDir, css.ThemeLight},
		{"Catppuccin Mocha", catppuccinThemeDir, css.ThemeDark},
	} {
		Context(variant.name, func() {
			var palette contrastPalette
			BeforeEach(func() {
				theme, err := newThemeStyles(variant.dir, variant.theme)
				Expect(err).NotTo(HaveOccurred())
				palette = contrastPalette{theme.current()}
			})

			It("keeps enabled text readable at both gradient stops", func() {
				check := contrastCheck{minimum: 4.5}
				primary := contrastCheck{minimum: 4.5}
				for _, pair := range []struct{ ink, surface string }{
					{"title", "header"}, {"caption", "header"}, {"muted", "toolbar"},
					{"caption", "sidebar"}, {"muted", "sidebar"}, {"caption", "panel"},
					{"muted", "panel"}, {"title", "panel"}, {"statusbar", "statusbar"},
					{"caption", "statusbar"}, {"error", "statusbar"}, {"muted", "column"},
				} {
					check.against(pair.ink+" on "+pair.surface, palette.style(pair.ink, 0).RGBA("color"), palette.stops(pair.surface, 0))
				}
				for _, control := range []struct{ class, parent string }{
					{"tab", "panel"}, {"nav", "sidebar"}, {"nav-group", "sidebar"}, {"primary", "panel"},
					{"button", "panel"}, {"button", "toolbar"}, {"input", "panel"},
					{"check", "panel"}, {"radio", "panel"}, {"switch", "panel"},
					{"row", "table"}, {"column", "table"},
				} {
					for _, state := range palette.enabledStates(control.class) {
						surrounding := palette.stops(control.parent, 0)
						stops := surrounding
						// These controls paint their text beside, not inside, the indicator.
						if control.class != "check" && control.class != "radio" && control.class != "switch" {
							stops = palette.stops(control.class, state, surrounding...)
						}
						name := fmt.Sprintf("%s on %s (state %05b)", control.class, control.parent, state)
						check.against(name, palette.style(control.class, state).RGBA("color"), stops)
						if control.class == "primary" {
							primary.against(name, palette.style("primary", state).RGBA("color"), stops)
						}
						if control.class == "row" {
							for _, status := range []string{"ready", "syncing", "paused", "error"} {
								check.against(status+" in "+name, palette.style(status, 0).RGBA("color"), stops)
							}
						}
					}
				}
				check.report("enabled text")
				primary.report("primary text")
			})

			It("distinguishes control boundaries and state indicators without relying on glow", func() {
				boundaries := contrastCheck{minimum: 3}
				marks := contrastCheck{minimum: 3}
				focus := contrastCheck{minimum: 3}
				for _, control := range []struct {
					class, parent string
					boundary      bool
				}{
					{"primary", "panel", true}, {"button", "panel", true}, {"button", "toolbar", true},
					{"input", "panel", true}, {"check", "panel", true}, {"radio", "panel", true}, {"switch", "panel", true},
					{"progress", "panel", true},
					{"tab", "panel", false}, {"nav", "sidebar", false}, {"nav-group", "sidebar", false},
					{"row", "table", false}, {"column", "table", false},
				} {
					for _, state := range palette.enabledStates(control.class) {
						name := fmt.Sprintf("%s on %s (state %05b)", control.class, control.parent, state)
						style := palette.style(control.class, state)
						outside := palette.stops(control.parent, 0)
						inside := palette.stops(control.class, state, outside...)
						border := style.RGBA("border-color")
						if control.boundary || state&checked != 0 && (control.class == "nav" || control.class == "row") {
							Expect(style.Pixels("border-width", 0)).To(BeNumerically(">=", 1), name)
							boundaries.against(name, border, outside)
						}
						if state&focused != 0 {
							Expect(style.Pixels("border-width", 0)).To(BeNumerically(">", palette.style(control.class, state&^focused).Pixels("border-width", 0)), name)
							focus.against(name, border, outside)
							// Our painter fills the entire border rect before the inner surface.
							Expect(style.RGBA("background-color").A).To(Equal(uint8(255)), name)
							Expect(palette.binding(control.class, state).Slots(presentation.Top).RGBA("background-color").A).To(Equal(uint8(255)), name)
						}
						switch control.class {
						case "check", "radio", "switch":
							if state&checked != 0 || control.class == "switch" {
								marks.against(name, palette.binding(control.class, state).Slots(presentation.Mark).RGBA("background-color"), inside)
							}
						case "nav", "nav-group":
							icon, ok := palette.binding(control.class, state).PartSlots("icon")
							Expect(ok).To(BeTrue(), name)
							ink, hasInk := icon.Color("color")
							if !hasInk {
								ink = style.RGBA("color")
							}
							marks.against(name+" icon", ink, inside)
							if control.class == "nav-group" {
								marks.against(name+" chevron", palette.style("muted", 0).RGBA("color"), inside)
							}
							fallthrough
						case "button", "row":
							if state&checked != 0 {
								marks.against(name+" selected rim", border, inside)
							}
						case "tab":
							if state&checked != 0 {
								marks.against(name, palette.binding("tab", state).Slots(presentation.Fill).RGBA("background-color"), inside)
							}
						case "progress":
							fill := palette.binding(control.class, state).Slots(presentation.Fill)
							for _, prop := range []string{"color", "background-color"} {
								marks.against(name+" fill "+prop, fill.RGBA(prop), inside)
							}
						}
					}
				}
				outside := palette.stops("panel", 0)
				for _, state := range palette.enabledStates("slider") {
					binding := palette.binding("slider", state)
					for _, part := range []string{"track", "thumb"} {
						name := fmt.Sprintf("slider %s on panel (state %05b)", part, state)
						style, ok := binding.PartSlots(part)
						Expect(ok).To(BeTrue(), name)
						border := style.RGBA("border-color")
						Expect(style.Pixels("border-width", 0)).To(BeNumerically(">=", 1), name)
						boundaries.against(name, border, outside)
						top, _ := binding.PartSlots(part + "-top")
						if state&focused != 0 {
							unfocused, _ := palette.binding("slider", state&^focused).PartSlots(part)
							Expect(style.Pixels("border-width", 0)).To(BeNumerically(">", unfocused.Pixels("border-width", 0)), name)
							focus.against(name, border, outside)
							Expect(style.RGBA("background-color").A).To(Equal(uint8(255)), name)
							Expect(top.RGBA("background-color").A).To(Equal(uint8(255)), name)
						}
						if part == "track" {
							fill, ok := binding.PartSlots("range")
							Expect(ok).To(BeTrue())
							inside := palette.surfaceStops(part, style, top, outside)
							for _, prop := range []string{"color", "background-color"} {
								marks.against(name+" fill "+prop, fill.RGBA(prop), inside)
							}
						}
					}
				}
				boundaries.report("boundaries")
				marks.report("marks and fills")
				focus.report("focus indicators")
			})
		})
	}
})

type contrastPalette struct{ styledFrame }

func (p contrastPalette) enabledStates(class string) []visualState {
	var states []visualState
	for state := visualState(0); state < disabled; state++ {
		if _, ok := p.Lookup(class, selectorState(state)); ok {
			states = append(states, state)
		}
	}
	Expect(states).NotTo(BeEmpty(), class)
	return states
}

func (p contrastPalette) stops(class string, state visualState, backdrop ...ui.Color) []ui.Color {
	return p.surfaceStops(class, p.style(class, state), p.binding(class, state).Slots(presentation.Top), backdrop)
}

func (p contrastPalette) surfaceStops(name string, base, upper presentation.Slots, backdrop []ui.Color) []ui.Color {
	bottom := base.RGBA("background-color")
	top := bottom
	if color, ok := upper.Color("background-color"); ok {
		top = color
	}
	var stops []ui.Color
	for _, stop := range []ui.Color{top, bottom} {
		if stop.A == 255 {
			stops = append(stops, stop)
			continue
		}
		Expect(backdrop).NotTo(BeEmpty(), "transparent gradient on %s needs a backdrop", name)
		for _, bg := range backdrop {
			stops = append(stops, compositeContrastColor(stop, bg))
		}
	}
	return stops
}

type contrastCheck struct {
	minimum, lowest float64
	label           string
}

func (c *contrastCheck) against(label string, ink ui.Color, stops []ui.Color) {
	GinkgoHelper()
	for _, stop := range stops {
		inkL := contrastLuminance(compositeContrastColor(ink, stop))
		stopL := contrastLuminance(stop)
		ratio := (max(inkL, stopL) + .05) / (min(inkL, stopL) + .05)
		if c.label == "" || ratio < c.lowest {
			c.lowest, c.label = ratio, label
		}
		Expect(ratio).To(BeNumerically(">=", c.minimum), "%s: %.3f:1, ink %v on %v", label, ratio, ink, stop)
	}
}

func (c contrastCheck) report(group string) {
	GinkgoWriter.Printf("%s minimum %.3f:1 (%s)\n", group, c.lowest, c.label)
}

func compositeContrastColor(ink, bg ui.Color) ui.Color {
	a := float64(ink.A) / 255
	mix := func(source, dest uint8) uint8 { return uint8(math.Round(a*float64(source) + (1-a)*float64(dest))) }
	return ui.Color{R: mix(ink.R, bg.R), G: mix(ink.G, bg.G), B: mix(ink.B, bg.B), A: 255}
}

// WCAG 2.2 uses linear-light sRGB for relative luminance.
func contrastLuminance(color ui.Color) float64 {
	linear := func(channel uint8) float64 {
		srgb := float64(channel) / 255
		if srgb <= .04045 {
			return srgb / 12.92
		}
		return math.Pow((srgb+.055)/1.055, 2.4)
	}
	return .2126*linear(color.R) + .7152*linear(color.G) + .0722*linear(color.B)
}
