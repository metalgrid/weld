package window

import (
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Single-window timed close", func() {
	It("closes gracefully before the initial frame without running later callbacks", func() {
		p := &fakePlatform{size: testViewport, drawErr: errors.New("draw after close")}
		w, err := newWindow(p, &testElement{id: "root"})
		Expect(err).NotTo(HaveOccurred())

		var laterCalls int
		Expect(w.schedule("close", time.Now(), func(time.Time) error {
			return w.Close()
		})).To(BeTrue())
		Expect(w.schedule("later", time.Now(), func(time.Time) error {
			laterCalls++
			return nil
		})).To(BeTrue())

		Expect(w.run()).To(Succeed())
		Expect(p.frames).To(BeZero())
		Expect(laterCalls).To(BeZero())
	})

	It("still presents the initial frame when closing cannot wake the platform", func() {
		wakeErr := errors.New("wake failed")
		p := &fakePlatform{size: testViewport, wakeErr: wakeErr}
		w, err := newWindow(p, &testElement{id: "root"})
		Expect(err).NotTo(HaveOccurred())
		Expect(w.schedule("close", time.Now(), func(time.Time) error {
			Expect(w.Close()).To(MatchError(wakeErr))
			p.wakeErr = nil
			return nil
		})).To(BeTrue())
		p.idle = []func(){func() { p.quit() }}

		Expect(w.run()).To(Succeed())
		Expect(p.frames).To(Equal(1))
	})
})
