package widget

import (
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Widget reveal placement", func() {
	ginkgo.It("maps the selected panel and open search field through their style insets", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 3, Top: 4}
		menu := NewDropdownState()
		menu.SetOpen(true)
		dropdown := NewDropdown("dropdown", []string{"One"}, menu, style, nil, true)
		tabs := NewTabs("tabs", []TabItem{{ID: "one", Label: "One", Content: dropdown}}, NewTabState(), style, nil)
		ctx := &ui.LayoutContext{
			Measure: func(string, string, float32) (ui.Size, error) {
				return ui.Size{Width: 12, Height: 10}, nil
			},
		}
		_, err := tabs.Layout(ctx, ui.Constraints{Max: ui.Size{Width: 300, Height: 200}})
		Expect(err).NotTo(HaveOccurred())

		search := string(dropdown.SearchInput().ID())
		inDropdown := viewport.Reveal(dropdown, search, ui.Rect{})
		Expect(inDropdown).To(Equal(ui.Rect{
			X:     dropdown.style.contentOrigin().X + dropdown.inputRect.X,
			Y:     dropdown.style.contentOrigin().Y + dropdown.inputRect.Y,
			Width: dropdown.inputRect.Width, Height: dropdown.inputRect.Height,
		}))
		inTabs := viewport.Reveal(tabs, string(dropdown.ID()), inDropdown)
		Expect(inTabs).To(Equal(ui.Rect{
			X:     tabs.style.contentOrigin().X + tabs.contentRect.X + inDropdown.X,
			Y:     tabs.style.contentOrigin().Y + tabs.contentRect.Y + inDropdown.Y,
			Width: inDropdown.Width, Height: inDropdown.Height,
		}))
		menu.SetOpen(false)
		Expect(viewport.Reveal(dropdown, search, ui.Rect{})).To(BeZero())
	})
})
