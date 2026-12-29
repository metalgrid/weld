package textcell

import (
	"math"
	"testing"

	"github.com/metalgrid/weld/ui"
)

func TestLimitHorizontal(t *testing.T) {
	for _, tc := range []struct {
		name     string
		x, right float32
		roundsUp bool
	}{
		{"rounded", 531.928894, 1823.596558, true},
		{"exact", 5, 15, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Caption{box: ui.Rect{X: tc.x, Width: 2000}}
			c.LimitHorizontal(tc.x, tc.right)
			want := tc.right - tc.x
			if tc.roundsUp {
				want = math.Nextafter32(want, 0)
			}
			if c.box.Width != want || c.box.X+c.box.Width > tc.right {
				t.Fatalf("box %+v: want width %v and right edge at most %v", c.box, want, tc.right)
			}
		})
	}
}
