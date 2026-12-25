package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type styleTestElement struct {
	id       ID
	metadata StyleMetadata
	state    StateMetadata
	inline   string
}

func (e *styleTestElement) ID() ID                                           { return e.id }
func (e *styleTestElement) Layout(*LayoutContext, Constraints) (Size, error) { return Size{}, nil }
func (e *styleTestElement) Paint(*PaintContext)                              {}
func (e *styleTestElement) HandleEvent(*EventContext, Event) bool            { return true }
func (e *styleTestElement) StyleMetadata() StyleMetadata                     { return e.metadata }
func (e *styleTestElement) StateMetadata() StateMetadata                     { return e.state }
func (e *styleTestElement) InlineStyle() string                              { return e.inline }

var _ = Describe("StyleSheet", func() {
	DescribeTable("matches bounded selectors",
		func(source string, state StateMetadata, expected string) {
			sheet, err := ParseStyleSheet(source)
			Expect(err).NotTo(HaveOccurred())
			element := &styleTestElement{
				id:       ID("save"),
				metadata: StyleMetadata{Type: "button", Classes: []string{"primary"}},
				state:    state,
			}
			declarations, err := sheet.Resolve(element, StyleDeclarations{"padding": "9"}, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(declarations["padding"]).To(Equal(expected))
		},
		Entry("matches an ID selector", "#save { padding: 1; }", StateMetadata{}, "1"),
		Entry("matches a class selector", ".primary { padding: 2; }", StateMetadata{}, "2"),
		Entry("matches a type selector", "button { padding: 3; }", StateMetadata{}, "3"),
		Entry("matches hover state", "button:hover { padding: 4; }", StateMetadata{Hover: true}, "4"),
		Entry("matches focus state", "button:focus { padding: 5; }", StateMetadata{Focus: true}, "5"),
		Entry("matches active state", "button:active { padding: 6; }", StateMetadata{Active: true}, "6"),
		Entry("matches disabled state", "button:disabled { padding: 7; }", StateMetadata{Disabled: true}, "7"),
	)

	It("uses specificity before source order", func() {
		sheet, err := ParseStyleSheet(`
			.primary { padding: 1; }
			#save { padding: 2; }
			button { padding: 3; }
		`)
		Expect(err).NotTo(HaveOccurred())
		element := &styleTestElement{id: ID("save"), metadata: StyleMetadata{Type: "button", Classes: []string{"primary"}}}
		declarations, err := sheet.Resolve(element, nil, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(declarations["padding"]).To(Equal("2"))
	})

	It("uses source order to break equal-specificity ties", func() {
		sheet, err := ParseStyleSheet(`.primary { padding: 1; } .primary { padding: 2; }`)
		Expect(err).NotTo(HaveOccurred())
		element := &styleTestElement{metadata: StyleMetadata{Classes: []string{"primary"}}}
		declarations, err := sheet.Resolve(element, nil, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(declarations["padding"]).To(Equal("2"))
	})

	It("applies inline declarations above stylesheet rules and defaults", func() {
		sheet, err := ParseStyleSheet(`button { padding: 2; font-size: 12; }`)
		Expect(err).NotTo(HaveOccurred())
		element := &styleTestElement{metadata: StyleMetadata{Type: "button"}, inline: "padding: 7; font-size: 20"}
		declarations, err := sheet.Resolve(element, StyleDeclarations{"padding": "9", "item-gap": "4"}, element.inline)
		Expect(err).NotTo(HaveOccurred())
		Expect(declarations).To(HaveKeyWithValue("padding", "7"))
		Expect(declarations).To(HaveKeyWithValue("font-size", "20"))
		Expect(declarations).To(HaveKeyWithValue("item-gap", "4"))
	})

	It("rejects malformed declarations and unsupported selectors", func() {
		_, err := ParseStyleSheet(`button { padding }`)
		Expect(err).To(MatchError(ContainSubstring("malformed declaration")))
		_, err = ParseStyleSheet(`button:visited { padding: 1; }`)
		Expect(err).To(MatchError(ContainSubstring("unsupported pseudo-class")))
		_, err = ParseStyleSheet(`#other#save { padding: 1; }`)
		Expect(err).To(MatchError(ContainSubstring("multiple IDs")))

		sheet, err := ParseStyleSheet(`button { padding: 1; }`)
		Expect(err).NotTo(HaveOccurred())
		element := &styleTestElement{metadata: StyleMetadata{Type: "button"}, inline: "padding"}
		_, err = sheet.Resolve(element, nil, element.inline)
		Expect(err).To(MatchError(ContainSubstring("malformed declaration")))
	})
})
