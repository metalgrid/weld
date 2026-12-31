//go:build linux && !android

package sessionbus

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSessionBus(t *testing.T) { RegisterFailHandler(Fail); RunSpecs(t, "Local session bus") }

var _ = Describe("Session bus", func() {
	DescribeTable("parses only local Unix session bus socket addresses", func(address, want string) {
		Expect(unixSocket(address)).To(Equal(want))
	},
		Entry("escaped socket path", "unix:path=/run/user/1000/bus%2Ctest,guid=abcd", "/run/user/1000/bus,test"),
		Entry("abstract socket name", "unix:abstract=/tmp/bus+x", "@/tmp/bus+x"),
		Entry("relative socket path", "unix:path=bus", ""),
		Entry("ambiguous socket", "unix:path=/tmp/bus,abstract=other", ""),
		Entry("autolaunch", "autolaunch:", ""),
		Entry("nonlocal socket", "tcp:host=localhost,port=12345", ""),
	)
})
