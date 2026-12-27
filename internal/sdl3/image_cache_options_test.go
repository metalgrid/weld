package sdl3

import (
	"errors"
	"runtime"

	"github.com/jupiterrider/purego-sdl3/sdl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Image cache options", func() {
	const defaultBytes int64 = 64 << 20
	const oneGiB int64 = 1 << 30

	It("applies the standalone window budget without leaking it to the next window", func() {
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		GinkgoT().Setenv("SDL_RENDER_DRIVER", "software")
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		for _, tc := range []struct{ budget, want int64 }{{oneGiB, oneGiB}, {0, defaultBytes}} {
			p, err := NewPlatformWithOptions(PlatformOptions{
				Title: "standalone", Width: 64, Height: 48, Backend: BackendRenderer, ImageCacheBytes: tc.budget,
			})
			Expect(err).NotTo(HaveOccurred())
			got := p.imageCacheBytes
			Expect(p.Close()).To(Succeed())
			Expect(got).To(Equal(tc.want))
		}
		p, err := NewPlatformWithOptions(PlatformOptions{
			Title: "invalid", Width: 64, Height: 48, Backend: BackendRenderer, ImageCacheBytes: -1,
		})
		Expect(p).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("image cache bytes must not be negative")))
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())
	})

	It("keeps independent budgets for shared-session windows and rejects a negative one", withSDLSession(func(session *Session) {
		options := PlatformOptions{Title: "first", Width: 64, Height: 48, Backend: BackendRenderer, ImageCacheBytes: oneGiB}
		first, err := session.NewPlatformWithOptions(options)
		Expect(err).NotTo(HaveOccurred())

		options.Title, options.ImageCacheBytes = "second", 0
		second, err := session.NewPlatformWithOptions(options)
		Expect(err).NotTo(HaveOccurred())
		Expect(first.imageCacheBytes).To(Equal(oneGiB))
		Expect(second.imageCacheBytes).To(Equal(defaultBytes))

		options.Title, options.ImageCacheBytes = "invalid", -1
		rejected, err := session.NewPlatformWithOptions(options)
		Expect(rejected).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("image cache bytes must not be negative")))
		Expect(sdl.GetWindows()).To(ConsistOf(first.window, second.window))
	}))

	It("makes the per-window budget available at GPU startup and retains it on fallback", withSDLSession(func(session *Session) {
		options := PlatformOptions{Title: "automatic", Width: 64, Height: 48, Backend: BackendAuto, ImageCacheBytes: oneGiB}
		unavailable := errors.New("test GPU unavailable")
		p, err := session.newPlatform(options, func(p *Platform, _ string, _, _ int32) error {
			Expect(p.imageCacheBytes).To(Equal(oneGiB))
			return unavailable
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Backend()).To(Equal(BackendRenderer))
		Expect(p.FallbackReason()).To(MatchError(unavailable))
		Expect(p.imageCacheBytes).To(Equal(oneGiB))
	}))
})
