package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Widget layout contexts", func() {
	ginkgo.It("retains the shaping service through a theme and child contexts", func() {
		want := ui.TextGeometry{EndCaret: ui.Rect{Height: 17}}
		parent := &ui.LayoutContext{Shape: func(text, path string, size float32) (ui.TextGeometry, error) {
			Expect(text).To(BeEmpty())
			Expect(path).To(Equal("test"))
			Expect(size).To(Equal(float32(17)))
			return want, nil
		}}
		state := NewThemeState()
		Expect(state.SetTheme(PrismLightTheme())).To(Succeed())
		themed := state.LayoutContext(parent)
		tabs := &Tabs{}
		dropdown := NewDropdown("search", []string{"option"}, NewDropdownState(), Style{}, nil, true)
		radios := &RadioGroup{}
		for name, child := range map[string]*ui.LayoutContext{
			"theme": themed, "tabs": tabs.childContext(themed),
			"dropdown": dropdown.childContext(themed), "radio group": radios.childContext(themed),
		} {
			geometry, err := child.ShapeText("", "test", 17)
			Expect(err).NotTo(HaveOccurred(), name)
			Expect(geometry).To(Equal(want), name)
		}
	})
})
