package sdl3

import (
	"math"
	"runtime"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func withIdleEventPlatform(run func(*Platform)) func() {
	return func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatform("event wait", 64, 48)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		sdl.PumpEvents()
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		run(p)
	}
}

func expectTimedEvent(p *Platform, timeout time.Duration, want EventResult, received bool) {
	GinkgoHelper()
	result, ok, err := p.WaitEventTimeout(timeout)
	Expect(err).NotTo(HaveOccurred())
	Expect(ok).To(Equal(received))
	Expect(result).To(Equal(want))
}

var _ = Describe("SDL event waiting", func() {
	It("bounds idle waits and ignores a stale native error", withIdleEventPlatform(func(p *Platform) {
		const timeout = 25 * time.Millisecond
		sdl.SetError("stale error")
		start := time.Now()
		result, ok, err := p.WaitEventTimeout(timeout)
		elapsed := time.Since(start)
		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeFalse())
		Expect(result).To(BeZero())
		Expect(elapsed).To(BeNumerically(">=", timeout))
		Expect(elapsed).To(BeNumerically("<", time.Second))
		expectTimedEvent(p, 0, EventResult{}, false)
	}))

	It("rounds a positive submillisecond timeout up instead of polling", withIdleEventPlatform(func(p *Platform) {
		start := time.Now()
		result, ok, err := p.WaitEventTimeout(time.Nanosecond)
		elapsed := time.Since(start)
		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeFalse())
		Expect(result).To(BeZero())
		Expect(elapsed).To(BeNumerically(">=", time.Millisecond))
	}))

	It("rejects invalid timeouts and event waits on a closed Platform", withIdleEventPlatform(func(p *Platform) {
		for _, timeout := range []time.Duration{-time.Nanosecond, math.MaxInt32*time.Millisecond + time.Nanosecond} {
			result, ok, err := p.WaitEventTimeout(timeout)
			Expect(result).To(BeZero())
			Expect(ok).To(BeFalse())
			Expect(err).To(MatchError(ContainSubstring("event timeout out of range")))
		}
		Expect(p.Close()).To(Succeed())
		_, err := p.WaitEvent()
		Expect(err).To(MatchError(ContainSubstring("Platform is closed")))
		_, _, err = p.WaitEventTimeout(time.Millisecond)
		Expect(err).To(MatchError(ContainSubstring("Platform is closed")))
	}))

	It("rejects waits when the native event subsystem was never initialized", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		// Simulate failure below the Platform's liveness check without tearing
		// down a live window or renderer behind its owner's back.
		p := &Platform{window: new(sdl.Window), session: &Session{standalone: true}}
		_, err := p.WaitEvent()
		Expect(err).To(MatchError(ContainSubstring("sdl3: wait for event:")))
		_, ok, err := p.WaitEventTimeout(time.Millisecond)
		Expect(ok).To(BeFalse())
		Expect(err).To(MatchError(ContainSubstring("video subsystem is not initialized")))
	})

	It("processes focus, IME cancellation, and input in queue order across wait and poll", withIdleEventPlatform(func(p *Platform) {
		p.windowFocused = true
		Expect(p.SetTextInput(ui.TextInputIntent{Owner: "field", Mode: ui.TextInputText})).To(Succeed())

		buffer := []byte("日本\x00")
		var pin runtime.Pinner
		pin.Pin(&buffer[0])
		defer pin.Unpin()
		pushWindow := func(typ sdl.EventType, id sdl.WindowID) {
			var raw sdl.Event
			e := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
			e.Type, e.WindowID = typ, id
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
		}
		pushText := func(typ sdl.EventType) {
			var raw sdl.Event
			e := (*rawTextEvent)(unsafe.Pointer(&raw))
			e.Type, e.windowID, e.text = typ, p.windowID, &buffer[0]
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
		}
		pushWindow(sdl.EventWindowFocusLost, p.windowID+1)
		pushText(sdl.EventTextEditing)
		pushWindow(sdl.EventWindowFocusLost, p.windowID)
		pushText(sdl.EventTextInput)
		pushWindow(sdl.EventWindowFocusGained, p.windowID)
		pushText(sdl.EventTextInput)

		const bound = 100 * time.Millisecond
		expectTimedEvent(p, bound, EventResult{}, true)
		Expect(p.WaitEvent()).To(Equal(EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "日本"}}))
		result, ok := p.PollEventResult()
		Expect(ok).To(BeTrue())
		Expect(result).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}, Redraw: true, FocusLost: true,
		}))
		Expect(sdl.TextInputActive(p.window)).To(BeTrue(), "cancellation precedes native text input cleanup")
		expectTimedEvent(p, bound, EventResult{}, true)
		expectTimedEvent(p, bound, EventResult{Redraw: true}, true)
		event, ok := p.PollEvent()
		Expect(ok).To(BeTrue())
		Expect(event).To(Equal(ui.Event{Type: ui.EventTextInput, Text: "日本"}))
		expectTimedEvent(p, time.Millisecond, EventResult{}, false)
	}))
})
