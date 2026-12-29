package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism file table paint", func() {
	for _, palette := range []css.Theme{css.ThemeLight, css.ThemeDark} {
		It(fmt.Sprintf("matches the original layout and paint in palette %v", palette), func() {
			g, err := newGallery(testThemeDir, palette)
			Expect(err).NotTo(HaveOccurred())
			for _, width := range []float32{22.875, 324.875, 325, 325.125, 514.875, 515, 515.125, 663.25} {
				for _, clip := range []*ui.Rect{nil, new(rect(11.25, 27.125, width*.61, 93.25))} {
					for _, sortBy := range []int{0, 1, 3, 4} {
						for _, descending := range []bool{false, true} {
							g.sortBy, g.descending, g.selected = sortBy, descending, 2
							g.hover, g.press, g.focus, g.keyboard = "column-3", "column-3", "file-2", true
							bounds := rect(2.375, .75, width, 0)
							actual := galleryButtonView(g, clip, chromeMetrics)
							offset := ui.Point{X: .375, Y: .625}
							actual.ctx = actual.ctx.Child(offset)
							g.hits = nil
							bottom := actual.fileTable(bounds)
							hits := g.hits
							want := galleryButtonView(g, clip, chromeMetrics)
							want.ctx = want.ctx.Child(offset)
							g.hits = nil
							Expect(bottom).To(Equal(want.frozenFileTable(bounds)))
							Expect(actual.err).NotTo(HaveOccurred())
							Expect(want.err).NotTo(HaveOccurred())
							Expect(actual.ctx.Commands()).To(Equal(want.ctx.Commands()), "width %g, clip %v, sort %d, descending %t", width, clip, sortBy, descending)
							Expect(hits).To(HaveLen(len(g.hits)))
							for i, hit := range hits {
								Expect(hit.id).To(Equal(g.hits[i].id))
								Expect(hit.rect).To(Equal(g.hits[i].rect))
								Expect(hit.content).To(Equal(g.hits[i].content))
								Expect(hit.activate).NotTo(BeNil())
							}
						}
					}
				}
			}
		})
	}
})

// frozenFileTable pins f925893's actual gallery table. Its caption geometry
// intentionally ignores CSS alignment and padding, unlike the new painter.
func (v *galleryView) frozenFileTable(r ui.Rect) float32 {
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
		s := v.state(id, 0)
		v.add(id, b, v.binding("column", s), func() {
			if g.sortBy == c.key {
				g.descending = !g.descending
			} else {
				g.sortBy, g.descending = c.key, false
			}
		})
		v.surface(b, "column", s)
		label := inset(b, 8, 0)
		if g.sortBy == c.key && c.key != 0 {
			label.Width = max(0, label.Width-15)
			glyph := icons.IconChevronUp
			if g.descending {
				glyph = icons.IconChevronDown
			}
			v.referenceGlyph(rect(b.X+b.Width-23, b.Y, 16, b.Height), glyph, "muted", 0)
		}
		v.referenceText(label, c.name, "column", s, left)
		if x > inner.X {
			v.separator(rect(x, inner.Y, 1, headH))
		}
		x += c.width
	}
	for row, i := range ordered {
		y := inner.Y + headH + float32(row)*rowH
		b := rect(inner.X, y, inner.Width, rowH)
		id := ui.ID(fmt.Sprintf("file-%d", i))
		s := v.state(id, on(i == g.selected))
		v.add(id, b, v.binding("row", s), func() { g.selected = i; g.note(samples[i].name + " selected · " + samples[i].status) })
		v.surface(b, "row", s)
		v.separator(rect(inner.X, y, inner.Width, 1))
		x := inner.X
		for _, c := range columns {
			label := rect(x+8, y, c.width-12, rowH)
			file := samples[i]
			if c.key == 3 {
				v.referenceGlyph(rect(label.X, y, 16, rowH), file.symbol, file.skin, 0)
				label.X += 21
				label.Width = max(0, label.Width-21)
			}
			v.referenceText(label, c.value(i, file), "row", s, left)
			x += c.width
		}
	}
	return table.Y + table.Height
}
