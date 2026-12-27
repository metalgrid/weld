package widget

import (
	"image"
	"math"

	"github.com/metalgrid/weld/ui"
	"github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Image widget", func() {
	var source ui.Image
	var widget *Image

	loadImage := func(width, height int) ui.Image {
		img, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, width, height)))
		Expect(err).NotTo(HaveOccurred())
		return img
	}
	fixed := func(width, height float32) ui.Constraints {
		size := ui.Size{Width: width, Height: height}
		return ui.Constraints{Min: size, Max: size}
	}
	onlyDraw := func(context *ui.PaintContext, img ui.Image, filter ui.ImageFilter) ui.PaintCommand {
		widget.Paint(context)
		commands := context.Commands()
		Expect(commands).To(HaveLen(1))
		command := commands[0]
		Expect(command.Type).To(Equal(ui.PaintImage))
		Expect(command.Image).NotTo(BeNil())
		Expect(command.Image.Image == img).To(BeTrue())
		Expect(command.Image.Filter).To(Equal(filter))
		return command
	}

	ginkgo.BeforeEach(func() {
		source = loadImage(80, 40)
		widget = NewImage("photo", source)
	})

	ginkgo.It("has a stable ID, ignores input, and is blank before layout", func() {
		Expect(widget.ID()).To(Equal(ui.ID("photo")))
		Expect(widget.HandleEvent(nil, ui.Event{Type: ui.EventPointerDown, Target: widget.ID()})).To(BeFalse())
		context := ui.NewPaintContext(ui.Point{})
		widget.Paint(context)
		Expect(context.Commands()).To(BeEmpty())
	})

	ginkgo.It("uses the source region's intrinsic size with linear filtering", func() {
		region, err := source.Region(image.Rect(4, 6, 32, 23))
		Expect(err).NotTo(HaveOccurred())
		widget.SetImage(region)
		maxSize := ui.Size{Width: float32(math.Inf(1)), Height: 100}
		Expect(widget.Layout(nil, ui.Constraints{Max: maxSize})).To(Equal(ui.Size{Width: 28, Height: 17}))
		draw := onlyDraw(ui.NewPaintContext(ui.Point{}), region, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{Width: 28, Height: 17}))
		Expect(draw.Clip).To(BeNil())
	})

	ginkgo.It("contains and centers in differently constrained boxes on resize", func() {
		Expect(widget.Layout(nil, ui.Constraints{Max: ui.Size{Width: 50, Height: 40}})).To(Equal(ui.Size{Width: 50, Height: 40}))
		draw := onlyDraw(ui.NewPaintContext(ui.Point{X: 3, Y: 4}), source, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{X: 3, Y: 11.5, Width: 50, Height: 25}))
		Expect(draw.Clip).To(BeNil())

		Expect(widget.Layout(nil, fixed(96, 24))).To(Equal(ui.Size{Width: 96, Height: 24}))
		draw = onlyDraw(ui.NewPaintContext(ui.Point{}), source, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{X: 24, Width: 48, Height: 24}))
	})

	ginkgo.It("covers by clipping the full scaled destination without changing the parent clip", func() {
		widget.SetFit(ImageCover)
		widget.SetAlignment(ImageBottomRight)
		widget.SetFilter(ui.FilterNearest)
		Expect(widget.Layout(nil, fixed(40, 50))).To(Equal(ui.Size{Width: 40, Height: 50}))

		parent := ui.NewPaintContext(ui.Point{X: 20, Y: 30})
		parent.SetClip(ui.Rect{X: 15, Y: 3, Width: 80, Height: 75})
		context := parent.Child(ui.Point{X: 5, Y: 9})
		draw := onlyDraw(context, source, ui.FilterNearest)
		Expect(draw.Rect).To(Equal(ui.Rect{X: -35, Y: 39, Width: 100, Height: 50}))
		Expect(draw.Clip).NotTo(BeNil())
		Expect(*draw.Clip).To(Equal(ui.Rect{X: 35, Y: 39, Width: 30, Height: 50}))
		clip, ok := context.LocalClip()
		Expect(ok).To(BeTrue())
		Expect(clip).To(Equal(ui.Rect{X: 10, Y: -6, Width: 80, Height: 75}))
	})

	ginkgo.It("stretches independently on each axis without adding a clip", func() {
		widget.SetFit(ImageStretch)
		widget.SetAlignment(ImageBottomRight)
		Expect(widget.Layout(nil, fixed(130, 25))).To(Equal(ui.Size{Width: 130, Height: 25}))
		draw := onlyDraw(ui.NewPaintContext(ui.Point{}), source, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{Width: 130, Height: 25}))
		Expect(draw.Clip).To(BeNil())
	})

	ginkgo.DescribeTable("anchors the contain destination on either axis", func(alignment ImageAlignment, x, y float32) {
		widget.SetAlignment(alignment)
		Expect(widget.Layout(nil, fixed(120, 40))).To(Equal(ui.Size{Width: 120, Height: 40}))
		draw := onlyDraw(ui.NewPaintContext(ui.Point{}), source, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{X: x, Width: 80, Height: 40}))
		Expect(widget.Layout(nil, fixed(80, 80))).To(Equal(ui.Size{Width: 80, Height: 80}))
		draw = onlyDraw(ui.NewPaintContext(ui.Point{}), source, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{Y: y, Width: 80, Height: 40}))
	},
		ginkgo.Entry("center", ImageCenter, float32(20), float32(20)),
		ginkgo.Entry("top left", ImageTopLeft, float32(0), float32(0)),
		ginkgo.Entry("top", ImageTop, float32(20), float32(0)),
		ginkgo.Entry("top right", ImageTopRight, float32(40), float32(0)),
		ginkgo.Entry("left", ImageLeft, float32(0), float32(20)),
		ginkgo.Entry("right", ImageRight, float32(40), float32(20)),
		ginkgo.Entry("bottom left", ImageBottomLeft, float32(0), float32(40)),
		ginkgo.Entry("bottom", ImageBottom, float32(20), float32(40)),
		ginkgo.Entry("bottom right", ImageBottomRight, float32(40), float32(40)),
	)

	ginkgo.It("publishes source, fit, alignment, filter and geometry together at layout", func() {
		Expect(widget.Layout(nil, fixed(60, 60))).To(Equal(ui.Size{Width: 60, Height: 60}))
		newSource := loadImage(10, 20)
		widget.SetImage(newSource)
		widget.SetFit(ImageCover)
		widget.SetAlignment(ImageBottom)
		widget.SetFilter(ui.FilterNearest)
		draw := onlyDraw(ui.NewPaintContext(ui.Point{}), source, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{Y: 15, Width: 60, Height: 30}))
		Expect(draw.Clip).To(BeNil())

		Expect(widget.Layout(nil, fixed(60, 60))).To(Equal(ui.Size{Width: 60, Height: 60}))
		draw = onlyDraw(ui.NewPaintContext(ui.Point{}), newSource, ui.FilterNearest)
		Expect(draw.Rect).To(Equal(ui.Rect{Y: -60, Width: 60, Height: 120}))
		Expect(draw.Clip).NotTo(BeNil())
		Expect(*draw.Clip).To(Equal(ui.Rect{Width: 60, Height: 60}))
	})

	ginkgo.It("clears the previous draw when layout leaves no paintable area", func() {
		Expect(widget.Layout(nil, fixed(40, 20))).To(Equal(ui.Size{Width: 40, Height: 20}))
		Expect(widget.Layout(nil, fixed(0, 30))).To(Equal(ui.Size{Height: 30}))
		context := ui.NewPaintContext(ui.Point{})
		widget.Paint(context)
		Expect(context.Commands()).To(BeEmpty())
	})

	ginkgo.DescribeTable("rejects invalid staged state without replacing committed paint", func(update func(*Image), constraints ui.Constraints, wantError string) {
		Expect(widget.Layout(nil, fixed(40, 20))).To(Equal(ui.Size{Width: 40, Height: 20}))
		update(widget)
		size, err := widget.Layout(nil, constraints)
		Expect(err).To(MatchError(ContainSubstring(wantError)))
		Expect(size).To(BeZero())
		draw := onlyDraw(ui.NewPaintContext(ui.Point{}), source, ui.FilterLinear)
		Expect(draw.Rect).To(Equal(ui.Rect{Width: 40, Height: 20}))
	},
		ginkgo.Entry("zero image", func(w *Image) { w.SetImage(ui.Image{}) }, fixed(60, 60), "invalid image"),
		ginkgo.Entry("unknown fit", func(w *Image) { w.SetFit(255) }, fixed(60, 60), "invalid fit"),
		ginkgo.Entry("unknown alignment", func(w *Image) { w.SetAlignment(255) }, fixed(60, 60), "invalid alignment"),
		ginkgo.Entry("unknown filter", func(w *Image) { w.SetFilter(255) }, fixed(60, 60), "invalid filter"),
		ginkgo.Entry("NaN size", func(*Image) {}, fixed(float32(math.NaN()), 60), "invalid width constraints"),
		ginkgo.Entry("negative size", func(*Image) {}, fixed(60, -1), "invalid height constraints"),
		ginkgo.Entry("inverted bounds", func(*Image) {}, ui.Constraints{Min: ui.Size{Width: 20}, Max: ui.Size{Width: 10}}, "invalid width constraints"),
		ginkgo.Entry("infinite minimum", func(*Image) {}, fixed(60, float32(math.Inf(1))), "invalid height constraints"),
		ginkgo.Entry("cover overflow", func(w *Image) { w.SetFit(ImageCover) }, fixed(1, math.MaxFloat32), "fitted destination"),
	)
})
