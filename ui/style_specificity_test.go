package ui

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Legacy stylesheet specificity", func() {
	It("ranks 256 repeated class tests above 255 even when the stronger rule comes first", func() {
		sheet, err := ParseStyleSheet(strings.Repeat(".primary", 256) + " { padding: 8; } " +
			strings.Repeat(".primary", 255) + " { padding: 4; }")
		Expect(err).NotTo(HaveOccurred())

		element := &styleTestElement{metadata: StyleMetadata{Classes: []string{"primary"}}}
		Expect(sheet.Resolve(element, nil, "")).To(Equal(StyleDeclarations{"padding": "8"}))
	})
})
