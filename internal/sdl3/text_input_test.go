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
		focus := func(typ sdl.EventType, window sdl.WindowID) {
			var raw sdl.Event
			win := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
			win.Type, win.WindowID = typ, window
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
			Expect(poll()).To(Equal(ui.Event{}))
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

		focus(sdl.EventWindowFocusGained, p.windowID)
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		focus(sdl.EventWindowFocusLost, p.windowID+1)
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		pushText(sdl.EventTextEditing, p.windowID+1)
		Expect(poll()).To(Equal(ui.Event{}))
		pushText(sdl.EventTextEditing, p.windowID)
		Expect(poll()).To(Equal(ui.Event{Type: ui.EventTextEditing, Target: text.Owner, Text: "日本"}))

		pushText(sdl.EventTextEditing, p.windowID)
		pushText(sdl.EventTextInput, p.windowID)
		next := ui.TextInputIntent{Owner: "other", Mode: ui.TextInputText}
		Expect(p.SetTextInput(next)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		Expect(sdl.HasEvent(sdl.EventTextEditing)).To(BeFalse())
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeFalse())
		pushText(sdl.EventTextInput, p.windowID)
		Expect(poll()).To(Equal(ui.Event{Type: ui.EventTextInput, Target: next.Owner, Text: "日本"}))

		Expect(p.SetTextInput(password)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		pushText(sdl.EventTextEditing, p.windowID)
		Expect(poll()).To(Equal(ui.Event{}))
		pushText(sdl.EventTextInput, p.windowID)
		Expect(poll()).To(Equal(ui.Event{Type: ui.EventTextInput, Target: password.Owner, Text: "日本"}))
		focus(sdl.EventWindowFocusLost, p.windowID)
		Expect(p.SetTextInput(password)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeFalse())
		focus(sdl.EventWindowFocusGained, p.windowID)
		pushText(sdl.EventTextInput, p.windowID)
		Expect(p.SetTextInput(password)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeFalse())
		Expect(p.SetTextInput(off)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeFalse())
	})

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
