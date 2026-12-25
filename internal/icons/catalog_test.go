package icons

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestIcons(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Icons Suite")
}

var _ = Describe("Prism icon catalog", func() {
	It("contains unique names and runes", func() {
		Expect(Catalog).NotTo(BeEmpty())
		names := make(map[string]bool, len(Catalog))
		runes := make(map[rune]bool, len(Catalog))
		for _, icon := range Catalog {
			Expect(icon.Name).NotTo(BeEmpty())
			Expect(names[icon.Name]).To(BeFalse(), icon.Name)
			Expect(runes[icon.Rune]).To(BeFalse(), icon.Name)
			Expect(icon.Rune).To(BeNumerically(">", 0), icon.Name)
			names[icon.Name] = true
			runes[icon.Rune] = true
		}
	})

	It("embeds the font and its open license", func() {
		Expect(FontIdentifier).To(Equal("prism-icons"))
		Expect(FontTTF).NotTo(BeEmpty())
		Expect(FontTTF[:4]).To(Equal([]byte{0, 1, 0, 0}))
		Expect(License).To(ContainSubstring("SIL Open Font License"))
		Expect(License).To(ContainSubstring("Font Awesome"))
	})
})
