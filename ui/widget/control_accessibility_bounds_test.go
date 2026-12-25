package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.DescribeTable("Control accessibility border boxes", func(newControl func(Style) ui.Element) {
	style := DefaultStyle()
	style.Margin = ui.Edges{Left: 2, Top: 3, Right: 4, Bottom: 5}
	style.Shadow = &ui.Shadow{Offset: ui.Point{X: 3, Y: -2}, Blur: 4, Spread: 1}
	control := newControl(style)
	control.(ui.StateMetadataSetter).SetStateMetadata(ui.StateMetadata{Disabled: true})
	spaced := ui.NewSpaced(control,
		ui.Edges{Left: 3, Top: 4, Right: 5, Bottom: 6},
		ui.Edges{Left: 5, Top: 6, Right: 7, Bottom: 8},
	)
	allocated := ui.Size{Width: 100, Height: 80}
	Expect(spaced.Layout(nil, ui.Constraints{Min: allocated, Max: allocated})).To(Equal(allocated))

	paint := func(enabled bool, clip ui.Rect) *ui.PaintContext {
		frame := ui.NewPaintContext(ui.Point{X: 10.25, Y: 20.5})
		if enabled {
			frame.EnableAccessibilityBounds()
		}
		frame.SetClip(clip)
		viewport := frame.Child(ui.Point{X: 7, Y: 9})
		child := viewport.Child(ui.Point{X: 4, Y: 6})
		spaced.Paint(child)
		frame.Append(child.Commands())
		return frame
	}
	wide := ui.Rect{Width: 200, Height: 200}
	frame := paint(true, wide)
	box, ok := frame.AccessibilityBounds(control.ID())
	Expect(ok).To(BeTrue())
	Expect(box).To(Equal(ui.Rect{X: 33.25, Y: 55.5, Width: 64, Height: 38}))
	untracked := paint(false, wide)
	Expect(frame.Commands()).NotTo(BeEmpty())
	Expect(frame.Commands()).To(Equal(untracked.Commands()))
	_, ok = untracked.AccessibilityBounds(control.ID())
	Expect(ok).To(BeFalse())

	partial := paint(true, ui.Rect{X: 24, Y: 36, Width: 40, Height: 28})
	box, ok = partial.AccessibilityBounds(control.ID())
	Expect(ok).To(BeTrue())
	Expect(box).To(Equal(ui.Rect{X: 34.25, Y: 56.5, Width: 40, Height: 28}))

	outside := paint(true, ui.Rect{X: 87, Width: 20, Height: 200})
	_, ok = outside.AccessibilityBounds(control.ID())
	Expect(ok).To(BeFalse())
},
	ginkgo.Entry("reports a disabled Button", func(style Style) ui.Element {
		return NewButton("button", "Button", style, nil)
	}),
	ginkgo.Entry("reports a disabled Checkbox", func(style Style) ui.Element {
		return NewCheckbox("checkbox", "Checkbox", NewCheckboxState(), style, nil)
	}),
	ginkgo.Entry("reports a disabled Switch", func(style Style) ui.Element {
		return NewSwitch("switch", "Switch", NewSwitchState(), style, nil)
	}),
)
