package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

func (v *galleryView) choices(r ui.Rect, gap float32) float32 {
	g := v.g
	type choice struct {
		target  ui.Element
		label   string
		checked bool
	}
	groups := [...]struct {
		class         string
		activationKey ui.Key
		items         [3]choice
	}{
		{class: "check", activationKey: "Space"},
		{class: "radio"},
		{class: "switch"},
	}
	for i, label := range [...]string{"Option A", "Option B", "Option C"} {
		checkOn, switchOn := g.checks[i].Checked(), g.switches[i].Checked()
		checkLabel, switchLabel := "Unchecked", "Off"
		if checkOn {
			checkLabel = "Checked"
		}
		if switchOn {
			switchLabel = "On"
		}
		if i == 2 {
			checkLabel, switchLabel = "Disabled", "Disabled"
		}
		radio := g.radios[i]
		groups[0].items[i] = choice{g.checkboxes[i], checkLabel, checkOn}
		groups[1].items[i] = choice{radio, label, g.radio.Selected() == radio.ID()}
		groups[2].items[i] = choice{g.switchControls[i], switchLabel, switchOn}
	}
	cols := 3
	if r.Width < 280 {
		cols = 2
	}
	row := min(64, max(24, v.style("check", 0).Pixels("min-height", 28)))
	block := row * 3
	w := max(0, (r.Width-gap*float32(cols-1))/float32(cols))
	for i, group := range groups {
		x, y := r.X+float32(i%cols)*(w+gap), r.Y+float32(i/cols)*(block+gap)
		if i%cols != 0 {
			v.separator(rect(x-gap/2, y+5, 1, block-10))
		}
		for j, item := range group.items {
			v.choice(rect(x+2, y+float32(j)*row, w-4, row), item.target, group.class, item.label, group.activationKey, item.checked)
		}
	}
	rows := (len(groups) + cols - 1) / cols
	return r.Y + float32(rows)*block + float32(rows-1)*gap
}

func (v *galleryView) choice(r ui.Rect, target ui.Element, class, label string, activationKey ui.Key, selected bool) {
	base := on(selected)
	if (*ui.EventContext)(nil).IsDisabled(target) {
		base |= disabled
	} else {
		v.addElement(r, target, activationKey)
	}
	s := v.state(target.ID(), base)
	style := v.style(class, s)
	h := min(r.Height, style.Pixels("height", 18))
	w := min(r.Width, style.Pixels("width", 18))
	b := rect(r.X, r.Y+(r.Height-h)/2, w, h)
	v.surface(b, class, s)
	mark := v.binding(class, s).Slots(presentation.Mark)
	c := mark.RGBA("background-color")
	switch class {
	case "check":
		if s&checked != 0 {
			v.symbol(b, icons.IconCheck, min(12, h*.63), c)
		}
	case "radio":
		if s&checked != 0 {
			dot := min(w, h) * .47
			v.flat(rect(b.X+(w-dot)/2, b.Y+(h-dot)/2, dot, dot), c, dot/2)
		}
	case "switch":
		dot := max(0, min(w, h)-4)
		x := b.X + 2
		if s&checked != 0 {
			x = b.X + w - dot - 2
		}
		v.flat(rect(x, b.Y+(h-dot)/2, dot, dot), c, dot/2)
	}
	v.text(rect(r.X+w+9, r.Y, r.Width-w-9, r.Height), label, class, s, left)
}

func (v *galleryView) valueControls(r ui.Rect) float32 {
	g := v.g
	value := g.slider.Value()
	buttonH := min(34, v.height("input", 36))
	lineH := min(24, v.height("track", 7))
	thumbH := min(buttonH, v.height("thumb", 16))
	numberW := min(117, r.Width*.42)
	buttonW := min(32, numberW*.28)
	bounds := rect(r.X, r.Y, r.Width-numberW-13, buttonH)
	v.add(level, bounds, nil)
	track := rect(bounds.X+thumbH/2, r.Y+(buttonH-lineH)/2, bounds.Width-thumbH, lineH)
	g.levelTrack = track
	s := v.state(level, 0)
	v.surface(track, "track", s)
	v.fill(track, "track", s, value/100)
	x := track.X + track.Width*value/100
	v.surface(rect(x-thumbH/2, r.Y+(buttonH-thumbH)/2, thumbH, thumbH), "thumb", s)
	adjust := func(delta float32) { g.slider.SetValue(min(100, max(0, g.slider.Value()+delta))) }
	x = r.X + r.Width - numberW
	v.button(rect(x, r.Y, buttonW, buttonH), "level-down", "button", "", icons.IconMinus, 0, func() { adjust(-5) })
	v.text(rect(x+buttonW, r.Y, numberW-2*buttonW, buttonH), fmt.Sprintf("%.0f%%", value), "title", 0, center)
	v.button(rect(x+numberW-buttonW, r.Y, buttonW, buttonH), "level-up", "button", "", icons.IconPlus, 0, func() { adjust(5) })
	progressH := min(28, v.height("progress", 13))
	b := rect(r.X, r.Y+buttonH+9, r.Width-48, progressH)
	v.surface(b, "progress", 0)
	v.fill(b, "progress", 0, value/100)
	v.text(rect(r.X+r.Width-40, b.Y-4, 40, b.Height+8), fmt.Sprintf("%.0f%%", value), "muted", 0, right)
	return b.Y + b.Height
}

func (v *galleryView) fill(b ui.Rect, class string, state visualState, fraction float32) {
	v.surfacePainter().Fill(inset(b, 1, 1), v.binding(class, state).Fill(), fraction)
}

type fileSample struct {
	name, kind, status, date, skin string
	symbol                         rune
}

var samples = [...]fileSample{
	{"Aster", "Document", "Ready", "2026-02-18 10:24", "ready", icons.IconSuccess},
	{"Cirrus", "Image", "Syncing", "2026-02-18 10:26", "syncing", reloadGlyph},
	{"Fjord", "Dataset", "Paused", "2026-02-18 10:11", "paused", pauseGlyph},
	{"Meridian", "Archive", "Error", "2026-02-18 09:58", "error", icons.IconError},
}

func (v *galleryView) fileTable(r ui.Rect) float32 {
	g := v.g
	rowH, headH := v.height("row", 30), v.height("column", 30)
	table := rect(r.X, r.Y, r.Width, headH+float32(len(samples))*rowH+2)
	v.surface(table, "table", 0)
	inner := inset(table, 1, 1)
	type column struct {
		name  string
		key   int
		width float32
		value func(int, fileSample) string
	}
	columns := []column{
		{"#", 0, 34, func(i int, _ fileSample) string { return strconv.Itoa(i + 1) }},
		{"Name", 1, 0, func(_ int, f fileSample) string { return f.name }},
		{"Type", 2, 0, func(_ int, f fileSample) string { return f.kind }},
		{"Status", 3, 0, func(_ int, f fileSample) string { return f.status }},
		{"Modified", 4, 0, func(_ int, f fileSample) string { return f.date }},
	}
	switch {
	case r.Width >= 515:
		columns[2].width, columns[3].width, columns[4].width = r.Width*.19, r.Width*.21, r.Width*.27
	case r.Width >= 325:
		columns = columns[:4]
		columns[2].width, columns[3].width = r.Width*.24, r.Width*.32
	default:
		columns = []column{columns[1], columns[3]}
		columns[1].width = r.Width * .47
	}
	remaining := inner.Width
	for _, c := range columns {
		remaining -= c.width
	}
	for i := range columns {
		if columns[i].width == 0 {
			columns[i].width = max(0, remaining)
		}
	}
	ordered := []int{0, 1, 2, 3}
	if g.sortBy != 0 {
		value := [...]func(fileSample) string{nil, func(f fileSample) string { return f.name }, func(f fileSample) string { return f.kind }, func(f fileSample) string { return f.status }, func(f fileSample) string { return f.date }}[g.sortBy]
		slices.SortStableFunc(ordered, func(a, b int) int { return cmp.Compare(value(samples[a]), value(samples[b])) })
	}
	if g.descending {
		slices.Reverse(ordered)
	}
	x := inner.X
	for _, c := range columns {
		b := rect(x, inner.Y, c.width, headH)
		id := ui.ID(fmt.Sprintf("column-%d", c.key))
		v.add(id, b, func() {
			if g.sortBy == c.key {
				g.descending = !g.descending
			} else {
				g.sortBy, g.descending = c.key, false
			}
		})
		s := v.state(id, 0)
		v.surface(b, "column", s)
		label := inset(b, 8, 0)
		if g.sortBy == c.key && c.key != 0 {
			label.Width = max(0, label.Width-15)
			glyph := icons.IconChevronUp
			if g.descending {
				glyph = icons.IconChevronDown
			}
			v.glyph(rect(b.X+b.Width-23, b.Y, 16, b.Height), glyph, "muted", 0)
		}
		v.text(label, c.name, "column", s, left)
		if x > inner.X {
			v.separator(rect(x, inner.Y, 1, headH))
		}
		x += c.width
	}
	for row, i := range ordered {
		y := inner.Y + headH + float32(row)*rowH
		b := rect(inner.X, y, inner.Width, rowH)
		id := ui.ID(fmt.Sprintf("file-%d", i))
		v.add(id, b, func() { g.selected = i; g.note(samples[i].name + " selected · " + samples[i].status) })
		s := v.state(id, on(i == g.selected))
		v.surface(b, "row", s)
		v.separator(rect(inner.X, y, inner.Width, 1))
		x := inner.X
		for _, c := range columns {
			label := rect(x+8, y, c.width-12, rowH)
			file := samples[i]
			if c.key == 3 {
				v.glyph(rect(label.X, y, 16, rowH), file.symbol, file.skin, 0)
				label.X += 21
				label.Width = max(0, label.Width-21)
			}
			v.text(label, c.value(i, file), "row", s, left)
			x += c.width
		}
	}
	return table.Y + table.Height
}
