package main

import (
	"reflect"
	"slices"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
)

func TestSidebarPaintParity(t *testing.T) {
	for _, palette := range []css.Theme{css.ThemeLight, css.ThemeDark} {
		g, err := newGallery(testThemeDir, palette)
		if err != nil {
			t.Fatal(err)
		}
		for _, compact := range []bool{false, true} {
			for _, open := range [][2]bool{{true, true}, {true, false}, {false, true}, {false, false}} {
				for _, selected := range []ui.ID{basics, inputs, files, states} {
					g.galleryOpen, g.controlsOpen = open[0], open[1]
					g.selectTab(selected)
					g.setFocus("gallery-nav", true)
					g.hover, g.press = "states-nav", "states-nav"
					r := rect(.375, 88.75, 186.5, 335)
					if compact {
						r.Width = 54
					}
					for _, size := range []ui.Rect{r, rect(r.X, r.Y, r.Width, 58)} {
						g.hits = nil
						measure := iconButtonMeasure(13)
						v := galleryButtonView(g, nil, measure)
						v.sidebar(size, compact)
						hits := g.hits
						g.hits = nil
						ref := galleryButtonView(g, nil, measure)
						ref.referenceSidebar(size, compact)
						if v.err != nil || ref.err != nil {
							t.Fatalf("paint errors: widget=%v reference=%v", v.err, ref.err)
						}
						if !slices.EqualFunc(hits, g.hits, func(a, b hit) bool { return a.id == b.id && a.rect == b.rect && a.content == b.content }) {
							t.Fatalf("hits differ: got %v, want %v", hits, g.hits)
						}
						got, want := sidebarPaintOrder(v.ctx.Commands()), sidebarPaintOrder(ref.ctx.Commands())
						if !slices.EqualFunc(got, want, equalSidebarCommand) {
							i := 0
							for i < min(len(got), len(want)) && equalSidebarCommand(got[i], want[i]) {
								i++
							}
							t.Fatalf("palette %v compact %v open %v selected %s size %v: command %d differs\ngot: %+v\nwant: %+v", palette, compact, open, selected, size, i, got[i:], want[i:])
						}
					}
				}
			}
		}
	}
}

// referenceSidebar freezes the f925893 sidebar, independent of Button layout and
// of the new icon and label part geometry.
func (v *galleryView) referenceSidebar(r ui.Rect, compact bool) {
	v.surface(r, "sidebar", 0)
	v.separator(rect(r.X+r.Width-1, r.Y, 1, r.Height))
	g := v.g
	prev := v.ctx
	v.ctx = prev.Child(ui.Point{})
	v.ctx.SetClip(r)
	v.effectsClip = &r
	defer func() { prev.Append(v.ctx.Commands()); v.ctx = prev; v.effectsClip = nil }()
	pad := min(v.style("sidebar", 0).Pixels("padding-left", 12), r.Width*.2)
	y := r.Y + 10
	h := v.height("nav", 33)
	if !compact && r.Height >= 290 {
		v.referenceText(rect(r.X+pad+2, y, r.Width-2*pad, 20), "WORKSPACE", "caption", 0, left)
		y += 25
	}
	entry := func(id ui.ID, label string, glyph, disclosure rune, selected bool) {
		if y+h > r.Y+r.Height {
			return
		}
		x := r.X + pad
		if disclosure == 0 && !compact {
			x += 13
		}
		b := rect(x, y, r.X+r.Width-x-pad, h)
		s := v.state(id, on(selected))
		v.add(id, b, v.binding("nav", s), nil)
		v.surface(b, "nav", s)
		if compact {
			v.referenceGlyph(b, glyph, "nav", s)
		} else {
			v.referenceGlyph(rect(b.X+5, b.Y, 24, b.Height), glyph, "nav", s)
			textWidth := b.Width - 39
			if disclosure != 0 {
				textWidth -= 19
				v.referenceSymbol(rect(b.X+b.Width-23, b.Y, 18, b.Height), disclosure, 10, v.style("muted", 0).RGBA("color"))
			}
			v.referenceText(rect(b.X+34, b.Y, textWidth, b.Height), label, "nav", s, left)
		}
		y += h + 2
	}
	disclosure := func(open bool) rune {
		if open {
			return icons.IconChevronDown
		}
		return icons.IconChevronRight
	}
	active := g.tabs.Selected()
	folder := icons.IconFolder
	if g.galleryOpen {
		folder = icons.IconFolderOpen
	}
	entry("gallery-nav", "Gallery", folder, disclosure(g.galleryOpen), false)
	if g.galleryOpen {
		entry("widgets-nav", "Widgets", cubeGlyph, 0, active == basics)
		entry("inputs-nav", "Input controls", icons.IconSliders, 0, active == inputs)
	}
	y += 9
	entry("components-nav", "Components", layersGlyph, disclosure(g.controlsOpen), false)
	if g.controlsOpen {
		entry("files-nav", "File samples", icons.IconTable, 0, active == files)
		entry("states-nav", "Control states", icons.IconCircleHalf, 0, active == states)
	}
}

// A trailing decoration and the caption can commute only when their clips
// do not overlap. Every command (including its clip) is still compared.
func sidebarPaintOrder(commands []ui.PaintCommand) []ui.PaintCommand {
	commands = slices.Clone(commands)
	for i := 0; i+1 < len(commands); i++ {
		a, b := commands[i], commands[i+1]
		if a.Type == ui.PaintText && a.FontPath == icons.FontIdentifier &&
			(a.Text == string(icons.IconChevronDown) || a.Text == string(icons.IconChevronRight)) &&
			b.Type == ui.PaintText && b.FontPath == "" && a.Clip != nil && b.Clip != nil &&
			a.Clip.Y == b.Clip.Y && a.Clip.Height == b.Clip.Height && b.Clip.X+b.Clip.Width <= a.Clip.X {
			commands[i], commands[i+1] = b, a
		}
	}
	return commands
}

func equalSidebarCommand(a, b ui.PaintCommand) bool { return reflect.DeepEqual(a, b) }
