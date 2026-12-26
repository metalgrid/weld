package main

import (
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
)

type sidebarButtons struct {
	gallery, widgets, inputs, components, files, states navButton
	folderGlyph                                         rune
}

type navButton struct {
	actionButton
	caption string
}

func newNavButton(id ui.ID, class, caption string, glyph rune, activate func()) navButton {
	button := newIconButton(id, class, caption, glyph, activate)
	button.iconOnlyUsesHostPadding = true
	return navButton{actionButton: button, caption: caption}
}

func (g *gallery) initSidebar() {
	g.sidebar = sidebarButtons{
		folderGlyph: icons.IconFolderOpen,
		gallery:     newNavButton("gallery-nav", "nav-group", "Gallery", icons.IconFolderOpen, func() { g.galleryOpen = !g.galleryOpen }),
		widgets:     newNavButton("widgets-nav", "nav", "Widgets", cubeGlyph, func() { g.selectTab(basics) }),
		inputs:      newNavButton("inputs-nav", "nav", "Input controls", icons.IconSliders, func() { g.selectTab(inputs) }),
		components:  newNavButton("components-nav", "nav-group", "Components", layersGlyph, func() { g.controlsOpen = !g.controlsOpen }),
		files:       newNavButton("files-nav", "nav", "File samples", icons.IconTable, func() { g.selectTab(files) }),
		states:      newNavButton("states-nav", "nav", "Control states", icons.IconCircleHalf, func() { g.selectTab(states) }),
	}
}

func (v *galleryView) sidebar(r ui.Rect, compact bool) {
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
		v.text(rect(r.X+pad+2, y, r.Width-2*pad, 20), "WORKSPACE", "caption", 0, left)
		y += 25
	}
	entry := func(button navButton, disclosure rune, selected bool) {
		if y+h > r.Y+r.Height {
			return
		}
		x := r.X + pad
		if disclosure == 0 && !compact {
			x += 13
		}
		b := rect(x, y, r.X+r.Width-x-pad, h)
		caption := button.caption
		if compact {
			caption = ""
		}
		button.SetText(caption)
		v.actionButton(b, button.actionButton, selected)
		if !compact && disclosure != 0 && valid(b) && v.err == nil {
			// A decoration within the group Button's one hit cell, not a control.
			v.symbol(rect(b.X+b.Width-23, b.Y, 18, b.Height), disclosure, 10, v.style("muted", 0).RGBA("color"))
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
	if folder != g.sidebar.folderGlyph {
		g.sidebar.gallery.SetIcon(icons.FontIdentifier, folder)
		g.sidebar.folderGlyph = folder
	}
	entry(g.sidebar.gallery, disclosure(g.galleryOpen), false)
	if g.galleryOpen {
		entry(g.sidebar.widgets, 0, active == basics)
		entry(g.sidebar.inputs, 0, active == inputs)
	}
	y += 9
	entry(g.sidebar.components, disclosure(g.controlsOpen), false)
	if g.controlsOpen {
		entry(g.sidebar.files, 0, active == files)
		entry(g.sidebar.states, 0, active == states)
	}
}
