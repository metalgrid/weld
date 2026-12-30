package sdl3

import (
	"runtime"

	"github.com/jupiterrider/purego-sdl3/sdl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL application identity", func() {
	const (
		priorID  = "org.example.Prior"
		appID    = "org.example.App"
		otherID  = "org.example.Other"
		identity = sdl.HintAppID
	)

	It("keeps the owner's app ID while rejecting other sessions and opening shared windows", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer sdl.Quit()
		Expect(sdl.SetHintWithPriority(identity, priorID, sdl.HintOverride)).To(BeTrue())

		session, err := OpenSessionWithID(appID)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(session.Close()).To(Succeed()) }()
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
		Expect(sdl.GetHint(identity)).To(Equal(appID))

		other, err := OpenSessionWithID(otherID)
		Expect(err).To(MatchError(ContainSubstring("already owns SDL")))
		Expect(other).To(BeNil())
		Expect(sdl.GetHint(identity)).To(Equal(appID))

		options := PlatformOptions{Title: "identity", Width: 64, Height: 48, Backend: BackendRenderer, AppID: otherID}
		standalone, err := NewPlatformWithOptions(options)
		Expect(err).To(MatchError(ContainSubstring("already owns SDL")))
		Expect(standalone).To(BeNil())
		Expect(sdl.GetHint(identity)).To(Equal(appID))

		child, err := session.NewPlatformWithOptions(options)
		Expect(err).NotTo(HaveOccurred())
		Expect(sdl.GetHint(identity)).To(Equal(appID))
		Expect(child.Close()).To(Succeed())
		Expect(sdl.GetHint(identity)).To(Equal(appID))
		Expect(session.Close()).To(Succeed())
		Expect(sdl.GetHint(identity)).To(Equal(priorID))
	})

	DescribeTable("leaves the environment app ID alone when the requested ID is empty",
		func(open func() (*Session, error)) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			GinkgoT().Setenv(identity, priorID)
			sdl.Quit() // SDL caches its copy of the process environment.
			defer sdl.Quit()
			session, err := open()
			Expect(err).NotTo(HaveOccurred())
			defer func() { Expect(session.Close()).To(Succeed()) }()
			Expect(sdl.GetHint(identity)).To(Equal(priorID))
			Expect(session.Close()).To(Succeed())
			Expect(sdl.GetHint(identity)).To(Equal(priorID))
		},
		Entry("OpenSession", OpenSession),
		Entry("OpenSessionWithID", func() (*Session, error) { return OpenSessionWithID("") }),
	)

	DescribeTable("restores the environment app ID after closing the session",
		func(baseline string) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			GinkgoT().Setenv(identity, baseline)
			sdl.Quit()
			defer sdl.Quit()
			session, err := OpenSessionWithID(appID)
			Expect(err).NotTo(HaveOccurred())
			defer func() { Expect(session.Close()).To(Succeed()) }()
			Expect(sdl.GetHint(identity)).To(Equal(appID))
			Expect(session.Close()).To(Succeed())
			Expect(sdl.GetHint(identity)).To(Equal(baseline))
		},
		Entry("nonempty", priorID),
		Entry("empty", ""),
	)

	It("restores the previous app ID and releases ownership on video startup failure", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		Expect(sdl.SetHintWithPriority(identity, priorID, sdl.HintOverride)).To(BeTrue())
		defer sdl.Quit()
		Expect(sdl.SetHintWithPriority(sdl.HintVideoDriver, "weld-no-video", sdl.HintOverride)).To(BeTrue())

		failed, err := OpenSessionWithID(appID)
		Expect(err).To(MatchError(ContainSubstring("initialize video")))
		Expect(failed).To(BeNil())
		Expect(sdl.GetHint(identity)).To(Equal(priorID))

		next, err := OpenSessionWithID(otherID)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(next.Close()).To(Succeed()) }()
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
		Expect(sdl.GetHint(identity)).To(Equal(otherID))
	})

	It("applies a standalone app ID and restores it on close or window startup failure", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		Expect(sdl.SetHintWithPriority(identity, priorID, sdl.HintOverride)).To(BeTrue())
		defer sdl.Quit()
		options := PlatformOptions{Title: "standalone identity", Width: 64, Height: 48, Backend: BackendRenderer, AppID: appID}
		standalone, err := NewPlatformWithOptions(options)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(standalone.Close()).To(Succeed()) }()
		Expect(sdl.GetHint(identity)).To(Equal(appID))
		Expect(standalone.Close()).To(Succeed())
		Expect(sdl.GetHint(identity)).To(Equal(priorID))

		Expect(sdl.SetHintWithPriority(sdl.HintRenderDriver, "weld-no-renderer", sdl.HintOverride)).To(BeTrue())
		failed, err := NewPlatformWithOptions(options)
		Expect(err).To(MatchError(ContainSubstring("create window and renderer")))
		Expect(failed).To(BeNil())
		Expect(sdl.GetHint(identity)).To(Equal(priorID))
	})
})
