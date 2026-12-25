package ui_test

import (
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type accessibleLeaf struct {
	ui.Element
	metadata ui.Accessibility
}

func (l *accessibleLeaf) Accessibility() ui.Accessibility { return l.metadata }

var _ ui.AccessibilityProvider = (*accessibleLeaf)(nil)

var _ = Describe("Spaced accessibility metadata", func() {
	It("forwards a custom element's live metadata through nested wrappers", func() {
		leaf := &accessibleLeaf{
			Element: ui.NewColumn("custom"),
			metadata: ui.Accessibility{
				Role: ui.RoleSwitch, Name: "Custom switch", Focusable: true, Activatable: true,
			},
		}
		inner := ui.NewSpaced(leaf, ui.Edges{}, ui.Edges{})
		var wrapped ui.Element = ui.NewSpaced(inner, ui.Edges{}, ui.Edges{})
		provider, ok := wrapped.(ui.AccessibilityProvider)
		Expect(ok).To(BeTrue())
		Expect(wrapped.ID()).To(Equal(leaf.ID()))
		Expect(provider.Accessibility()).To(Equal(leaf.metadata))

		leaf.metadata.Checked = true
		leaf.metadata.Name = "Updated name"
		Expect(provider.Accessibility()).To(Equal(leaf.metadata))

		leaf.metadata = ui.Accessibility{}
		Expect(provider.Accessibility()).To(BeZero())
	})

	It("reports no metadata for an absent or non-providing element", func() {
		var plain ui.Element = ui.NewColumn("plain")
		_, provides := plain.(ui.AccessibilityProvider)
		Expect(provides).To(BeFalse())
		var nilLeaf *accessibleLeaf
		var nilWrapper *ui.Spaced
		for _, spaced := range []*ui.Spaced{
			nilWrapper, {},
			ui.NewSpaced(nil, ui.Edges{}, ui.Edges{}),
			ui.NewSpaced(nilLeaf, ui.Edges{}, ui.Edges{}),
			ui.NewSpaced(plain, ui.Edges{}, ui.Edges{}),
		} {
			Expect(spaced.Accessibility()).To(BeZero())
		}
	})
})
