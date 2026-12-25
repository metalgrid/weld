package main

import (
	"path/filepath"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
)

type visualState uint8

const (
	hovered visualState = 1 << iota
	focused
	pressed
	checked
	disabled
)

type selector struct {
	class, part string
	state       visualState
}

type themeStyles struct {
	dir      string
	indices  map[selector]int
	reload   *css.Reloader
	surfaces [2][]surfacePaint
}

type surfacePaint struct {
	base surface.Style
	fill surface.Fill
}

func newThemeStyles(dir string, initial css.Theme) (*themeStyles, error) {
	t := &themeStyles{dir: dir, indices: make(map[selector]int)}
	subjects := []css.Subject{{Root: true}}
	classes := []struct {
		name   string
		states visualState
	}{
		{"window", 0}, {"header", 0}, {"toolbar", 0}, {"sidebar", 0}, {"panel", 0},
		{"tab", hovered | focused | pressed | checked}, {"nav", hovered | focused | pressed | checked},
		{"primary", hovered | focused | pressed}, {"button", hovered | focused | pressed | checked | disabled},
		{"input", hovered | focused | pressed}, {"check", hovered | focused | pressed | checked | disabled},
		{"radio", hovered | focused | pressed | checked | disabled}, {"switch", hovered | focused | pressed | checked | disabled},
		{"track", hovered | focused | pressed}, {"progress", 0}, {"thumb", hovered | focused | pressed},
		{"table", 0}, {"column", hovered | focused | pressed}, {"row", hovered | focused | pressed | checked},
		{"statusbar", 0}, {"line", 0}, {"muted", 0}, {"title", 0}, {"caption", 0}, {"icon", 0},
		{"prism", 0}, {"ready", 0}, {"syncing", 0}, {"paused", 0}, {"error", 0},
	}
	for _, class := range classes {
		for state := visualState(0); state < disabled*2; state++ {
			if state & ^class.states != 0 || state&pressed != 0 && state&hovered == 0 || state&disabled != 0 && state & ^(disabled|checked) != 0 {
				continue
			}
			for _, part := range []string{"", "top", "highlight", "shadow", "glow", "fill", "mark"} {
				t.indices[selector{class.name, part, state}] = len(subjects)
				subjects = append(subjects, css.Subject{Classes: []string{class.name}, Part: part,
					Hover: state&hovered != 0, Focus: state&focused != 0, Active: state&pressed != 0,
					Checked: state&checked != 0, Selected: state&checked != 0, Disabled: state&disabled != 0})
			}
		}
	}
	registry, err := css.NewRegistry(subjects)
	if err != nil {
		return nil, err
	}
	t.reload, err = css.NewReloader(registry, initial)
	if err != nil {
		return nil, err
	}
	if err := t.refresh(); err != nil {
		return nil, err
	}
	return t, nil
}

func (t *themeStyles) refresh() error {
	if err := t.reload.ReloadFiles(filepath.Join(t.dir, "base.css"), filepath.Join(t.dir, "light.css"), filepath.Join(t.dir, "dark.css")); err != nil {
		return err
	}
	// Prepare both variants on the gallery thread. Selection can then reuse
	// them without decoding CSS slots or looking up part names on every draw.
	snapshot, _ := t.reload.Snapshot()
	for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
		styles := make([]surfacePaint, snapshot.Len())
		for key, index := range t.indices {
			if key.part != "" {
				continue
			}
			part := func(name string) css.Style {
				style, _ := snapshot.Style(theme, t.indices[selector{key.class, name, key.state}])
				return style
			}
			base, _ := snapshot.Style(theme, index)
			styles[index] = surfacePaint{
				base: surface.NewStyle(base, surface.Parts{
					Top: part("top"), Highlight: part("highlight"), Shadow: part("shadow"), Glow: part("glow"),
				}),
				fill: surface.NewFill(part("fill")),
			}
		}
		t.surfaces[theme] = styles
	}
	return nil
}

type styledFrame struct {
	theme    *themeStyles
	snapshot css.Snapshot
	surfaces []surfacePaint
}

func (t *themeStyles) current() styledFrame {
	snapshot, _ := t.reload.Snapshot() // A theme is constructed only after successful publication.
	return styledFrame{t, snapshot, t.surfaces[snapshot.ActiveTheme()]}
}

func (f styledFrame) index(class, part string, state visualState) int {
	if index, ok := f.theme.indices[selector{class, part, state}]; ok {
		return index
	}
	return f.theme.indices[selector{class, part, 0}]
}

func (f styledFrame) style(class, part string, state visualState) skin {
	style, _ := f.snapshot.Style(f.snapshot.ActiveTheme(), f.index(class, part, state))
	return skin{style}
}

type skin struct{ css.Style }

func (s skin) px(slot string, fallback float32) float32 {
	if v, ok := s.Length(slot); ok && !v.Auto {
		return v.PX
	}
	return fallback
}

func (s skin) rgba(slot string) ui.Color {
	v, _ := s.Color(slot)
	return ui.Color(v)
}
