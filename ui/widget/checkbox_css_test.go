package widget

import (
	"errors"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File-themed Checkbox", func() {
	const caption = "abcdef"
	const glyph = string(icons.IconCheck)
	wide := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
	measure := func(text, font string, _ float32) (ui.Size, error) {
		if font == icons.FontIdentifier {
			return ui.Size{Width: 6, Height: 8}, nil
		}
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 10}, nil
	}
	layout := &ui.LayoutContext{Measure: measure}
	mark := And(HaveField("Text", glyph), HaveField("FontPath", icons.FontIdentifier))

	ginkgo.It("uses live checked paint from the last successful layout, without callbacks or a new layout", func() {
		state := NewCheckboxState()
		var changes []bool
		box := NewCheckbox("choice", caption, state, DefaultStyle(), func(checked bool) { changes = append(changes, checked) })
		paths := newFileThemePaths(`
			checkbox { padding: 0; gap: 5px; background-color: #123; }
			checkbox:hover:checked { width: 22px; background-color: var(--selected); color: #fed; }
			checkbox:hover:checked::part(mark) { background-color: #abc; font-size: 9px; }
		`, `:root { --selected: #345; }`, `:root { --selected: #678; }`)
		theme, err := paths.load(box)
		Expect(err).NotTo(HaveOccurred())
		box.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(box.Layout(layout, wide)).To(Equal(ui.Size{Width: 69, Height: 16}))
		unchecked := hostPaintCommands(box)
		Expect(unchecked).NotTo(ContainElement(mark))

		Expect(theme.SetDark(true)).To(Succeed())
		box.SetStateMetadata(ui.StateMetadata{})
		state.SetChecked(true)
		checked := hostPaintCommands(box)
		Expect(checked[0]).To(And(HaveField("Rect", unchecked[0].Rect), HaveField("Color.R", uint8(0x33))))
		Expect(checked).To(ContainElements(And(mark, HaveField("FontSize", float32(9)), HaveField("Color.R", uint8(0xaa))),
			And(HaveField("Text", caption), HaveField("Color.R", uint8(0xff)))))
		Expect(box.Accessibility().Checked).To(BeTrue())
		state.SetChecked(false)
		Expect(hostPaintCommands(box)).To(Equal(unchecked))
		Expect(changes).To(BeEmpty())

		box.SetStateMetadata(ui.StateMetadata{Hover: true})
		state.SetChecked(true)
		Expect(box.Layout(layout, wide)).To(Equal(ui.Size{Width: 75, Height: 16}))
		Expect(hostPaintCommands(box)[0]).To(And(HaveField("Rect.Width", float32(22)), HaveField("Color.R", uint8(0x66))))
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Key: "Space", Target: box.ID()})).To(BeTrue())
		Expect(changes).To(Equal([]bool{false}))
		Expect(hostPaintCommands(box)).NotTo(ContainElement(mark))
	})

	ginkgo.DescribeTable("measures automatic marks only when a readable size can fit",
		func(initiallyChecked bool, bounds ui.Size, wantMark bool) {
			state := NewCheckboxState()
			state.SetChecked(initiallyChecked)
			box := NewCheckbox("choice", caption, state, DefaultStyle(), nil)
			paths := newFileThemePaths(`
				checkbox { padding: 0; width: 18px; height: 18px; }
				checkbox:checked::part(mark) { background-color: #fff; }
			`, "", "")
			_, err := paths.load(box)
			Expect(err).NotTo(HaveOccurred())
			var iconSizes []float32
			ctx := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
				if font == icons.FontIdentifier {
					iconSizes = append(iconSizes, size)
					if size < 6 {
						return ui.Size{}, errors.New("unsupported icon size at 1x")
					}
				}
				return measure(text, font, size)
			}}
			Expect(box.Layout(ctx, ui.Constraints{Max: bounds})).Error().NotTo(HaveOccurred())
			if wantMark {
				Expect(iconSizes).To(HaveLen(1))
				Expect(iconSizes[0]).To(BeNumerically(">=", 6))
			} else {
				Expect(iconSizes).To(BeEmpty())
			}
			for _, checked := range []bool{initiallyChecked, !initiallyChecked} {
				state.SetChecked(checked)
				commands := hostPaintCommands(box)
				if wantMark && checked {
					Expect(commands).To(ContainElement(And(mark, HaveField("FontSize", iconSizes[0]))))
				} else {
					Expect(commands).NotTo(ContainElement(mark))
				}
			}
		},
		ginkgo.Entry("checked in a 9px row", true, ui.Size{Width: 80, Height: 9}, true),
		ginkgo.Entry("unchecked in a 9px row", false, ui.Size{Width: 80, Height: 9}, true),
		ginkgo.Entry("zero height", true, ui.Size{Width: 80}, false),
		ginkgo.Entry("zero width", false, ui.Size{Height: 18}, false),
		ginkgo.Entry("near-zero height", false, ui.Size{Width: 80, Height: 0.25}, false),
		ginkgo.Entry("near-zero width", true, ui.Size{Width: 0.25, Height: 18}, false),
	)

	ginkgo.It("uses an explicit mark font size without applying the automatic minimum", func() {
		state := NewCheckboxState()
		state.SetChecked(true)
		box := NewCheckbox("choice", caption, state, DefaultStyle(), nil)
		_, err := newFileThemePaths(`checkbox:checked::part(mark) { background-color: #fff; font-size: 5px; }`, "", "").load(box)
		Expect(err).NotTo(HaveOccurred())
		var measuredSize float32
		ctx := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
			if font == icons.FontIdentifier {
				measuredSize = size
			}
			return measure(text, font, size)
		}}
		Expect(box.Layout(ctx, wide)).Error().NotTo(HaveOccurred())
		Expect(measuredSize).To(Equal(float32(5)))
		Expect(hostPaintCommands(box)).To(ContainElement(And(mark, HaveField("FontSize", measuredSize))))
	})

	ginkgo.DescribeTable("leaves an undrawable CSS mark out of paint",
		func(width, markRule string, wantProbes int) {
			state := NewCheckboxState()
			state.SetChecked(true)
			box := NewCheckbox("choice", caption, state, DefaultStyle(), nil)
			paths := newFileThemePaths(`checkbox { width: `+width+`; }`+markRule, "", "")
			_, err := paths.load(box)
			Expect(err).NotTo(HaveOccurred())
			probes := 0
			ctx := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
				if font == icons.FontIdentifier {
					probes++
				}
				return measure(text, font, size)
			}}
			Expect(box.Layout(ctx, wide)).Error().NotTo(HaveOccurred())
			Expect(probes).To(Equal(wantProbes))
			Expect(hostPaintCommands(box)).NotTo(ContainElement(Or(mark, HaveField("Text", "x"))))
		},
		ginkgo.Entry("absent", "18px", "", 0),
		ginkgo.Entry("transparent", "18px", `checkbox:checked::part(mark) { background-color: transparent; }`, 0),
		ginkgo.Entry("zero font size", "18px", `checkbox::part(mark) { background-color: #fff; font-size: 0px; }`, 0),
		ginkgo.Entry("explicit mark too wide to fit", "5px", `checkbox::part(mark) { background-color: #fff; font-size: 8px; }`, 1),
	)

	ginkgo.It("uses indicator dimensions and a row minimum, clamping the boxes and reporting the clipped row", func() {
		box := NewCheckbox("choice", caption, NewCheckboxState(), DefaultStyle(), nil)
		paths := newFileThemePaths(`checkbox { width: 20px; height: 12px; min-height: 26px; padding: 2px; gap: 3px; margin: 2px 5px; }`, "", "")
		_, err := paths.load(box)
		Expect(err).NotTo(HaveOccurred())
		Expect(box.Layout(layout, wide)).To(Equal(ui.Size{Width: 85, Height: 30}))
		Expect(hostPaintCommands(box)[0].Rect).To(Equal(ui.Rect{X: 7, Y: 9, Width: 20, Height: 12}))

		tight := ui.Size{Width: 50, Height: 20}
		Expect(box.Layout(layout, ui.Constraints{Min: tight, Max: tight})).To(Equal(tight))
		paint := ui.NewPaintContext(ui.Point{X: 0.25, Y: 0.5})
		paint.EnableAccessibilityBounds()
		paint.SetClip(ui.Rect{X: 10, Width: 34, Height: 30})
		box.Paint(paint)
		indicator := ui.Rect{X: 7.25, Y: 4.5, Width: 20, Height: 12}
		Expect(paint.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintRect, Rect: indicator, Clip: new(ui.Rect{X: 10.25, Y: 0.5, Width: 34, Height: 30}), Color: DefaultStyle().BackgroundColor},
			{Type: ui.PaintText, Rect: ui.Rect{X: 30, Y: 6, Width: 8, Height: 10}, Clip: new(ui.Rect{X: 30.25, Y: 4.5, Width: 13, Height: 12}), Text: "…", FontSize: 16, Color: DefaultStyle().TextColor},
		}))
		bounds, ok := paint.AccessibilityBounds(box.ID())
		Expect(ok).To(BeTrue())
		Expect(bounds).To(Equal(ui.Rect{X: 10.25, Y: 2.5, Width: 34, Height: 16}))
		paint.SetClip(ui.Rect{X: 49, Width: 1, Height: 20})
		box.Paint(paint)
		_, ok = paint.AccessibilityBounds(box.ID())
		Expect(ok).To(BeFalse())

		Expect(box.Layout(layout, ui.Constraints{Max: ui.Size{Width: 12, Height: 8}})).To(Equal(ui.Size{Width: 12, Height: 8}))
		Expect(hostPaintCommands(box)).To(BeEmpty(), "no indicator or caption fits after margin and padding")
	})

	ginkgo.It("keeps the previous frame on failed layout and restores file paint after a typed override", func() {
		state := NewCheckboxState()
		state.SetChecked(true)
		box := NewCheckbox("choice", caption, state, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			checkbox { width: 18px; height: 18px; padding: 0; background-color: var(--fill); }
			checkbox::part(mark) { background-color: #fff; }
		`, `:root { --fill: #123; }`, `:root { --fill: #abc; }`)
		theme, err := paths.load(box)
		Expect(err).NotTo(HaveOccurred())
		Expect(box.Layout(layout, wide)).To(Equal(ui.Size{Width: 74, Height: 18}))
		old := hostPaintCommands(box)
		writeThemeCSS(paths.dark, `:root { --fill: invalid; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("background-color")))
		Expect(box.Layout(layout, wide)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(box)).To(Equal(old))

		Expect(theme.SetDark(true)).To(Succeed())
		failure := errors.New("test measurement failure")
		narrow := ui.Constraints{Max: ui.Size{Width: 42, Height: 16}}
		for _, tc := range []struct{ text, message string }{{caption, "measure checkbox"}, {"abc…", "fit checkbox"}, {glyph, "mark"}} {
			broken := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
				if text == tc.text {
					return ui.Size{}, failure
				}
				return measure(text, font, size)
			}}
			_, err := box.Layout(broken, narrow)
			Expect(err).To(MatchError(failure))
			Expect(err.Error()).To(ContainSubstring(tc.message))
			Expect(hostPaintCommands(box)).To(Equal(old))
		}
		broken := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{}, failure }}
		Expect(box.LayoutResolved(broken, wide, DefaultStyle())).Error().To(MatchError(failure))
		Expect(hostPaintCommands(box)).To(Equal(old))

		Expect(box.LayoutResolved(layout, wide, DefaultStyle())).To(Equal(ui.Size{Width: 88, Height: 32}))
		typed := hostPaintCommands(box)
		Expect(typed).To(ContainElement(HaveField("Text", "x")))
		Expect(typed).NotTo(ContainElement(mark))
		Expect(box.Layout(broken, narrow)).Error().To(MatchError(failure))
		Expect(hostPaintCommands(box)).To(Equal(typed))
		Expect(box.Layout(layout, wide)).To(Equal(ui.Size{Width: 74, Height: 18}))
		Expect(hostPaintCommands(box)).To(ContainElements(mark, And(HaveField("Type", ui.PaintRect), HaveField("Color.R", uint8(0xaa)))))
	})

	ginkgo.It("preserves historical Demo layout and paint when only host effects are present", func() {
		state := NewCheckboxState()
		box := NewCheckbox("check", caption, state, DefaultStyle(), nil)
		reference := NewCheckbox(box.ID(), caption, state, DefaultStyle(), nil)
		// Use Demo's host declaration shape without its unrelated selectors.
		paths := newFileThemePaths(`
			checkbox {
				color: var(--ink);
				background-color: #e0ebfa;
				selection-color: #2d5fd2;
				border-radius: 12px;
				gradient: linear-gradient(to bottom, #fff, #bed7fa);
				shadow: 0 4 6 1 #1c2b4a20;
			}
		`, `:root { --ink: #182030; }`, `:root { --ink: #e9ecf8; }`)
		theme, err := paths.load(box)
		Expect(err).NotTo(HaveOccurred())
		narrow := ui.Constraints{Max: ui.Size{Width: 70, Height: 60}}
		for _, dark := range []bool{false, true} {
			Expect(theme.SetDark(dark)).To(Succeed())
			for _, checked := range []bool{false, true} {
				state.SetChecked(checked)
				style, err := theme.HostStyle(box)
				Expect(err).NotTo(HaveOccurred())
				Expect(style.Gradient).NotTo(BeNil())
				Expect(style.Shadow).NotTo(BeNil())
				want, err := reference.LayoutResolved(layout, narrow, style)
				Expect(err).NotTo(HaveOccurred())
				Expect(box.Layout(layout, narrow)).To(Equal(want))
				Expect(hostPaintCommands(box)).To(Equal(hostPaintCommands(reference)))
				Expect(hostPaintCommands(box)).To(ContainElement(HaveField("Text", caption)))
			}
		}
	})
})
