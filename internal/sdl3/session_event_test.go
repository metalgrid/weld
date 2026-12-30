package sdl3

import (
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func pushSessionEvent(raw *sdl.Event) {
	GinkgoHelper()
	Expect(sdl.PushEvent(raw)).To(BeTrue())
}

func pushSessionWindowEvent(typ sdl.EventType, windowID sdl.WindowID) {
	GinkgoHelper()
	var raw sdl.Event
	event := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
	event.Type, event.WindowID = typ, windowID
	pushSessionEvent(&raw)
}

func pushSessionKeyEvent(typ sdl.EventType, windowID sdl.WindowID, key sdl.Keycode, mod sdl.Keymod, repeat bool) {
	GinkgoHelper()
	var raw sdl.Event
	event := (*sdl.KeyboardEvent)(unsafe.Pointer(&raw))
	event.Type, event.WindowID, event.Key = typ, windowID, key
	event.Mod, event.Repeat = mod, repeat
	pushSessionEvent(&raw)
}

func pushSessionGlobalEvent(typ sdl.EventType) {
	GinkgoHelper()
	var raw sdl.Event
	(*sdl.CommonEvent)(unsafe.Pointer(&raw)).Type = typ
	pushSessionEvent(&raw)
}

func pollSessionEvent(session *Session) SessionEvent {
	GinkgoHelper()
	for range 4 {
		event, ok := session.PollEventResult()
		if ok {
			return event
		}
	}
	Fail("expected a queued SDL event")
	return SessionEvent{}
}

func expectSessionEvent(event SessionEvent, target *Platform, result EventResult, quit, close bool) {
	GinkgoHelper()
	if target == nil {
		Expect(event.Target).To(BeNil())
	} else {
		Expect(event.Target).To(BeIdenticalTo(target))
	}
	Expect(event.Result).To(Equal(result))
	Expect(event.Quit).To(Equal(quit))
	Expect(event.Close).To(Equal(close))
}

var _ = Describe("SDL session event demux", func() {
	It("routes interleaved pointer, keyboard, focus, quit, close, and unhandled events", withSDLSession(func(session *Session) {
		first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		second, err := session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		first.windowFocused = true
		second.windowFocused = true
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)

		pushSessionEvent(syntheticTargetedEvent(sdl.EventMouseMotion, first.windowID))
		pushSessionKeyEvent(sdl.EventKeyDown, second.windowID, sdl.KeycodeA, sdl.KeymodNone, false)
		pushSessionWindowEvent(sdl.EventWindowFocusLost, first.windowID)
		pushSessionWindowEvent(sdl.EventWindowFocusGained, second.windowID)
		pushSessionGlobalEvent(sdl.EventQuit)
		pushSessionWindowEvent(sdl.EventWindowCloseRequested, first.windowID)
		pushSessionGlobalEvent(sdl.EventKeymapChanged)
		pushSessionWindowEvent(sdl.EventWindowExposed, sdl.WindowID(999))

		expectSessionEvent(pollSessionEvent(session), first, EventResult{Event: ui.Event{
			Type: ui.EventPointerMove, Pointer: ui.Point{X: 10, Y: 20},
		}}, false, false)
		expectSessionEvent(pollSessionEvent(session), second, EventResult{Event: ui.Event{
			Type: ui.EventKeyDown, Key: "A",
		}}, false, false)
		expectSessionEvent(pollSessionEvent(session), first, EventResult{Redraw: true, FocusLost: true}, false, false)
		expectSessionEvent(pollSessionEvent(session), second, EventResult{Redraw: true}, false, false)
		expectSessionEvent(pollSessionEvent(session), nil, EventResult{}, true, false)
		expectSessionEvent(pollSessionEvent(session), first, EventResult{}, false, true)
		expectSessionEvent(pollSessionEvent(session), nil, EventResult{}, false, false)
		expectSessionEvent(pollSessionEvent(session), nil, EventResult{}, false, false)
	}))

	It("routes fullscreen changes only to their owning window", withSDLSession(func(session *Session) {
		first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		second, err := session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)

		pushSessionWindowEvent(sdl.EventWindowEnterFullscreen, second.windowID)
		pushSessionWindowEvent(sdl.EventWindowLeaveFullscreen, first.windowID)
		pushSessionWindowEvent(sdl.EventWindowEnterFullscreen, 999)

		want := EventResult{FullscreenChanged: true, Redraw: true, GeometryChanged: true}
		expectSessionEvent(pollSessionEvent(session), second, want, false, false)
		expectSessionEvent(pollSessionEvent(session), first, want, false, false)
		Expect(pollSessionEvent(session)).To(BeZero())
	}))

	It("preserves keyboard metadata while routing a shared session", withSDLSession(func(session *Session) {
		p, err := session.NewPlatform("keyboard metadata", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		p.windowFocused = true
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		const modifiers = sdl.KeymodLShift | sdl.KeymodRShift | sdl.KeymodLevel5 |
			sdl.KeymodNum | sdl.KeymodCaps | sdl.KeymodMode

		pushSessionKeyEvent(sdl.EventKeyDown, p.windowID, sdl.KeycodeRight, modifiers, true)
		expectSessionEvent(pollSessionEvent(session), p, EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "ArrowRight"}, Modifiers: modifiers, Repeat: true,
		}, false, false)
		pushSessionKeyEvent(sdl.EventKeyUp, p.windowID, sdl.KeycodeTab, sdl.KeymodCaps, true)
		expectSessionEvent(pollSessionEvent(session), p, EventResult{
			Event: ui.Event{Type: ui.EventKeyUp, Key: "Tab"}, Modifiers: sdl.KeymodCaps,
		}, false, false)
	}))

	It("consumes an unhandled targeted event as a zero SessionEvent", withSDLSession(func(session *Session) {
		p, err := session.NewPlatform("window", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		pushSessionWindowEvent(sdl.EventWindowMoved, p.windowID)

		event, ok := session.PollEventResult()
		Expect(ok).To(BeTrue())
		Expect(event).To(BeZero())
	}))

	It("purges only destroyed window events and consumes stale targets as zero events", withSDLSession(func(session *Session) {
		first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		second, err := session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		oldID := first.windowID

		pushSessionEvent(syntheticTargetedEvent(sdl.EventMouseMotion, first.windowID))
		pushSessionEvent(syntheticTargetedEvent(sdl.EventMouseMotion, second.windowID))
		Expect(first.Close()).To(Succeed())
		// Ignore native lifecycle notifications generated by DestroyWindow.
		sdl.FlushEvents(sdl.EventWindowFirst, sdl.EventWindowLast)

		expectSessionEvent(pollSessionEvent(session), second, EventResult{Event: ui.Event{
			Type: ui.EventPointerMove, Pointer: ui.Point{X: 10, Y: 20},
		}}, false, false)
		pushSessionEvent(syntheticTargetedEvent(sdl.EventMouseMotion, oldID))
		stale := pollSessionEvent(session)
		expectSessionEvent(stale, nil, EventResult{}, false, false)
	}))
})
