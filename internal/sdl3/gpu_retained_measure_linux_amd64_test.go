package sdl3

import (
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func withOfflineGPUMeasurement(run func(*gpuPaintRenderer)) func() {
	return withSDLSession(func(session *Session) {
		Expect(session.ensureTTF()).To(Succeed())
		regular := new(nativeFont)
		Expect(regular.open(goregular.TTF, 20)).To(Succeed())
		mono := new(nativeFont)
		Expect(mono.open(gomono.TTF, 20)).To(Succeed())
		regularKey, err := newGPUFontKey("", 20)
		Expect(err).NotTo(HaveOccurred())
		monoKey, err := newGPUFontKey(GoMonoFontIdentifier, 20)
		Expect(err).NotTo(HaveOccurred())
		renderer := &gpuPaintRenderer{atlas: &gpuAtlasResources{fonts: []gpuFontEntry{
			{key: regularKey, font: regular}, {key: monoKey, font: mono},
		}}}
		atlas := renderer.atlas
		defer func() {
			atlas.retained.clear()
			for _, entry := range atlas.fonts {
				entry.font.close()
			}
		}()
		run(renderer)
	})
}

func addOfflineGPURetained(renderer *gpuPaintRenderer, face fontSource, text string, vertices int) gpuRetainedKey {
	key := gpuRetainedKey{font: renderer.atlas.fontFor(gpuFontKey{face: face, size64: 20 * 64}), text: text}
	Expect(key.font).NotTo(BeNil())
	nativeText := ttf.CreateText(nil, key.font, text, uint64(len(text)))
	Expect(nativeText).NotTo(BeNil())
	Expect(renderer.atlas.retained.add(key, nativeText, vertices)).To(BeTrue())
	return key
}

var _ = Describe("retained GPU paint measurement", func() {
	It("measures cold, stores only an existing result, and reuses it without promotion", withOfflineGPUMeasurement(func(renderer *gpuPaintRenderer) {
		const text = "retained"
		fresh, err := renderer.measureText(text, "", 20)
		Expect(err).NotTo(HaveOccurred())
		Expect(renderer.atlas.retained.entries).To(BeEmpty())
		addOfflineGPURetained(renderer, gpuAtlasRegular, text, 6)

		fontKey, err := newGPUFontKey(GoRegularFontIdentifier, 20.001)
		Expect(err).NotTo(HaveOccurred())
		regularFont := renderer.atlas.fontFor(fontKey)
		retained, err := renderer.measureTextWithFont(regularFont, text, func(_ *ttf.Font, got string, length uint64, width, height *int32) bool {
			Expect(got).To(Equal(text))
			Expect(length).To(Equal(uint64(len(text))))
			*width, *height = 37, 19
			return true
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(retained).To(Equal(ui.Size{Width: 37, Height: 19}))
		cache := &renderer.atlas.retained
		addOfflineGPURetained(renderer, gpuAtlasRegular, "other", 6)
		cache.frame = 9
		entry := cache.peek(gpuRetainedKey{font: regularFont, text: text})
		entry.frame = 2
		oldest := cache.lru.Front()
		warm, err := renderer.measureText(text, GoRegularFontIdentifier, 20.001)
		Expect(err).NotTo(HaveOccurred())
		Expect(warm).To(Equal(ui.Size{Width: 37, Height: 19}))
		Expect(cache.peek(gpuRetainedKey{font: regularFont, text: text})).To(BeIdenticalTo(entry))
		Expect(entry.frame).To(Equal(uint64(2)))
		Expect(cache.frame).To(Equal(uint64(9)))
		Expect(cache.lru.Front()).To(BeIdenticalTo(oldest))

		cache.clear()
		refreshed, err := renderer.measureText(text, "", 20)
		Expect(err).NotTo(HaveOccurred())
		Expect(refreshed).To(Equal(fresh))
		Expect(refreshed).NotTo(Equal(retained))
	}))

	It("validates through measureText even when a valid entry exists", withOfflineGPUMeasurement(func(renderer *gpuPaintRenderer) {
		key := addOfflineGPURetained(renderer, gpuAtlasRegular, "cached", 6)
		entry := renderer.atlas.retained.peek(key)
		entry.width, entry.height, entry.measurementValid = 37, 19, true

		for _, text := range []string{"bad\n", "\xff", strings.Repeat("a", gpuAtlasMaxUTF8+1)} {
			_, err := renderer.measureText(text, "", 20)
			Expect(err).To(MatchError(ContainSubstring("invalid single-line UTF-8 text")))
		}
		_, err := renderer.measureText("cached", "external.ttf", 20)
		Expect(err).To(MatchError(ContainSubstring("unsupported font")))
		_, err = renderer.measureText("cached", "", 1)
		Expect(err).To(MatchError(ContainSubstring("unsupported font size")))
		Expect(entry.width).To(Equal(int32(37)))
		Expect(entry.height).To(Equal(int32(19)))
	}))

	It("keeps zero dimensions as a valid retained result", withOfflineGPUMeasurement(func(renderer *gpuPaintRenderer) {
		key := addOfflineGPURetained(renderer, gpuAtlasRegular, "empty", 0)
		entry := renderer.atlas.retained.peek(key)
		entry.measurementValid = true

		size, err := renderer.measureText("empty", "", 20)
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(BeZero())
	}))

	It("keys retained measurements by actual face and effective size", withOfflineGPUMeasurement(func(renderer *gpuPaintRenderer) {
		const text = "same"
		regular := addOfflineGPURetained(renderer, gpuAtlasRegular, text, 6)
		entry := renderer.atlas.retained.peek(regular)
		entry.width, entry.height, entry.measurementValid = 37, 19, true

		for _, test := range []struct {
			face string
			size float32
		}{{GoMonoFontIdentifier, 20}, {GoRegularFontIdentifier, 21}} {
			font, err := renderer.textFont(text, test.face, test.size)
			Expect(err).NotTo(HaveOccurred())
			var width, height int32
			Expect(ttf.GetStringSize(font, text, uint64(len(text)), &width, &height)).To(BeTrue())
			got, err := renderer.measureText(text, test.face, test.size)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(ui.Size{Width: float32(width), Height: float32(height)}))
		}
		Expect(renderer.atlas.retained.entries).To(HaveLen(1))
		Expect(entry.width).To(Equal(int32(37)))
	}))

	It("retains the existing guards and failure semantics", withOfflineGPUMeasurement(func(renderer *gpuPaintRenderer) {
		key := addOfflineGPURetained(renderer, gpuAtlasRegular, "cached", 6)
		entry := renderer.atlas.retained.peek(key)
		entry.width, entry.height, entry.measurementValid = 37, 19, true
		renderer.painting = true
		_, err := renderer.measureText("cached", "", 20)
		Expect(err).To(MatchError(ContainSubstring("while paint is in use")))
		renderer.painting = false
		renderer.atlas = nil
		_, err = renderer.measureText("cached", "", 20)
		Expect(err).To(MatchError("sdl3 gpu: paint renderer is closed"))
	}))

	It("stores only successful results and measures again after eviction", withOfflineGPUMeasurement(func(renderer *gpuPaintRenderer) {
		key := addOfflineGPURetained(renderer, gpuAtlasRegular, "old", gpuRetainedMaxVertices)
		entry := renderer.atlas.retained.peek(key)
		fail := true
		calls := 0
		measure := func(_ *ttf.Font, _ string, _ uint64, width, height *int32) bool {
			calls++
			if fail {
				sdl.SetError("injected measurement failure")
				return false
			}
			*width, *height = 23, 29
			return true
		}
		font := renderer.atlas.fonts[0].font.font

		_, err := renderer.measureTextWithFont(font, "old", measure)
		Expect(err).To(MatchError(ContainSubstring("measure GPU paint text: injected measurement failure")))
		Expect(entry.measurementValid).To(BeFalse())
		fail = false
		size, err := renderer.measureTextWithFont(font, "old", measure)
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 23, Height: 29}))
		Expect(entry.measurementValid).To(BeTrue())

		renderer.atlas.retained.frame++
		addOfflineGPURetained(renderer, gpuAtlasRegular, "new", 1)
		Expect(renderer.atlas.retained.peek(key)).To(BeNil())
		size, err = renderer.measureTextWithFont(font, "old", measure)
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 23, Height: 29}))
		Expect(calls).To(Equal(3))
		Expect(renderer.atlas.retained.entries).To(HaveLen(1))
	}))
})
