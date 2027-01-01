package widget

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing/fstest"

	"github.com/metalgrid/weld/ui"
	"github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("AnimatedImage widget", func() {
	ginkgo.It("keeps its ID and uses the static image fit, alignment, filter and cover clip", func() {
		frame := image.NewPaletted(image.Rect(0, 0, 80, 40), color.Palette{color.Black, color.White})
		var encoded bytes.Buffer
		Expect(gif.EncodeAll(&encoded, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{8, 19}})).To(Succeed())
		animation, err := ui.LoadAnimationFS(fstest.MapFS{"test.gif": {Data: encoded.Bytes()}}, "test.gif")
		Expect(err).NotTo(HaveOccurred())
		picture := NewAnimatedImage("animated", animation)
		Expect(picture.ID()).To(Equal(ui.ID("animated")))
		Expect(picture.HandleEvent(nil, ui.Event{Type: ui.EventPointerDown})).To(BeFalse())
		ctx := ui.NewPaintContext(ui.Point{})
		picture.Paint(ctx)
		Expect(ctx.Commands()).To(BeEmpty())
		Expect(picture.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 100}})).To(Equal(ui.Size{Width: 80, Height: 40}))
		picture.Paint(ctx)
		Expect(ctx.Commands()[0].Image.Filter).To(Equal(ui.FilterLinear))

		picture.SetFit(ImageCover)
		picture.SetAlignment(ImageBottomRight)
		picture.SetFilter(ui.FilterNearest)
		box := ui.Size{Width: 40, Height: 50}
		Expect(picture.Layout(nil, ui.Constraints{Min: box, Max: box})).To(Equal(box))
		parent := ui.NewPaintContext(ui.Point{X: 20, Y: 30})
		parent.SetClip(ui.Rect{X: 15, Y: 3, Width: 80, Height: 75})
		child := parent.Child(ui.Point{X: 5, Y: 9})
		picture.Paint(child)
		Expect(child.Commands()).To(HaveLen(1))
		draw := child.Commands()[0]
		Expect(draw.Type).To(Equal(ui.PaintImage))
		Expect(draw.Rect).To(Equal(ui.Rect{X: -35, Y: 39, Width: 100, Height: 50}))
		Expect(draw.Clip).NotTo(BeNil())
		Expect(*draw.Clip).To(Equal(ui.Rect{X: 35, Y: 39, Width: 30, Height: 50}))
		Expect(draw.Image.Filter).To(Equal(ui.FilterNearest))
		Expect(draw.Image.Image.Size()).To(Equal(image.Pt(80, 40)))
	})

	ginkgo.It("rejects an invalid animation and records no command", func() {
		picture := NewAnimatedImage("missing", ui.Animation{})
		_, err := picture.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 100}})
		Expect(err).To(MatchError(ContainSubstring("invalid image")))
		ctx := ui.NewPaintContext(ui.Point{})
		picture.Paint(ctx)
		Expect(ctx.Commands()).To(BeEmpty())
	})
})
