//go:build !linux || android

package window

import (
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("An unsupported accessibility platform", func() {
	It("returns an unsupported error for an explicit application name", func() {
		transport, err := openAccessibilityTransport("Application", nil)
		Expect(err).To(MatchError(errors.ErrUnsupported))
		Expect(transport).To(BeNil())
	})

	It("allows accessibility to remain disabled", func() {
		transport, err := openAccessibilityTransport("", nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(transport).To(BeNil())
	})
})
