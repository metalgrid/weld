package css_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/metalgrid/weld/internal/css"
)

type declaration struct{ property, value string }

var _ = Describe("Bounded stylesheet fixtures", func() {
	DescribeTable("preserves selector boundaries and declaration occurrences",
		func(source string, selectors []string, declarations []declaration) {
			sheet, err := css.Parse("fixture.css", source)
			Expect(err).NotTo(HaveOccurred())
			var gotSelectors []string
			var gotDeclarations []declaration
			for i := range sheet.RuleCount() {
				rule := sheet.Rule(i)
				for j := range rule.SelectorCount() {
					gotSelectors = append(gotSelectors, rule.Selector(j).Text())
				}
				for j := range rule.DeclarationCount() {
					d := rule.Declaration(j)
					gotDeclarations = append(gotDeclarations, declaration{d.Name().Text(), d.Value().Text()})
				}
			}
			Expect(gotSelectors).To(Equal(selectors))
			Expect(gotDeclarations).To(Equal(declarations))
		},
		Entry("specificity and source order", `
			.primary { padding: 1; }
			#save { padding: 2; }
			button { padding: 3; }
		`, []string{".primary", "#save", "button"}, []declaration{{"padding", "1"}, {"padding", "2"}, {"padding", "3"}}),
		Entry("state selectors", `button { padding: 4; } button:hover { padding: 9; }`,
			[]string{"button", "button:hover"}, []declaration{{"padding", "4"}, {"padding", "9"}}),
		Entry("shorthand and longhand order", `button { margin: 1; margin-left: 9; }`,
			[]string{"button"}, []declaration{{"margin", "1"}, {"margin-left", "9"}}),
		Entry("overridden declaration occurrences", `button { padding: nope; padding: 8; }`,
			[]string{"button"}, []declaration{{"padding", "nope"}, {"padding", "8"}}),
		Entry("bounded visual declaration", `button { gradient: linear-gradient(to right, #01020304, #05060708); }`,
			[]string{"button"}, []declaration{{"gradient", "linear-gradient(to right, #01020304, #05060708)"}}),
	)

	It("leaves selector semantics to the compiler", func() {
		const source = `button:visited { padding: 1; }`
		_, err := css.Parse("fixture.css", source)
		Expect(err).NotTo(HaveOccurred())
		_, err = css.CompileSparse(nil, []css.Source{{Name: "fixture.css", Text: source}}, nil, nil)
		Expect(err).To(MatchError(ContainSubstring("unsupported pseudo-class")))
	})
})
