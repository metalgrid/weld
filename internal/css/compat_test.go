package css_test

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
)

type declaration struct{ property, value string }

var _ = Describe("Bounded stylesheet fixtures", func() {
	DescribeTable("preserves selector boundaries and agrees with legacy declaration occurrences",
		func(source string, selectors []string) {
			legacy, err := ui.ParseStyleSheet(source)
			Expect(err).NotTo(HaveOccurred())
			var want []declaration
			Expect(legacy.Validate(func(property, value string) error {
				want = append(want, declaration{property, value})
				return nil
			})).To(Succeed())

			doc, err := css.Lex(source)
			Expect(err).NotTo(HaveOccurred())
			gotSelectors, got := fixtureOccurrences(doc)
			Expect(gotSelectors).To(Equal(selectors))
			Expect(got).To(Equal(want))
		},
		// These fixtures mirror ui/style_test.go and ui/widget/style_resolver_test.go.
		Entry("specificity and source order", `
			.primary { padding: 1; }
			#save { padding: 2; }
			button { padding: 3; }
		`, []string{".primary", "#save", "button"}),
		Entry("state selectors", `button { padding: 4; } button:hover { padding: 9; }`,
			[]string{"button", "button:hover"}),
		Entry("shorthand and longhand order", `button { margin: 1; margin-left: 9; }`,
			[]string{"button"}),
		Entry("overridden declaration occurrences", `button { padding: nope; padding: 8; }`,
			[]string{"button"}),
		Entry("bounded visual declaration", `button { gradient: linear-gradient(to right, #01020304, #05060708); }`,
			[]string{"button"}),
	)

	It("leaves selector semantics with Weld", func() {
		// Existing negative fixture from ui/style_test.go.
		const source = `button:visited { padding: 1; }`
		_, err := css.Lex(source)
		Expect(err).NotTo(HaveOccurred())
		_, err = ui.ParseStyleSheet(source)
		Expect(err).To(MatchError(ContainSubstring("unsupported pseudo-class")))
	})
})

// fixtureOccurrences projects the token boundaries in the existing flat rule
// fixtures. This is not a selector parser or a second style resolver.
func fixtureOccurrences(doc css.Document) ([]string, []declaration) {
	var selectors []string
	var declarations []declaration
	depth, start, colon := 0, 0, -1
	emit := func(end int) {
		if strings.TrimSpace(doc.Source[start:end]) == "" {
			return
		}
		Expect(colon).To(BeNumerically(">=", start))
		declarations = append(declarations, declaration{
			strings.TrimSpace(doc.Source[start:colon]),
			strings.TrimSpace(doc.Source[colon+1 : end]),
		})
	}
	for _, token := range doc.Tokens {
		span := token.Span
		switch token.Kind {
		case css.Open, css.Function:
			if depth == 0 {
				Expect(doc.Source[span.Start:span.End]).To(Equal("{"))
				selectors = append(selectors, strings.TrimSpace(doc.Source[start:span.Start]))
				start, colon = span.End, -1
			}
			depth++
		case css.Close:
			depth--
			if depth == 0 {
				emit(span.Start)
				start = span.End
			}
		case css.Colon:
			if depth == 1 && colon == -1 {
				colon = span.Start
			}
		case css.Semicolon:
			if depth == 1 {
				emit(span.Start)
				start, colon = span.End, -1
			}
		}
	}
	Expect(strings.TrimSpace(doc.Source[start:])).To(BeEmpty())
	return selectors, declarations
}
