package widget

import (
	"errors"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File-themed standalone Radio", func() {
	const caption = "Choice"
	wide := ui.Constraints{Max: ui.Size{Width: 450, Height: 350}}
	measure := func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 10}, nil
	}
	layout := &ui.LayoutContext{Measure: measure}

	ginkgo.DescribeTable("paints only a visible mark that fits in the indicator",
		func(indicatorSize ui.Size, markRule string, wantDot ui.Rect, radius float32) {
			group := NewRadioGroupState()
			radio := NewRadio("choice", group, caption, DefaultStyle(), nil)
			group.Select(radio.ID())
			paths := newFileThemePaths(`
				radio { width: 300px; height: 200px; border-radius: 0; padding: 0; color: transparent; background-color: transparent; }
			`+markRule, "", "")
			_, err := paths.load(radio)
			Expect(err).NotTo(HaveOccurred())
			Expect(radio.Layout(layout, ui.Constraints{Min: indicatorSize, Max: indicatorSize})).To(Equal(indicatorSize))
			if wantDot == (ui.Rect{}) {
				Expect(hostPaintCommands(radio)).To(BeEmpty())
			} else {
				Expect(hostPaintCommands(radio)).To(Equal([]ui.PaintCommand{{
					Type: ui.PaintRoundedRect, Rect: wantDot, Color: ui.Color{A: 255}, RoundedRect: ui.RoundedRect{Radius: radius},
				}}))
			}
		},
		ginkgo.Entry("fractional narrow indicator", ui.Size{Width: 4.5, Height: 12},
			`radio::part(mark) { indicator-size: 15px; background-color: #000; }`, ui.Rect{Y: 3.75, Width: 4.5, Height: 4.5}, float32(2.25)),
		ginkgo.Entry("large dot with the largest supported radius", ui.Size{Width: 300, Height: 200},
			`radio::part(mark) { indicator-size: 220px; background-color: #000; }`, ui.Rect{X: 86, Y: 36, Width: 128, Height: 128}, float32(64)),
		ginkgo.Entry("zero width", ui.Size{Height: 12}, `radio::part(mark) { indicator-size: 15px; background-color: #000; }`, ui.Rect{}, float32(0)),
		ginkgo.Entry("zero height", ui.Size{Width: 12}, `radio::part(mark) { indicator-size: 15px; background-color: #000; }`, ui.Rect{}, float32(0)),
		ginkgo.Entry("explicit zero indicator width", ui.Size{Width: 12, Height: 12},
			`radio { width: 0; } radio::part(mark) { indicator-size: 8px; background-color: #000; }`, ui.Rect{}, float32(0)),
		ginkgo.Entry("explicit zero indicator height", ui.Size{Width: 12, Height: 12},
			`radio { height: 0; } radio::part(mark) { indicator-size: 8px; background-color: #000; }`, ui.Rect{}, float32(0)),
		ginkgo.Entry("explicit zero dot", ui.Size{Width: 12, Height: 12}, `radio::part(mark) { indicator-size: 0; background-color: #000; }`, ui.Rect{}, float32(0)),
		ginkgo.Entry("transparent color", ui.Size{Width: 12, Height: 12}, `radio::part(mark) { indicator-size: 8px; background-color: transparent; }`, ui.Rect{}, float32(0)),
		ginkgo.Entry("missing color", ui.Size{Width: 12, Height: 12}, `radio::part(mark) { indicator-size: 8px; }`, ui.Rect{}, float32(0)),
		ginkgo.Entry("missing diameter", ui.Size{Width: 12, Height: 12}, `radio::part(mark) { background-color: #000; }`, ui.Rect{X: 3, Y: 3, Width: 6, Height: 6}, float32(3)),
	)

	ginkgo.It("tracks external selection immediately without changing the last layout geometry or firing callbacks", func() {
		group := NewRadioGroupState()
		var selections []ui.ID
		radio := NewRadio("choice", group, caption, DefaultStyle(), func(id ui.ID) { selections = append(selections, id) })
		paths := newFileThemePaths(`
			radio { padding: 0; gap: 5px; background-color: #123; }
			radio:hover:checked { width: 24px; min-height: 30px; background-color: var(--fill); color: #fed; }
			radio:hover:checked::part(mark) { indicator-size: 7px; background-color: #abc; }
		`, `:root { --fill: #456; }`, `:root { --fill: #789; }`)
		theme, err := paths.load(radio)
		Expect(err).NotTo(HaveOccurred())
		radio.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(radio.Layout(layout, wide)).To(Equal(ui.Size{Width: 69, Height: 16}))
		unchecked := hostPaintCommands(radio)
		Expect(unchecked).To(HaveLen(2))

		Expect(theme.SetDark(true)).To(Succeed())
		radio.SetStateMetadata(ui.StateMetadata{})
		group.Select(radio.ID())
		checked := hostPaintCommands(radio)
		Expect(checked).To(HaveLen(3))
		Expect(checked[0]).To(And(HaveField("Rect", unchecked[0].Rect), HaveField("Color.R", uint8(0x44))))
		Expect(checked[1]).To(And(HaveField("Type", ui.PaintRoundedRect), HaveField("Rect", ui.Rect{X: 4.5, Y: 4.5, Width: 7, Height: 7})))
		Expect(checked[2]).To(And(HaveField("Rect", unchecked[1].Rect), HaveField("Color.R", uint8(0xff))))
		group.Select("another")
		Expect(hostPaintCommands(radio)).To(Equal(unchecked))
		Expect(selections).To(BeEmpty())

		group.Select(radio.ID())
		radio.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(radio.Layout(layout, wide)).To(Equal(ui.Size{Width: 77, Height: 30}))
		Expect(hostPaintCommands(radio)[0]).To(And(HaveField("Rect.Width", float32(24)), HaveField("Color.R", uint8(0x77))))
	})

	ginkgo.It("preserves the prior paint on failed reload and layout, and switches cleanly between decorated and glyph paint", func() {
		group := NewRadioGroupState()
		radio := NewRadio("choice", group, caption, DefaultStyle(), nil)
		group.Select(radio.ID())
		paths := newFileThemePaths(`
			radio { padding: 0; gap: 4px; width: 14px; height: 12px; min-height: 20px; border-radius: 0; background-color: #456; }
			radio::part(mark) { indicator-size: 6px; background-color: #123; }
		`, "", "")
		theme, err := paths.load(radio)
		Expect(err).NotTo(HaveOccurred())
		Expect(radio.Layout(layout, wide)).To(Equal(ui.Size{Width: 66, Height: 20}))
		old := hostPaintCommands(radio)
		Expect(old[0].Type).To(Equal(ui.PaintRect), "explicit zero border radius")
		writeThemeCSS(paths.dark, `radio { border-radius: 65px; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("radius must be between 0 and 64")))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(radio.Layout(layout, wide)).To(Equal(ui.Size{Width: 66, Height: 20}))
		Expect(hostPaintCommands(radio)).To(Equal(old))

		writeThemeCSS(paths.dark, `radio { width: 10px; height: 8px; border-radius: 64px; background-color: #789; }`)
		Expect(theme.Reload()).To(Succeed())
		failure := errors.New("test measurement failure")
		broken := &ui.LayoutContext{Measure: func(text, font string, px float32) (ui.Size, error) {
			if text != caption {
				return ui.Size{}, failure
			}
			return measure(text, font, px)
		}}
		narrow := ui.Constraints{Max: ui.Size{Width: 32, Height: 18}}
		Expect(radio.Layout(broken, narrow)).Error().To(MatchError(failure))
		Expect(hostPaintCommands(radio)).To(Equal(old))
		broken.Measure = func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{}, failure }
		Expect(radio.LayoutResolved(broken, narrow, DefaultStyle())).Error().To(MatchError(failure))
		Expect(hostPaintCommands(radio)).To(Equal(old))

		Expect(radio.LayoutResolved(layout, wide, DefaultStyle())).To(Equal(ui.Size{Width: 88, Height: 32}))
		typed := hostPaintCommands(radio)
		Expect(paintedText(typed)).To(Equal([]string{"●", caption}))
		Expect(radio.Layout(layout, wide)).To(Equal(ui.Size{Width: 62, Height: 20}))
		Expect(hostPaintCommands(radio)[0]).To(And(HaveField("RoundedRect.Radius", float32(4)), HaveField("Color.R", uint8(0x77))))

		writeThemeCSS(paths.base, `radio { selection-color: #789; }`)
		writeThemeCSS(paths.dark, "")
		Expect(theme.Reload()).To(Succeed())
		Expect(radio.Layout(layout, wide)).To(Equal(ui.Size{Width: 88, Height: 32}))
		Expect(paintedText(hostPaintCommands(radio))).To(Equal([]string{"●", caption}))
		Expect(hostPaintCommands(radio)[0].Color.R).To(Equal(uint8(0x77)))
	})

	ginkgo.It("clips paint to the viewport while routing clicks over the full row", func() {
		group := NewRadioGroupState()
		var selections []ui.ID
		radio := NewRadio("choice", group, caption, DefaultStyle(), func(id ui.ID) { selections = append(selections, id) })
		root := ui.NewColumn("root", radio)
		paths := newFileThemePaths(`
			radio { padding: 2px; gap: 4px; width: 16px; height: 12px; min-height: 26px; }
			radio::part(mark) { indicator-size: 6px; background-color: #abc; }
		`, "", "")
		_, err := paths.load(radio)
		Expect(err).NotTo(HaveOccurred())
		size := ui.Size{Width: 90, Height: 26}
		Expect(root.Layout(layout, ui.Constraints{Min: size, Max: size})).To(Equal(size))
		var router ui.Router
		Expect(router.Register(root)).To(Succeed())
		Expect(router.Register(radio)).To(Succeed())
		point := ui.Point{X: 88, Y: 24}
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: root.ID(), Pointer: point})).To(BeTrue())
		Expect(group.Selected()).To(BeEmpty())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: root.ID(), Pointer: point})).To(BeTrue())
		Expect(selections).To(Equal([]ui.ID{radio.ID()}))
		Expect(router.SetDisabled(radio.ID(), true)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: root.ID(), Pointer: point})).To(BeFalse())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: root.ID(), Pointer: point})).To(BeFalse())
		Expect(selections).To(HaveLen(1))

		paint := ui.NewPaintContext(ui.Point{})
		clip := ui.Rect{X: 8, Y: 5, Width: 70, Height: 13}
		paint.SetClip(clip)
		paint.EnableAccessibilityBounds()
		radio.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(3))
		Expect(paint.Commands()[1].Clip).To(Equal(&clip))
		Expect(paint.Commands()[2].Clip).To(Equal(new(ui.Rect{X: 22, Y: 5, Width: 56, Height: 13})))
		bounds, ok := paint.AccessibilityBounds(radio.ID())
		Expect(ok).To(BeTrue())
		Expect(bounds).To(Equal(clip))
	})
})
