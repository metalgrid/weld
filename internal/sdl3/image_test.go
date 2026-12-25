package sdl3

import (
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Nine-tile rendering", func() {
	It("renders a nine-slice image", func() {
		platform, err := NewPlatform("nine tile test", 128, 128)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)

		path := filepath.Join(GinkgoT().TempDir(), "nine.png")
		file, err := os.Create(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(png.Encode(file, image.NewRGBA(image.Rect(0, 0, 12, 12)))).To(Succeed())
		Expect(file.Close()).To(Succeed())

		Expect(platform.Render([]ui.PaintCommand{{
			Type: ui.PaintNineTile,
			Rect: ui.Rect{X: 10, Y: 10, Width: 80, Height: 80},
			NineTile: &ui.NineTile{
				Path:  path,
				Slice: ui.Edges{Left: 3, Right: 3, Top: 3, Bottom: 3},
			},
		}})).To(Succeed())
	})
})
