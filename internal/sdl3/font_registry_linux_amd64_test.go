package sdl3

import (
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"image"
	"testing/fstest"
)

// Standalone probes use only the embedded identifiers.
var (
	newGPUFontKey   = fontRegistry(nil).gpuKey
	prepareGPUPaint = fontRegistry(nil).prepareGPUPaint
)

var _ = Describe("Window font registry", func() {
	It("rejects unsupported color and SDF glyphs without a device failure", func() {
		var geometry gpuAtlasGeometry
		for _, kind := range []ttf.ImageType{ttf.ImageColor, ttf.ImageSDF} {
			err := geometry.appendRun(&ttf.GPUAtlasDrawSequence{ImageType: kind}, gpuAtlasRun{}, image.Rect(0, 0, 8, 8), 8, 8)
			Expect(err).To(MatchError(errApplicationFont))
		}
	})
	load := func(data []byte) ui.Font {
		f, err := ui.LoadFontFS(fstest.MapFS{"face": {Data: data}}, "face")
		Expect(err).NotTo(HaveOccurred())
		return f
	}
	It("rejects reserved and invalid names and charges each unique face once", func() {
		mono := load(gomono.TTF)
		for _, name := range []string{"", GoRegularFontIdentifier, GoMonoFontIdentifier, icons.FontIdentifier, "/tmp/face", "..\\face", "\x00", "\xff", "   "} {
			_, err := snapshotFonts(map[string]ui.Font{name: mono}, 0)
			Expect(err).To(HaveOccurred(), name)
		}
		fonts := map[string]ui.Font{"mono": mono, "alias": load(gomono.TTF), "bold": load(gobold.TTF)}
		budget := int64(len(gomono.TTF) + len(gobold.TTF))
		_, err := snapshotFonts(fonts, budget-1)
		Expect(err).To(HaveOccurred())
		snapshot, err := snapshotFonts(fonts, budget)
		Expect(err).NotTo(HaveOccurred())
		clear(fonts)
		for _, size := range []float32{18, 512} {
			key := func(name string) gpuFontKey {
				k, err := snapshot.gpuKey(name, size)
				Expect(err).NotTo(HaveOccurred())
				Expect(k.size64).To(Equal(uint16(size * 64)))
				return k
			}
			Expect(key("mono")).To(Equal(key("alias")))
			Expect(key("bold")).NotTo(Equal(key("mono")))
			Expect(key("bold")).NotTo(Equal(key("")))
		}
	})
})
