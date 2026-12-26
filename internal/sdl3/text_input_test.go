package sdl3

import (
	"errors"
	"runtime"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Native text input", func() {
	text := ui.TextInputIntent{Owner: "field", Mode: ui.TextInputText}
	password := ui.TextInputIntent{Owner: "private", Mode: ui.TextInputPassword}
	off := ui.TextInputIntent{}

	It("tracks dummy SDL activation and cuts off stale text on ownership and window focus changes", func() {
		p, err := NewPlatform("text input test", 160, 120)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		Expect(sdl.TextInputActive(p.window)).To(BeFalse())
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)

		poll := func() ui.Event {
			event, ok := p.PollEvent()
			if !ok {
				// SDL's polling sentinel can precede a newly pushed event.
				event, ok = p.PollEvent()
			}
			Expect(ok).To(BeTrue())
			return event
		}
		focus := func(typ sdl.EventType, window sdl.WindowID) ui.Event {
			var raw sdl.Event
			win := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
			win.Type, win.WindowID = typ, window
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
			return poll()
		}
		buffer := []byte("日本\x00")
		var pin runtime.Pinner
		pin.Pin(&buffer[0])
		defer pin.Unpin()
		pushText := func(typ sdl.EventType, window sdl.WindowID) {
			var raw sdl.Event
			e := (*rawTextEvent)(unsafe.Pointer(&raw))
			e.Type, e.windowID, e.text = typ, window, &buffer[0]
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
		}

		Expect(focus(sdl.EventWindowFocusGained, p.windowID)).To(BeZero())
		Expect(focus(sdl.EventWindowFocusLost, p.windowID)).To(BeZero(), "no active session to cancel")
		Expect(focus(sdl.EventWindowFocusGained, p.windowID)).To(BeZero())
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		Expect(focus(sdl.EventWindowFocusLost, p.windowID+1)).To(BeZero(), "another window cannot cancel this session")
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		pushText(sdl.EventTextEditing, p.windowID+1)
		Expect(poll()).To(Equal(ui.Event{}))
		pushText(sdl.EventTextEditing, p.windowID)
		Expect(poll()).To(Equal(ui.Event{Type: ui.EventTextEditing, Text: "日本"}))

		Expect(focus(sdl.EventWindowFocusLost, p.windowID)).To(Equal(ui.Event{
			Type: ui.EventTextEditing, EditStart: -1, EditLength: -1,
		}))
		Expect(sdl.TextInputActive(p.window)).To(BeTrue(), "the UI gets cancellation before native input is stopped")
		Expect(focus(sdl.EventWindowFocusLost, p.windowID)).To(BeZero(), "repeated focus loss does not cancel again")
		pushText(sdl.EventTextEditing, p.windowID)
		pushText(sdl.EventTextInput, p.windowID)
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeFalse())
		Expect(sdl.HasEvent(sdl.EventTextEditing)).To(BeFalse())
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeFalse())
		Expect(focus(sdl.EventWindowFocusGained, p.windowID)).To(BeZero())
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())

		pushText(sdl.EventTextEditing, p.windowID)
		pushText(sdl.EventTextInput, p.windowID)
		next := ui.TextInputIntent{Owner: "other", Mode: ui.TextInputText}
		Expect(p.SetTextInput(next)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		Expect(sdl.HasEvent(sdl.EventTextEditing)).To(BeFalse())
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeFalse())
		pushText(sdl.EventTextInput, p.windowID)
		Expect(poll()).To(Equal(ui.Event{Type: ui.EventTextInput, Text: "日本"}))

		Expect(p.SetTextInput(password)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		pushText(sdl.EventTextEditing, p.windowID)
		Expect(poll()).To(Equal(ui.Event{}))
		pushText(sdl.EventTextInput, p.windowID)
		Expect(poll()).To(Equal(ui.Event{Type: ui.EventTextInput, Text: "日本"}))
		Expect(focus(sdl.EventWindowFocusLost, p.windowID)).To(BeZero(), "password sessions cannot expose editing events")
		Expect(p.SetTextInput(password)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeFalse())
		Expect(focus(sdl.EventWindowFocusGained, p.windowID)).To(BeZero())
		pushText(sdl.EventTextInput, p.windowID)
		Expect(p.SetTextInput(password)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeFalse())
		Expect(p.SetTextInput(off)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeFalse())
	})

	It("discards only the transferring window's queued text and preedit when leaving a password owner", withIdleEventPlatform(func(p *Platform) {
		other := sdl.CreateWindow("other text input window", 64, 48, sdl.WindowHidden)
		Expect(other).NotTo(BeNil())
		defer sdl.DestroyWindow(other)
		otherID := sdl.GetWindowID(other)
		Expect(otherID).NotTo(BeZero())
		Expect(otherID).NotTo(Equal(p.windowID))

		p.windowFocused = true
		Expect(p.SetTextInput(password)).To(Succeed())
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)

		buffer := []byte("日本\x00")
		var pin runtime.Pinner
		pin.Pin(&buffer[0])
		defer pin.Unpin()
		defer sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		queued := []struct {
			typ    sdl.EventType
			window sdl.WindowID
			keep   bool
		}{
			{sdl.EventTextInput, p.windowID, false},
			{sdl.EventTextEditing, otherID, true},
			{sdl.EventWindowExposed, p.windowID, true},
			{sdl.EventTextEditing, p.windowID, false},
			{sdl.EventTextInput, otherID, true},
		}
		var want []sdl.Event
		for _, entry := range queued {
			var raw sdl.Event
			if entry.typ == sdl.EventWindowExposed {
				e := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
				e.Type, e.WindowID = entry.typ, entry.window
			} else {
				e := (*rawTextEvent)(unsafe.Pointer(&raw))
				e.Type, e.windowID, e.text = entry.typ, entry.window, &buffer[0]
			}
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
			if entry.keep {
				want = append(want, raw)
			}
		}

		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		got := make([]sdl.Event, len(queued))
		n := sdl.PeepEvents(&got[0], int32(len(got)), sdl.GetEvent, sdl.EventFirst, sdl.EventLast)
		Expect(n).To(BeNumerically("==", len(want)), "only the other window's text and the expose event should remain")
		Expect(got[:n]).To(Equal(want), "surviving events must keep their original order and data")
	}))

	It("only clears on same-mode ownership changes and restarts when switching modes", func() {
		var calls []string
		s := textInputSession{
			start: func(mode ui.TextInputMode) error {
				if mode == ui.TextInputPassword {
					calls = append(calls, "start password")
				} else {
					calls = append(calls, "start text")
				}
				return nil
			},
			clear:   func() error { calls = append(calls, "clear"); return nil },
			stop:    func() error { calls = append(calls, "stop"); return nil },
			discard: func() { calls = append(calls, "discard") },
		}
		Expect(s.sync(off)).To(Succeed())
		Expect(s.sync(text)).To(Succeed())
		Expect(s.sync(text)).To(Succeed())
		Expect(s.sync(ui.TextInputIntent{Owner: "other", Mode: ui.TextInputText})).To(Succeed())
		Expect(s.sync(password)).To(Succeed())
		Expect(s.sync(off)).To(Succeed())
		Expect(s.sync(off)).To(Succeed())
		Expect(calls).To(Equal([]string{"discard", "start text", "clear", "discard", "clear", "stop", "discard", "start password", "clear", "stop", "discard"}))
	})

	It("propagates start, cancellation and stop failures without handing input to a new owner", func() {
		startErr, clearErr, stopErr := errors.New("start failed"), errors.New("clear failed"), errors.New("stop failed")
		var start, clear, stop error
		s := textInputSession{
			start:   func(ui.TextInputMode) error { return start },
			clear:   func() error { return clear },
			stop:    func() error { return stop },
			discard: func() {},
		}
		start = startErr
		Expect(s.sync(password)).To(MatchError(startErr))
		Expect(s.current).To(Equal(off))
		start = nil
		Expect(s.sync(text)).To(Succeed())
		clear = clearErr
		Expect(s.sync(ui.TextInputIntent{Owner: "other", Mode: ui.TextInputText})).To(MatchError(clearErr))
		Expect(s.current).To(Equal(text))
		stop = stopErr
		Expect(s.sync(password)).To(And(MatchError(clearErr), MatchError(stopErr)))
		Expect(s.current).To(Equal(text))
		stop = nil
		Expect(s.sync(password)).To(MatchError(clearErr))
		Expect(s.current).To(Equal(off))
	})

	It("returns a teardown failure but still shuts down SDL", func() {
		p, err := NewPlatform("text cleanup test", 160, 120)
		Expect(err).NotTo(HaveOccurred())
		p.windowFocused = true
		Expect(p.SetTextInput(text)).To(Succeed())
		failed := errors.New("stop failed")
		p.textInput.stop = func() error { return failed }
		Expect(p.Close()).To(MatchError(failed))
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())
	})
})
