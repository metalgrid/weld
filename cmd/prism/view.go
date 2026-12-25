package main

import (
	"fmt"
	"strings"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	gemGlyph    = '\uf3a5'
	cubeGlyph   = '\uf1b2'
	layersGlyph = '\uf5fd'
	reloadGlyph = '\uf2f1'
	resetGlyph  = '\uf2ea'
	pauseGlyph  = '\uf28b'
)

type galleryView struct {
	*painter
	g       *gallery
	content bool
}

func (g *gallery) frame(size ui.Size, measure ui.TextMeasurer, shape ui.TextShaper) ([]ui.PaintCommand, error) {
	p := &painter{
		styledFrame: g.theme.current(), ctx: ui.NewPaintContext(ui.Point{}),
		layout: ui.LayoutContext{Measure: measure, Shape: shape}, measured: make(map[textKey]ui.Size),
	}
	v := galleryView{painter: p, g: g}
	if v.draw(size) {
		p.ctx = ui.NewPaintContext(ui.Point{})
		p.fontCount = 0
		v.draw(size)
	}
	g.paintContext = p.ctx
	if p.err != nil {
		return nil, fmt.Errorf("prism: lay out gallery: %w", p.err)
	}
	return p.ctx.Commands(), nil
}

// draw returns true if a resize or content change required a scroll clamp.
func (v *galleryView) draw(size ui.Size) bool {
	g := v.g
	g.hits = g.hits[:0]
	w, h := size.Width, size.Height
	root := rect(0, 0, w, h)
	v.surface(root, "window", 0)
	headH, toolH := v.height("header", 47), v.height("toolbar", 44)
	footH := v.height("statusbar", 34)
	chromeBottom := headH + toolH
	footY := max(chromeBottom, h-footH)
	mainH := max(0, footY-chromeBottom)
	panelGap := min(w*.1, 25, v.style("window", 0).Pixels("gap", 11))
	side := v.style("sidebar", 0)
	sideW := min(w*.28, side.Pixels("width", 192))
	if w < 660 {
		sideW = min(side.Pixels("min-width", 54), w*.16)
	}
	if w < 370 {
		sideW = 0
	}
	v.header(rect(0, 0, w, headH))
	v.toolbar(rect(0, headH, w, toolH))
	if sideW > 0 && mainH > 0 {
		v.sidebar(rect(0, chromeBottom, sideW, mainH), w < 660)
	}
	panel := rect(sideW+panelGap, chromeBottom+panelGap, w-sideW-2*panelGap, mainH-2*panelGap)
	v.surface(panel, "panel", 0)
	tabH := v.height("tab", 36)
	if valid(panel) {
		v.tabs(rect(panel.X+1, panel.Y+1, panel.Width-2, min(tabH, panel.Height-1)))
	}
	g.body = rect(panel.X+2, panel.Y+tabH, panel.Width-4, panel.Height-tabH-3)
	v.content = true
	rootCtx := v.ctx
	g.maxScroll = 0
	if valid(g.body) {
		v.ctx = rootCtx.Child(ui.Point{})
		v.ctx.SetClip(g.body)
		v.effectsClip = &g.body
		pad := min(v.style("panel", 0).Pixels("padding-left", 14), g.body.Width*.12)
		content := rect(g.body.X+pad, g.body.Y-g.scroll, g.body.Width-2*pad, 0)
		gap := v.panelGap()
		content.Y += gap
		end := v.page(content, gap)
		g.maxScroll = max(0, end+g.scroll+gap-(g.body.Y+g.body.Height))
		rootCtx.Append(v.ctx.Commands())
		v.ctx = rootCtx
		v.effectsClip = nil
		if g.scrollbar() {
			track := rect(g.body.X+g.body.Width-5, g.body.Y+5, 3, g.body.Height-10)
			thumbH := track.Height * g.body.Height / (g.body.Height + g.maxScroll)
			v.flat(rect(track.X, track.Y+(track.Height-thumbH)*min(g.scroll, g.maxScroll)/g.maxScroll, track.Width, thumbH),
				v.style("line", 0).RGBA("background-color"), 1.5)
		}
	}
	v.content = false
	v.footer(rect(0, footY, w, h-footY))
	if g.scroll > g.maxScroll {
		g.scroll = g.maxScroll
		return true
	}
	return false
}

func (g *gallery) scrollbar() bool { return g.maxScroll > 0 && g.body.Height > 24 }

func (v *galleryView) panelGap() float32 {
	gap := min(32, v.style("panel", 0).Pixels("gap", 12))
	if v.g.body.Height < 330 {
		gap *= .72
	}
	return gap
}

func (v *galleryView) height(class string, fallback float32) float32 {
	return min(150, max(1, v.style(class, 0).Pixels("height", fallback)))
}

func (v *galleryView) add(id ui.ID, r ui.Rect, action func()) {
	if valid(r) {
		v.g.hits = append(v.g.hits, hit{id, r, v.content, action})
	}
}

func (v *galleryView) state(id ui.ID, base visualState) visualState {
	if base&disabled != 0 {
		return base
	}
	if id == v.g.focus && (v.g.keyboard || v.g.editors[id] != nil) {
		base |= focused
	}
	if id == v.g.hover {
		base |= hovered
		if id == v.g.press {
			base |= pressed
		}
	}
	return base
}

func on(value bool) visualState {
	if value {
		return checked
	}
	return 0
}

func (v *galleryView) button(r ui.Rect, id ui.ID, class, label string, glyph rune, base visualState, action func()) {
	if base&disabled == 0 {
		v.add(id, r, action)
	}
	s := v.state(id, base)
	v.surface(r, class, s)
	inner := inset(r, 5, 0)
	if glyph != 0 && label == "" {
		v.glyph(inner, glyph, class, s)
		return
	}
	a := center
	if glyph != 0 && inner.Width > 30 {
		v.glyph(rect(inner.X+2, inner.Y, 21, inner.Height), glyph, class, s)
		inner = rect(inner.X+28, inner.Y, inner.Width-28, inner.Height)
		a = left
	}
	v.text(inner, label, class, s, a)
}

func (v *galleryView) header(r ui.Rect) {
	v.surface(r, "header", 0)
	s := v.style("prism", 0)
	badgeW, badgeH := min(34, s.Pixels("width", 26)), min(r.Height-4, s.Pixels("height", 26))
	pad := min(22, v.style("header", 0).Pixels("padding-left", 14))
	badge := rect(pad, r.Y+(r.Height-badgeH)/2, badgeW, badgeH)
	v.surface(badge, "prism", 0)
	v.symbol(badge, gemGlyph, 16, s.RGBA("color"))
	x := badge.X + badge.Width + 12
	v.text(rect(x, r.Y, r.Width-x-12, r.Height), "Weld — Widget gallery", "title", 0, left)
	if r.Width >= 490 {
		v.text(rect(r.Width-182, r.Y, 166, r.Height), "P R I S M   /   G A L L E R Y", "caption", 0, right)
	}
	v.separator(rect(0, r.Y+r.Height-1, r.Width, 1))
}

func (v *galleryView) toolbar(r ui.Rect) {
	v.surface(r, "toolbar", 0)
	h := min(r.Height-6, v.height("button", 34))
	y := r.Y + (r.Height-h)/2
	compact := r.Width < 390
	bw, tw := float32(90), float32(100)
	reload, reset, theme := "Reload", "Reset", "Light"
	if v.ActiveTheme() == css.ThemeDark {
		theme = "Dark"
	}
	if compact {
		bw, tw, reload, reset, theme = 36, 36, "", "", ""
	}
	v.button(rect(12, y, min(bw, (r.Width-40)/3), h), "reload", "button", reload, reloadGlyph, 0, v.g.reloadTheme)
	v.button(rect(19+bw, y, min(bw, (r.Width-40)/3), h), "reset", "button", reset, resetGlyph, 0, v.g.reset)
	v.button(rect(r.Width-tw-12, y, tw, h), "theme", "button", theme, icons.IconCircleHalf, 0, v.g.switchTheme)
	if r.Width >= 610 {
		v.separator(rect(220, y+5, 1, h-10))
		v.text(rect(233, y, r.Width-tw-260, h), "Widget samples", "muted", 0, left)
	}
	v.separator(rect(0, r.Y+r.Height-1, r.Width, 1))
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
	entry := func(id ui.ID, label string, glyph, disclosure rune, selected bool, action func()) {
		if y+h > r.Y+r.Height {
			return
		}
		x := r.X + pad
		if disclosure == 0 && !compact {
			x += 13
		}
		b := rect(x, y, r.X+r.Width-x-pad, h)
		v.add(id, b, action)
		s := v.state(id, on(selected))
		v.surface(b, "nav", s)
		if compact {
			v.glyph(b, glyph, "nav", s)
		} else {
			v.glyph(rect(b.X+5, b.Y, 24, b.Height), glyph, "nav", s)
			textWidth := b.Width - 39
			if disclosure != 0 {
				textWidth -= 19
				v.symbol(rect(b.X+b.Width-23, b.Y, 18, b.Height), disclosure, 10, v.style("muted", 0).RGBA("color"))
			}
			v.text(rect(b.X+34, b.Y, textWidth, b.Height), label, "nav", s, left)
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
	entry("gallery-nav", "Gallery", folder, disclosure(g.galleryOpen), false, func() { g.galleryOpen = !g.galleryOpen })
	if g.galleryOpen {
		entry("widgets-nav", "Widgets", cubeGlyph, 0, active == basics, func() { g.selectTab(basics) })
		entry("inputs-nav", "Input controls", icons.IconSliders, 0, active == inputs, func() { g.selectTab(inputs) })
	}
	y += 9
	entry("components-nav", "Components", layersGlyph, disclosure(g.controlsOpen), false, func() { g.controlsOpen = !g.controlsOpen })
	if g.controlsOpen {
		entry("files-nav", "File samples", icons.IconTable, 0, active == files, func() { g.selectTab(files) })
		entry("states-nav", "Control states", icons.IconCircleHalf, 0, active == states, func() { g.selectTab(states) })
	}
}

func (v *galleryView) tabs(r ui.Rect) {
	g := v.g
	tabs := [...]struct {
		id   ui.ID
		text string
	}{
		{basics, "Basics"}, {inputs, "Inputs"}, {files, "Data"}, {states, "States"},
	}
	w := min(v.style("tab", 0).Pixels("width", 106), max(0, (r.Width-16)/float32(len(tabs))))
	v.separator(rect(r.X, r.Y+r.Height-1, r.Width, 1))
	for i, t := range tabs {
		x := r.X + 8 + float32(i)*w
		b := rect(x, r.Y+2, w-2, r.Height-2)
		id := "tab-" + t.id
		s := v.state(id, on(t.id == g.tabs.Selected()))
		v.add(id, b, func() { g.selectTab(t.id) })
		v.surface(b, "tab", s)
		v.text(inset(b, 3, 0), t.text, "tab", s, center)
		if s&checked != 0 {
			c := v.binding("tab", s).Slots(presentation.Fill).RGBA("background-color")
			v.flat(rect(b.X+5, b.Y+b.Height-3, b.Width-10, 3), c, 1.5)
		}
	}
}

func (v *galleryView) footer(r ui.Rect) {
	if !valid(r) {
		return
	}
	g := v.g
	v.surface(r, "statusbar", 0)
	v.separator(rect(r.X, r.Y, r.Width, 1))
	v.glyph(rect(11, r.Y, 20, r.Height), icons.IconInfo, "icon", 0)
	items := "4 files · 1 selected"
	if r.Width < 360 {
		items = "4 files"
	}
	infoW := min(170, r.Width*.43)
	v.text(rect(36, r.Y, infoW-36, r.Height), items, "statusbar", 0, left)
	end := r.Width - 10
	if r.Width >= 370 {
		backend := strings.ToUpper(g.backend)
		if backend == "" {
			backend = "WELD"
		}
		v.text(rect(end-86, r.Y, 83, r.Height), backend, "caption", 0, right)
		end -= 92
		v.separator(rect(end, r.Y+8, 1, r.Height-16))
	}
	end -= 9
	statusClass, symbol := "statusbar", icons.IconCheck
	if g.problem {
		statusClass, symbol = "error", icons.IconError
	}
	statusW := min(end-infoW, 28+v.measure(g.message, "", v.textSize(v.style(statusClass, 0), 14)).Width)
	if statusW >= 30 && end-infoW >= 84 {
		x := end - statusW
		v.glyph(rect(x+4, r.Y, 18, r.Height), symbol, statusClass, 0)
		v.text(rect(x+28, r.Y, statusW-28, r.Height), g.message, statusClass, 0, right)
	}
}

func (v *galleryView) page(r ui.Rect, gap float32) float32 {
	switch v.g.tabs.Selected() {
	case inputs:
		r.Y = v.section(r, "TEXT ENTRY", "Native keyboard and IME")
		r.Y = v.fields(r) + gap
		r.Y = v.section(r, "VALUE CONTROLS", "Drag the slider or use arrow keys")
		return v.valueControls(r)
	case files:
		r.Y = v.section(r, "SAMPLE FILES", "Choose a row · sort by column")
		return v.fileTable(r)
	case states:
		r.Y = v.section(r, "BUTTON STATES", "Pointer and keyboard activation")
		r.Y = v.actions(r, gap) + gap
		r.Y = v.section(r, "SELECTION STATES", "Checkboxes, radios and switches")
		return v.choices(r, gap)
	default:
		r.Y = v.section(r, "INTERACTION", "Live controls")
		r.Y = v.actions(r, gap) + gap
		r.Y = v.fields(r) + gap
		r.Y = v.choices(r, gap) + gap
		v.separator(rect(r.X, r.Y, r.Width, 1))
		r.Y += gap
		r.Y = v.valueControls(r) + gap
		r.Y = v.section(r, "SAMPLE FILES", "4 entries")
		return v.fileTable(r)
	}
}

func (v *galleryView) section(r ui.Rect, label, detail string) float32 {
	h := max(20, v.textSize(v.style("caption", 0), 14)+8)
	v.text(rect(r.X+1, r.Y, r.Width*.58, h), label, "caption", 0, left)
	if r.Width > 360 {
		v.text(rect(r.X+r.Width*.50, r.Y, r.Width*.5-1, h), detail, "muted", 0, right)
	}
	return r.Y + h + 4
}

func (v *galleryView) actions(r ui.Rect, gap float32) float32 {
	cols := 4
	if r.Width < 365 {
		cols = 2
	}
	w := max(0, (r.Width-gap*float32(cols-1))/float32(cols))
	h := v.height("primary", 38)
	for i, b := range [...]struct {
		id           ui.ID
		class, label string
		state        visualState
	}{
		{"primary", "primary", "Primary", 0}, {"secondary", "button", "Secondary", 0},
		{"disabled-button", "button", "Disabled", disabled}, {"latched", "button", "Toggle", on(v.g.latched)},
	} {
		x, y := r.X+float32(i%cols)*(w+gap), r.Y+float32(i/cols)*(h+gap)
		v.button(rect(x, y, w, h), b.id, b.class, b.label, 0, b.state, func() { v.g.buttonAction(b.id) })
	}
	return r.Y + float32(4/cols)*h + float32(4/cols-1)*gap
}

func (v *galleryView) fields(r ui.Rect) float32 {
	gap := v.panelGap()
	w, h := (r.Width-gap)/2, v.height("input", 36)
	for i, id := range [...]ui.ID{"sample", "editor"} {
		b := rect(r.X+float32(i)*(w+gap), r.Y, w, h)
		v.add(id, b, nil)
		v.editor(id, b)
	}
	return r.Y + h
}

func (v *galleryView) editor(id ui.ID, r ui.Rect) {
	if !valid(r) {
		return
	}
	g := v.g
	s := v.state(id, 0)
	v.surface(r, "input", s)
	style := v.style("input", s)
	ed := g.editors[id]
	// The reusable input owns composition, grapheme edits, shaping, and the
	// platform caret area; the surrounding well is painted from Prism CSS.
	font := v.textSize(style, 14)
	in := widget.Style{TextColor: style.RGBA("color"), FontSize: font,
		Padding: min(r.Width/3, style.Pixels("padding-left", 9), max(0, (r.Height-font*1.35)/2))}
	if ed.box == nil {
		ed.box = widget.NewInputBox(id, ed.text, widget.DefaultStyle(), nil)
		ed.box.SetPlaceholder("Type here")
	}
	if ed.style != in {
		// Update the same widget so restyling cannot discard its preedit.
		c := in.TextColor
		ed.box.SetInlineStyle(fmt.Sprintf("color: #%02x%02x%02x%02x; font-size: %gpx; padding: %gpx; background-color: transparent; selection-color: transparent;",
			c.R, c.G, c.B, c.A, in.FontSize, in.Padding))
		ed.style = in
	}
	ed.box.SetStateMetadata(ui.StateMetadata{Focus: g.focus == id})
	dim := ui.Size{Width: r.Width, Height: r.Height}
	if _, err := ed.box.Layout(&v.layout, ui.Constraints{Min: dim, Max: dim}); err != nil {
		v.err = err
		return
	}
	ctx := v.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	ed.box.Paint(ctx)
	v.ctx.Append(ctx.Commands())
}
