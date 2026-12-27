package sdl3

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Platform font options", func() {
	It("installs the font snapshot before starting the backend", func() {
		// newPlatform receives a prepared snapshot. This test does not need
		// a real backend or a valid face to check what it passes to startup.
		var font ui.Font
		fonts := map[string]ui.Font{"custom": font}
		unavailable := errors.New("test GPU unavailable")
		session := &Session{}
		p, err := session.newPlatform(PlatformOptions{Backend: BackendGPU, Fonts: fonts}, func(p *Platform, _ string, _, _ int32) error {
			Expect(p.fonts).To(Equal(fonts))
			return unavailable
		})
		Expect(p).To(BeNil())
		Expect(err).To(MatchError(unavailable))
	})
})
