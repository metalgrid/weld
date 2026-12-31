package sdl3

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"math"
)

var _ = Describe("Nine-slice corner coverage", func() {
	It("matches independent point tests for small, fractional and full button corners", func() {
		for _, size := range []int32{1, 5, 14, 31} {
			for _, radius := range []float64{0.25, 1.125, 7, 8.75, 15.5} {
				r := min(radius, float64(size)/2)
				last := float64(size) - r
				m := bitmapCorners{r, r, last, last, r}
				for y := range size {
					for x := range size {
						if (float64(x) >= r && float64(x+1) <= last) || (float64(y) >= r && float64(y+1) <= last) {
							continue
						}
						inside := 0
						for j := range 16 {
							py := float64(y) + (float64(j)+0.5)/16
							for i := range 16 {
								px := float64(x) + (float64(i)+0.5)/16
								if math.Hypot(px-min(last, max(r, px)), py-min(last, max(r, py))) <= r {
									inside++
								}
							}
						}
						Expect(m.coverage(x, y)).To(Equal(float64(inside)/256), "size %d, radius %g at %d,%d", size, r, x, y)
					}
				}
			}
		}
	})
})
