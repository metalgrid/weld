package sdl3

import (
	"runtime"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// This test view of SDL's text events lets us set the pointer that the binding
// keeps private. Committed input uses only the common prefix through text.
// Keep the payload pinned because sdl.Event storage is not scanned for pointers.
type rawTextEvent struct {
	sdl.CommonEvent
	windowID sdl.WindowID
	text     *byte
	start    int32
	length   int32
}

func syntheticTargetedEvent(typ sdl.EventType, windowID sdl.WindowID) *sdl.Event {
	GinkgoHelper()
	var raw sdl.Event
	if typ >= sdl.EventWindowFirst && typ <= sdl.EventWindowLast {
		event := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
		event.Type, event.WindowID = typ, windowID
		return &raw
	}
	switch typ {
	case sdl.EventKeyDown, sdl.EventKeyUp:
		event := (*sdl.KeyboardEvent)(unsafe.Pointer(&raw))
		event.Type, event.WindowID = typ, windowID
	case sdl.EventTextEditing:
		// Leave the SDL-owned text pointer nil so window extraction cannot copy it.
		event := (*sdl.TextEditingEvent)(unsafe.Pointer(&raw))
		event.Type, event.WindowID = typ, windowID
	case sdl.EventTextInput:
		event := (*sdl.TextInputEvent)(unsafe.Pointer(&raw))
		event.Type, event.WindowID = typ, windowID
	case sdl.EventMouseMotion:
		event := (*sdl.MouseMotionEvent)(unsafe.Pointer(&raw))
		event.Type, event.WindowID = typ, windowID
		event.X, event.Y = 10, 20
	case sdl.EventMouseButtonDown, sdl.EventMouseButtonUp:
		event := (*sdl.MouseButtonEvent)(unsafe.Pointer(&raw))
		event.Type, event.WindowID = typ, windowID
		event.X, event.Y = 10, 20
	case sdl.EventMouseWheel:
		event := (*sdl.MouseWheelEvent)(unsafe.Pointer(&raw))
		event.Type, event.WindowID = typ, windowID
		event.X, event.Y = 1.5, -2
		event.MouseX, event.MouseY = 10, 20
	default:
		Fail("unsupported synthetic event type")
	}
	return &raw
}

var _ = Describe("SDL text events", func() {
	It("copies multibyte preedit and preserves the SDL character range", func() {
		const preedit = "e\u0301日本"
		buffer := []byte(preedit + "\x00")
		var pinner runtime.Pinner
		pinner.Pin(&buffer[0])
		defer pinner.Unpin()

		var raw sdl.Event
		editing := (*rawTextEvent)(unsafe.Pointer(&raw))
		editing.Type = sdl.EventTextEditing
		editing.text = &buffer[0]
		editing.start, editing.length = 2, 1

		event := (&Platform{}).translateEvent(&raw)
		clear(buffer)
		Expect(event).To(Equal(ui.Event{
			Type: ui.EventTextEditing, Text: preedit, EditStart: 2, EditLength: 1,
		}))
	})

	It("keeps an empty preedit cancellation and preserves unset offsets", func() {
		buffer := new(byte)
		var pinner runtime.Pinner
		pinner.Pin(buffer)
		defer pinner.Unpin()

		var raw sdl.Event
		editing := (*rawTextEvent)(unsafe.Pointer(&raw))
		editing.Type = sdl.EventTextEditing
		editing.text = buffer
		editing.start, editing.length = -1, -1

		Expect((&Platform{}).translateEvent(&raw)).To(Equal(ui.Event{
			Type: ui.EventTextEditing, EditStart: -1, EditLength: -1,
		}))
	})

	It("keeps committed text distinct from preedit", func() {
		buffer := []byte("日本\x00")
		var pinner runtime.Pinner
		pinner.Pin(&buffer[0])
		defer pinner.Unpin()

		var raw sdl.Event
		input := (*rawTextEvent)(unsafe.Pointer(&raw))
		input.Type = sdl.EventTextInput
		input.text = &buffer[0]

		Expect((&Platform{}).translateEvent(&raw)).To(Equal(ui.Event{
			Type: ui.EventTextInput, Text: "日本",
		}))
	})
})

var _ = Describe("SDL window events", func() {
	DescribeTable("reports only events for its own window", func(typ sdl.EventType, want EventResult) {
		p := &Platform{windowID: 1}
		var raw sdl.Event
		e := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
		e.Type, e.WindowID = typ, 2
		Expect(p.processEvent(&raw)).To(BeZero())
		Expect(p.windowFocused).To(BeFalse())
		e.WindowID = p.windowID
		Expect(p.processEvent(&raw)).To(Equal(want))
	},
		Entry("mouse enter", sdl.EventWindowMouseEnter, EventResult{MouseEntered: true}),
		Entry("mouse leave", sdl.EventWindowMouseLeave, EventResult{MouseLeft: true}),
		Entry("expose", sdl.EventWindowExposed, EventResult{Redraw: true}),
		Entry("resize", sdl.EventWindowResized, EventResult{Redraw: true, GeometryChanged: true}),
		Entry("pixel size", sdl.EventWindowPixelSizeChanged, EventResult{Redraw: true, GeometryChanged: true}),
		Entry("scale", sdl.EventWindowDisplayScaleChanged, EventResult{Redraw: true, GeometryChanged: true}),
		Entry("restore", sdl.EventWindowRestored, EventResult{Redraw: true, GeometryChanged: true}),
		Entry("minimize", sdl.EventWindowMinimized, EventResult{GeometryChanged: true, CancelPointer: true}),
		Entry("hide", sdl.EventWindowHidden, EventResult{GeometryChanged: true, CancelPointer: true}),
		Entry("focus gain", sdl.EventWindowFocusGained, EventResult{Redraw: true}),
		Entry("focus loss", sdl.EventWindowFocusLost, EventResult{Redraw: true, FocusLost: true}),
		Entry("close request", sdl.EventWindowCloseRequested, EventResult{Event: ui.Event{Type: ui.EventQuit}}),
	)
})

var _ = Describe("Keyboard events", func() {
	pushKeyRepeat := func(platform *Platform, typ sdl.EventType, windowID sdl.WindowID, key sdl.Keycode, mod sdl.Keymod, repeat bool) {
		var raw sdl.Event
		native := (*sdl.KeyboardEvent)(unsafe.Pointer(&raw))
		native.Type, native.WindowID, native.Key, native.Mod = typ, windowID, key, mod
		native.Repeat = repeat
		Expect(sdl.PushEvent(&raw)).To(BeTrue())
	}
	pushKey := func(platform *Platform, typ sdl.EventType, windowID sdl.WindowID, key sdl.Keycode, mod sdl.Keymod) {
		pushKeyRepeat(platform, typ, windowID, key, mod, false)
	}
	pushWindow := func(platform *Platform, typ sdl.EventType) {
		var raw sdl.Event
		native := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
		native.Type, native.WindowID = typ, platform.windowID
		Expect(sdl.PushEvent(&raw)).To(BeTrue())
	}
	pollResult := func(platform *Platform) EventResult {
		// SDL's polling sentinel can precede a newly pushed event.
		for range 2 {
			result, ok := platform.PollEventResult()
			if ok {
				return result
			}
		}
		Fail("expected a pushed SDL event")
		return EventResult{}
	}
	pollLegacy := func(platform *Platform) ui.Event {
		for range 2 {
			event, ok := platform.PollEvent()
			if ok {
				return event
			}
		}
		Fail("expected a pushed SDL event")
		return ui.Event{}
	}
	withKeyboardPlatform := func(run func(*Platform)) func() {
		return withIdleEventPlatform(func(platform *Platform) {
			// SDL's dummy driver does not reliably assign keyboard focus.
			platform.windowFocused = true
			run(platform)
		})
	}

	DescribeTable("keeps own focused keys unsuppressed without changing Event or Shift metadata",
		func(typ sdl.EventType, key sdl.Keycode, mod sdl.Keymod, want EventResult) {
			want.Modifiers = mod
			withKeyboardPlatform(func(platform *Platform) {
				pushKey(platform, typ, platform.windowID, key, mod)
				Expect(pollResult(platform)).To(Equal(want))
			})()
		},
		Entry("context menu", sdl.EventKeyDown, sdl.KeycodeMenu, sdl.Keymod(0), EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Menu"}}),
		Entry("application menu", sdl.EventKeyDown, sdl.KeycodeApplication, sdl.Keymod(0), EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Application"}}),
		Entry("keyboard context gesture", sdl.EventKeyDown, sdl.KeycodeF10, sdl.KeymodLShift, EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "F10"}}),
		Entry("left-shifted Tab", sdl.EventKeyDown, sdl.KeycodeTab, sdl.KeymodLShift, EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"}, Shift: true,
		}),
		Entry("right-shifted Left Tab", sdl.EventKeyDown, sdl.KeycodeLeftTab, sdl.KeymodRShift, EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "LeftTab"}, Shift: true,
		}),
		Entry("Shift with another modifier", sdl.EventKeyDown, sdl.KeycodeTab, sdl.KeymodLShift|sdl.KeymodLCtrl, EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"}, Shift: true,
		}),
		Entry("unshifted Tab", sdl.EventKeyDown, sdl.KeycodeTab, sdl.Keymod(0), EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"},
		}),
		Entry("shifted non-Tab key", sdl.EventKeyDown, sdl.KeycodeA, sdl.KeymodLShift, EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "A"},
		}),
		Entry("shifted Tab keyup", sdl.EventKeyUp, sdl.KeycodeTab, sdl.KeymodLShift, EventResult{
			Event: ui.Event{Type: ui.EventKeyUp, Key: "Tab"},
		}),
		Entry("layout-normalized key with AltGr", sdl.EventKeyDown, sdl.KeycodeRight, sdl.KeymodMode, EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "ArrowRight"},
		}),
	)

	It("preserves every SDL modifier bit and only keydown repeat", withKeyboardPlatform(func(platform *Platform) {
		const modifiers = sdl.KeymodLShift | sdl.KeymodRShift | sdl.KeymodLevel5 |
			sdl.KeymodLCtrl | sdl.KeymodRCtrl | sdl.KeymodLAlt | sdl.KeymodRAlt |
			sdl.KeymodLGui | sdl.KeymodRGui | sdl.KeymodNum | sdl.KeymodCaps |
			sdl.KeymodMode | sdl.KeymodScroll

		pushKeyRepeat(platform, sdl.EventKeyDown, platform.windowID, sdl.KeycodeRight, modifiers, true)
		Expect(pollResult(platform)).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "ArrowRight"}, Modifiers: modifiers, Repeat: true,
		}))
		pushKeyRepeat(platform, sdl.EventKeyUp, platform.windowID, sdl.KeycodeTab, modifiers, true)
		Expect(pollResult(platform)).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventKeyUp, Key: "Tab"}, Modifiers: modifiers,
		}))
	}))

	It("marks foreign native keydown and keyup events as suppressed without changing them", withKeyboardPlatform(func(platform *Platform) {
		pushKey(platform, sdl.EventKeyDown, platform.windowID+1, sdl.KeycodeTab, sdl.KeymodRShift)
		Expect(pollResult(platform)).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"}, Shift: true, SuppressKeyboard: true,
			Modifiers: sdl.KeymodRShift,
		}))
		pushKey(platform, sdl.EventKeyUp, platform.windowID+1, sdl.KeycodeLeftTab, sdl.KeymodLShift)
		Expect(pollResult(platform)).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventKeyUp, Key: "LeftTab"}, SuppressKeyboard: true,
			Modifiers: sdl.KeymodLShift,
		}))
	}))

	It("suppresses keys after focus loss and resumes them after focus regain", withKeyboardPlatform(func(platform *Platform) {
		pushWindow(platform, sdl.EventWindowFocusLost)
		Expect(pollResult(platform)).To(Equal(EventResult{Redraw: true, FocusLost: true}))
		pushKey(platform, sdl.EventKeyDown, platform.windowID, sdl.KeycodeTab, sdl.KeymodLShift)
		Expect(pollResult(platform)).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"}, Shift: true, SuppressKeyboard: true,
			Modifiers: sdl.KeymodLShift,
		}))
		pushKey(platform, sdl.EventKeyUp, platform.windowID, sdl.KeycodeTab, sdl.Keymod(0))
		Expect(pollResult(platform)).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventKeyUp, Key: "Tab"}, SuppressKeyboard: true,
		}))

		pushWindow(platform, sdl.EventWindowFocusGained)
		Expect(pollResult(platform)).To(Equal(EventResult{Redraw: true}))
		pushKey(platform, sdl.EventKeyDown, platform.windowID, sdl.KeycodeLeftTab, sdl.KeymodRShift)
		Expect(pollResult(platform)).To(Equal(EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "LeftTab"}, Shift: true,
			Modifiers: sdl.KeymodRShift,
		}))
	}))

	It("keeps PollEvent's legacy ui.Event-only result for suppressed keys", withKeyboardPlatform(func(platform *Platform) {
		platform.windowFocused = false
		pushKeyRepeat(platform, sdl.EventKeyDown, platform.windowID, sdl.KeycodeTab, sdl.KeymodLShift, true)
		Expect(pollLegacy(platform)).To(Equal(ui.Event{Type: ui.EventKeyDown, Key: "Tab"}))

		platform.windowFocused = true
		pushKey(platform, sdl.EventKeyUp, platform.windowID+1, sdl.KeycodeLeftTab, sdl.KeymodRShift)
		Expect(pollLegacy(platform)).To(Equal(ui.Event{Type: ui.EventKeyUp, Key: "LeftTab"}))
	}))
})

var _ = Describe("SDL event window targeting", func() {
	DescribeTable("reads window IDs from every targeted event class", func(typ sdl.EventType) {
		id, ok := eventWindowID(syntheticTargetedEvent(typ, 42))
		Expect(ok).To(BeTrue())
		Expect(id).To(Equal(sdl.WindowID(42)))
	},
		Entry("first window event", sdl.EventWindowFirst),
		Entry("last window event", sdl.EventWindowLast),
		Entry("key down", sdl.EventKeyDown),
		Entry("key up", sdl.EventKeyUp),
		Entry("text editing", sdl.EventTextEditing),
		Entry("text input", sdl.EventTextInput),
		Entry("mouse motion", sdl.EventMouseMotion),
		Entry("mouse button down", sdl.EventMouseButtonDown),
		Entry("mouse button up", sdl.EventMouseButtonUp),
		Entry("mouse wheel", sdl.EventMouseWheel),
	)

	DescribeTable("leaves global and unhandled events without a window", func(typ sdl.EventType) {
		var raw sdl.Event
		common := (*sdl.CommonEvent)(unsafe.Pointer(&raw))
		common.Type = typ
		id, ok := eventWindowID(&raw)
		Expect(ok).To(BeFalse())
		Expect(id).To(BeZero())
	},
		Entry("quit", sdl.EventQuit),
		Entry("user wake", sdl.EventUser+1),
		Entry("unhandled keyboard layout event", sdl.EventKeymapChanged),
	)

	DescribeTable("rejects foreign mouse events and preserves target mappings", func(typ sdl.EventType, windowID sdl.WindowID, want EventResult) {
		p := &Platform{windowID: 1}
		Expect(p.processEvent(syntheticTargetedEvent(typ, windowID))).To(Equal(want))
	},
		Entry("unaddressed motion", sdl.EventMouseMotion, sdl.WindowID(0), EventResult{}),
		Entry("foreign motion", sdl.EventMouseMotion, sdl.WindowID(2), EventResult{}),
		Entry("foreign button down", sdl.EventMouseButtonDown, sdl.WindowID(2), EventResult{}),
		Entry("foreign button up", sdl.EventMouseButtonUp, sdl.WindowID(2), EventResult{}),
		Entry("foreign wheel", sdl.EventMouseWheel, sdl.WindowID(2), EventResult{}),
		Entry("target motion", sdl.EventMouseMotion, sdl.WindowID(1), EventResult{Event: ui.Event{
			Type: ui.EventPointerMove, Pointer: ui.Point{X: 10, Y: 20},
		}}),
		Entry("target button down", sdl.EventMouseButtonDown, sdl.WindowID(1), EventResult{Event: ui.Event{
			Type: ui.EventPointerDown, Pointer: ui.Point{X: 10, Y: 20},
		}}),
		Entry("target button up", sdl.EventMouseButtonUp, sdl.WindowID(1), EventResult{Event: ui.Event{
			Type: ui.EventPointerUp, Pointer: ui.Point{X: 10, Y: 20},
		}}),
		Entry("target wheel", sdl.EventMouseWheel, sdl.WindowID(1), EventResult{Event: ui.Event{
			Type: ui.EventMouseWheel, Pointer: ui.Point{X: 10, Y: 20}, Wheel: ui.Point{X: 1.5, Y: -2},
		}}),
	)

	It("keeps quit and wake events global", func() {
		p := &Platform{windowID: 1, session: &Session{wakeEvent: sdl.EventUser + 1}}
		var raw sdl.Event
		common := (*sdl.CommonEvent)(unsafe.Pointer(&raw))
		common.Type = sdl.EventQuit
		Expect(p.processEvent(&raw)).To(Equal(EventResult{Event: ui.Event{Type: ui.EventQuit}, NativeQuit: true}))
		common.Type = p.session.wakeEvent
		Expect(p.processEvent(&raw)).To(Equal(EventResult{Wake: true}))
	})
})

var _ = Describe("Native pointer identity", func() {
	It("retains the device and button for both transitions", func() {
		p := &Platform{windowID: 1}
		for _, kind := range []sdl.EventType{sdl.EventMouseButtonDown, sdl.EventMouseButtonUp} {
			raw := syntheticTargetedEvent(kind, 1)
			button := (*sdl.MouseButtonEvent)(unsafe.Pointer(raw))
			button.Which, button.Button = 8, 3
			Expect(p.processEvent(raw).PointerButton).To(Equal(PointerButton{Device: 8, Button: 3}))
		}
	})
})

var _ = Describe("Mouse wheel events", func() {
	It("translates wheel deltas and pointer coordinates", func() {
		platform, err := NewPlatform("wheel test", 320, 240)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)
		for {
			_, ok := platform.PollEvent()
			if !ok {
				break
			}
		}

		var raw sdl.Event
		wheel := (*sdl.MouseWheelEvent)(unsafe.Pointer(&raw))
		wheel.Type = sdl.EventMouseWheel
		wheel.WindowID = platform.windowID
		wheel.X = 1.5
		wheel.Y = -2
		wheel.MouseX = 10
		wheel.MouseY = 20
		Expect(sdl.PushEvent(&raw)).To(BeTrue())

		event, ok := platform.PollEvent()
		Expect(ok).To(BeTrue())
		Expect(event.Type).To(Equal(ui.EventMouseWheel))
		Expect(event.Wheel).To(Equal(ui.Point{X: 1.5, Y: -2}))
		Expect(event.Pointer).To(Equal(ui.Point{X: 10, Y: 20}))
	})
})
