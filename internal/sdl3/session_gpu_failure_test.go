package sdl3

import (
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL session GPU failure", func() {
	It("falls back from ordinary startup errors but rejects terminal loss without creating a renderer", withSDLSession(func(session *Session) {
		unavailable := errors.New("test: device unavailable")
		fallback, err := session.newPlatform(PlatformOptions{Title: "fallback", Width: 64, Height: 48, Backend: BackendAuto}, func(*Platform, string, int32, int32) error {
			return unavailable
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(fallback.Backend()).To(Equal(BackendRenderer))
		Expect(fallback.FallbackReason()).To(MatchError(unavailable))

		loss := fmt.Errorf("test: claim window: %w", ErrGPUDeviceFailed)
		failed, err := session.newPlatform(PlatformOptions{Title: "device loss", Width: 64, Height: 48, Backend: BackendAuto}, func(*Platform, string, int32, int32) error {
			return loss
		})
		Expect(failed).To(BeNil())
		Expect(err).To(MatchError(ErrGPUDeviceFailed))
		Expect(err).To(MatchError(loss))
		Expect(sdl.GetWindows()).To(ConsistOf(fallback.window))
		for _, backend := range []Backend{BackendRenderer, BackendGPU, BackendAuto} {
			failed, err := session.NewPlatform("must not reopen", 64, 48, backend)
			Expect(failed).To(BeNil())
			Expect(err).To(MatchError(loss))
		}
		Expect(fallback.DrawFrame(ui.Color{A: 255}, nil, false)).Error().To(MatchError(ErrGPUDeviceFailed))
	}))
})
