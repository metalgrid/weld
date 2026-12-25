package main

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDemo(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Demo Suite")
}

var _ = Describe("demo window dimensions", func() {
	d := &demo{}

	It("defaults to 1024 by 720", func() {
		Expect(windowWidth).To(Equal(1024))
		Expect(windowHeight).To(Equal(720))
	})

	DescribeTable("accepts reproducible demo sizes",
		func(width, height int) {
			Expect(d.validateDimensions(width, height)).To(Succeed())
		},
		Entry("compact", 640, 480),
		Entry("default", 1024, 720),
	)

	DescribeTable("rejects invalid or excessive dimensions",
		func(width, height int, message string) {
			Expect(d.validateDimensions(width, height)).To(MatchError(ContainSubstring(message)))
		},
		Entry("zero width", 0, 480, "demo: width must be positive"),
		Entry("negative height", 640, -1, "demo: height must be positive"),
		Entry("excessive width", maxDimension+1, 720, "demo: width must not exceed"),
		Entry("excessive height", 1024, maxDimension+1, "demo: height must not exceed"),
	)

	It("reports independent dimension errors together", func() {
		err := d.validateDimensions(0, maxDimension+1)
		Expect(err).To(MatchError(And(
			ContainSubstring("demo: width must be positive"),
			ContainSubstring("demo: height must not exceed"),
		)))
	})
})
