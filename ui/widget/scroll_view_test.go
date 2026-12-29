package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("ScrollView offsets", func() {
	ginkgo.It("clamps each axis independently and drops disabled offsets", func() {
		v := NewScrollView("view", nil, DefaultStyle())
		content := ui.Size{Width: 250, Height: 400}
		port := ui.Size{Width: 100, Height: 125}
		v.setBounds(content, port)
		v.SetOffset(ui.Point{X: 90, Y: 300})
		Expect(v.Offset()).To(Equal(ui.Point{Y: 275}))
		v.SetAxes(ScrollBoth)
		v.setBounds(content, port)
		v.SetOffset(ui.Point{X: 200, Y: 85})
		Expect(v.Offset()).To(Equal(ui.Point{X: 150, Y: 85}))
		v.SetAxes(ScrollHorizontal)
		Expect(v.Offset()).To(Equal(ui.Point{X: 150}))
		v.setBounds(ui.Size{Width: 50}, port)
		Expect(v.Offset()).To(BeZero())
	})

	ginkgo.It("keeps valid offsets when the content and viewport shrink together", func() {
		v := NewScrollView("view", nil, DefaultStyle())
		v.setBounds(ui.Size{Height: 500}, ui.Size{Height: 300})
		v.SetOffset(ui.Point{Y: 175})
		v.setBounds(ui.Size{Height: 250}, ui.Size{Height: 50})
		Expect(v.Offset().Y).To(Equal(float32(175)))
	})

	ginkgo.It("moves only as far as necessary and aligns oversized targets at the start", func() {
		v := NewScrollView("view", nil, DefaultStyle())
		v.SetAxes(ScrollBoth)
		v.setBounds(ui.Size{Width: 300, Height: 500}, ui.Size{Width: 80, Height: 60})
		v.ScrollIntoView(ui.Rect{X: 75.5, Y: 100, Width: 12, Height: 10})
		Expect(v.Offset()).To(Equal(ui.Point{X: 7.5, Y: 50}))
		v.ScrollIntoView(ui.Rect{X: 15, Y: 80, Width: 10, Height: 5})
		Expect(v.Offset()).To(Equal(ui.Point{X: 7.5, Y: 50}))
		v.ScrollIntoView(ui.Rect{X: 3, Y: 75, Width: 5, Height: 100})
		Expect(v.Offset()).To(Equal(ui.Point{X: 3, Y: 75}))
		v.ScrollIntoView(ui.Rect{X: float32(math.NaN()), Y: 0, Width: 5, Height: 10})
		Expect(v.Offset()).To(Equal(ui.Point{X: 3, Y: 75}))
	})
})
