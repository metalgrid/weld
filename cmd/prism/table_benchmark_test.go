package main

import (
	"fmt"
	"testing"

	"github.com/metalgrid/weld/internal/css"
)

func BenchmarkPrismFileTable(b *testing.B) {
	for _, width := range []float32{324.875, 325, 515} {
		b.Run(fmt.Sprint(width), func(b *testing.B) {
			g, err := newGallery(testThemeDir, css.ThemeLight)
			if err != nil {
				b.Fatal(err)
			}
			g.sortBy, g.descending, g.selected = 3, true, 2
			bounds := rect(2.375, .75, width, 0)
			clip := rect(11.25, 27.125, width*.61, 93.25)
			b.ReportAllocs()
			for b.Loop() {
				g.hits = g.hits[:0]
				v := galleryButtonView(g, &clip, chromeMetrics)
				v.fileTable(bounds)
				if v.err != nil {
					b.Fatal(v.err)
				}
			}
		})
	}
}
