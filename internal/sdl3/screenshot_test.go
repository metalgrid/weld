package sdl3

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL screenshots", func() {
	It("writes a PNG screenshot", func() {
		platform, err := NewPlatform("screenshot test", 32, 32)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)
		Expect(platform.Clear(0, 0, 0, 255)).To(Succeed())
		path := filepath.Join(GinkgoT().TempDir(), "shot.png")
		Expect(platform.Screenshot(path)).To(Succeed())
		info, err := os.Stat(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Size()).To(BeNumerically(">", 0))
	})
})
