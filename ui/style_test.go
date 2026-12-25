package ui

import (
	"errors"
	"strings"
	"testing"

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

type styleTestIDElement struct {
	Element
	calls int
}

func (e *styleTestIDElement) ID() ID {
	e.calls++
	if e.calls == 1 {
		return "42"
	}
	return "43"
}

var _ = Describe("StyleSheet", func() {
	// These fixtures pin Resolve and Validate outputs from the compatibility implementation.
	DescribeTable("preserves legacy cascade results",
		func(source string, defaults StyleDeclarations, inline string, want StyleDeclarations) {
			sheet, err := ParseStyleSheet(source)
			Expect(err).NotTo(HaveOccurred())
			element := &styleTestElement{id: "42", metadata: StyleMetadata{Type: "2Panel", Classes: []string{"7hot"}},
				state: StateMetadata{Hover: true, Focus: true, Active: true}}
			got, err := sheet.Resolve(element, defaults, inline)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(want))
		},
		Entry("uses the strongest matching selector in a list", `
			.7hot, #42 { from-first: raw(1, 2); }
			2Panel.7hot { from-first: wrong; }
			.7hot, #43 { from-second: wrong; }
			2Panel.7hot { from-second: keep !important; }
			2panel#42, .7HOT, 2Panel:disabled { from-first: wrong; }
		`, nil, "", StyleDeclarations{"from-first": "raw(1, 2)", "from-second": "keep !important"}),
		Entry("counts repeated classes and states without requiring duplicate subject entries", `
			.7hot.7hot { classes: both; }
			2Panel.7hot { classes: one; }
			:hover:hover:focus:active { states: all; }
			2Panel:hover:focus:active { states: fewer; }
			2Panel:hover:focus:disabled { states: wrong; }
		`, nil, "", StyleDeclarations{"classes": "both", "states": "all"}),
		Entry("does not carry any number of class tests into the ID tier",
			"#42 { winner: id } 2Panel"+strings.Repeat(".7hot", 256)+" { winner: classes }",
			nil, "", StyleDeclarations{"winner": "id"}),
		Entry("keeps shorthand, alias, raw value and origin order", `
			#42 { margin: 1 2 3; margin-left: var(--raw); COLOR: Weird; }
			#42 { margin-top: calc(3 + 4); font-family: "A:B"; background-slice: 1 2 3 4 5; }
			.7hot { margin: wrong; text-color: wrong; }
		`, StyleDeclarations{"color": "default-key", "margin-right": "default"}, "margin-bottom: 8; background: a:b",
			StyleDeclarations{"color": "default-key", "text-color": "Weird", "margin-top": "calc(3 + 4)", "margin-right": "2",
				"margin-bottom": "8", "margin-left": "var(--raw)", "font-path": `"A:B"`, "background-slice": "1 2 3 4 5", "background-path": "a:b"}),
	)

	It("reads the element ID only for ID tests that reach it", func() {
		sheet, err := ParseStyleSheet(`
			button { value: first; }
			other#42 { value: wrong; }
			#42, #43 { first-match: ok; }
			#43 { second-rule: ok; }
		`)
		Expect(err).NotTo(HaveOccurred())
		element := &styleTestIDElement{}
		got, err := sheet.Resolve(element, nil, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(StyleDeclarations{"first-match": "ok", "second-rule": "ok"}))
		Expect(element.calls).To(Equal(3))
	})

	It("keeps nil resolution, copies defaults, and does not infer inline declarations", func() {
		sheet, err := ParseStyleSheet(`#42 { value: sheet; }`)
		Expect(err).NotTo(HaveOccurred())
		element := &styleTestElement{id: "42", inline: "value: ignored"}
		defaults := StyleDeclarations{"value": "default"}
		Expect(sheet.Resolve(element, defaults, "")).To(Equal(StyleDeclarations{"value": "sheet"}))
		Expect(sheet.Resolve(nil, defaults, "value: inline")).To(Equal(StyleDeclarations{"value": "inline"}))
		var absent *StyleSheet
		Expect(absent.Resolve(element, defaults, "value: inline")).To(Equal(StyleDeclarations{"value": "inline"}))
		Expect(absent.Resolve(nil, nil, "")).To(Equal(StyleDeclarations{}))
		Expect(absent.Validate(nil)).To(Succeed())
		got, err := absent.Resolve(nil, defaults, "value")
		Expect(got).To(BeNil())
		Expect(err).To(MatchError(`style: inline declarations: style: malformed declaration "value"`))
		Expect(defaults).To(Equal(StyleDeclarations{"value": "default"}))
	})

	It("validates every original occurrence in order before applying aliases or shorthand", func() {
		sheet, err := ParseStyleSheet(`#42 { COLOR: first; text-color: second; color: third; } .other { margin: 1 2; margin-left: 9; }`)
		Expect(err).NotTo(HaveOccurred())
		var seen []string
		invalid := errors.New("unusable")
		validate := func(property, value string) error {
			seen = append(seen, property+"="+value)
			return invalid
		}
		err = sheet.Validate(validate)
		Expect(seen).To(Equal([]string{"color=first", "text-color=second", "color=third", "margin=1 2", "margin-left=9"}))
		Expect(errors.Is(err, invalid)).To(BeTrue())
		Expect(err).To(MatchError("style: color: unusable\nstyle: text-color: unusable\nstyle: color: unusable\nstyle: margin: unusable\nstyle: margin-left: unusable"))
		seen = nil
		Expect(ValidateInlineStyle("margin: 1; margin: 2", validate)).To(MatchError("style: margin: unusable\nstyle: margin: unusable"))
		Expect(seen).To(Equal([]string{"margin=1", "margin=2"}))
		seen = nil
		Expect(ValidateInlineStyle("margin: 1; broken", validate)).To(MatchError(`style: malformed declaration "broken"`))
		Expect(seen).To(BeEmpty())
	})

	It("preserves combined selector and declaration diagnostics", func() {
		sheet, err := ParseStyleSheet(`} #42#42, :Hover, :root, , button/**/.x, button .x { missing; bad.name: ok; } trailing`)
		Expect(sheet).To(BeNil())
		Expect(err).To(MatchError(strings.Join([]string{
			`style: unexpected closing brace`,
			`style: multiple IDs in selector "#42#42"`,
			`style: unsupported pseudo-class "Hover"`,
			`style: unsupported pseudo-class "root"`,
			`style: empty selector`,
			`style: invalid selector "button/**/.x"`,
			`style: invalid selector "button .x"`,
			`style: malformed declaration "missing"`,
			`style: invalid property "bad.name"`,
			`style: missing declaration block`,
		}, "\n")))
	})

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

func BenchmarkStyleSheetResolve(b *testing.B) {
	sheet, err := ParseStyleSheet(`
		other#42, button:disabled { padding: 1; }
		.primary, #42 { margin: 1 2; color: raw; padding: 2; }
		button.primary:hover { margin: 3; padding: 3; }
		button#42.primary:hover { padding: 4; }
	`)
	if err != nil {
		b.Fatal(err)
	}
	element := &styleTestElement{id: "42", metadata: StyleMetadata{Type: "button", Classes: []string{"primary"}}, state: StateMetadata{Hover: true}}
	defaults := StyleDeclarations{"padding": "0", "item-gap": "4"}
	b.ReportAllocs()
	for b.Loop() {
		got, err := sheet.Resolve(element, defaults, "margin-left: 9")
		if err != nil || got["padding"] != "4" || got["margin-left"] != "9" {
			b.Fatalf("unexpected result: %v, %v", got, err)
		}
	}
}
