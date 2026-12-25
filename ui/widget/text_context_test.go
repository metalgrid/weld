package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Widget layout contexts", func() {
	ginkgo.It("retains the shaping service in child contexts for file-themed widgets", func() {
		want := ui.TextGeometry{EndCaret: ui.Rect{Height: 17}}
		parent := &ui.LayoutContext{Shape: func(text, path string, size float32) (ui.TextGeometry, error) {
			Expect(text).To(BeEmpty())
			Expect(path).To(Equal("test"))
			Expect(size).To(Equal(float32(17)))
			return want, nil
		}}
		tabs := NewTabs("tabs", nil, NewTabState(), DefaultStyle(), nil)
		dropdown := NewDropdown("search", []string{"option"}, NewDropdownState(), DefaultStyle(), nil, true)
		radios := NewRadioGroup("radios", nil, NewRadioGroupState(), DefaultStyle(), nil)
		paths := newFileThemePaths(`tabs, dropdown, radio-group { padding: 3px; }`, "", "")
		Expect(paths.load(tabs, dropdown, radios)).Error().NotTo(HaveOccurred())
		for name, child := range map[string]*ui.LayoutContext{
			"tabs": tabs.childContext(parent), "dropdown": dropdown.childContext(parent),
			"radio group": radios.childContext(parent),
		} {
			geometry, err := child.ShapeText("", "test", 17)
			Expect(err).NotTo(HaveOccurred(), name)
			Expect(geometry).To(Equal(want), name)
		}
	})
})
