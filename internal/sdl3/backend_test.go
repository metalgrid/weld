package sdl3

import (
	"runtime"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Platform backend startup", func() {
	gpuUnavailable := "supported only on Linux/amd64"
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		gpuUnavailable = `requires Wayland, got video driver "dummy"`
	}

	DescribeTable("selects the SDL renderer without a GPU backend",
		func(mode Backend, fallsBack bool) {
			p, err := NewPlatformWithBackend("backend selection", 32, 24, mode)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(p.Close)
			Expect(p.Backend()).To(Equal(BackendRenderer))
			Expect(p.gpu).To(BeNil())
			Expect(sdl.GetRenderer(p.window)).To(BeIdenticalTo(p.renderer))
			Expect(sdl.GetWindows()).To(Equal([]*sdl.Window{p.window}))
			if fallsBack {
				Expect(p.FallbackReason()).To(MatchError(ContainSubstring(gpuUnavailable)))
			} else {
				Expect(p.FallbackReason()).NotTo(HaveOccurred())
			}
			frame, err := p.DrawFrame(ui.Color{A: 255}, nil, false)
			Expect(err).NotTo(HaveOccurred())
			Expect(frame).To(Equal(FrameResult{Presented: true}))
		},
		Entry("explicit renderer", BackendRenderer, false),
		Entry("auto fallback", BackendAuto, true),
	)

	It("fails closed and releases SDL on explicit GPU refusal", func() {
		p, err := NewPlatformWithBackend("explicit GPU on dummy", 32, 24, BackendGPU)
		Expect(err).To(MatchError(ContainSubstring(gpuUnavailable)))
		Expect(p).To(BeNil())
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())

		p, err = NewPlatform("new owner", 32, 24)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		Expect(p.Backend()).To(Equal(BackendRenderer))
		Expect(p.FallbackReason()).NotTo(HaveOccurred())
	})

	It("refuses an unknown backend without initializing SDL", func() {
		p, err := NewPlatformWithBackend("typo", 32, 24, "unknown")
		Expect(err).To(MatchError(ContainSubstring(`unknown rendering backend "unknown"`)))
		Expect(p).To(BeNil())
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())
	})

	It("reports both startup errors and releases SDL when fallback also fails", func() {
		p, err := NewPlatformWithBackend("oversized window", 1<<30, 24, BackendAuto)
		Expect(err).To(MatchError(ContainSubstring(gpuUnavailable)))
		Expect(err).To(MatchError(ContainSubstring("create window and renderer")))
		Expect(p).To(BeNil())
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())

		p, err = NewPlatform("new owner", 32, 24)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		Expect(sdl.GetWindows()).To(Equal([]*sdl.Window{p.window}))
	})
})
