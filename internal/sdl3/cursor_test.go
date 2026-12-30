package sdl3

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The bindings use zero-sized opaque types. Give fake handles distinct addresses.
type cursorTestHandle struct {
	cursor sdl.Cursor
	_      byte
}

type cursorTestWindow struct {
	window sdl.Window
	_      byte
}

type fakeCursorAPI struct {
	focus     *sdl.Window
	position  ui.Point
	arrow     *sdl.Cursor
	active    *sdl.Cursor
	failSet   *sdl.Cursor
	missing   sdl.SystemCursor
	created   []sdl.SystemCursor
	switches  []*sdl.Cursor
	destroyed []*sdl.Cursor
	samples   int
}

func (f *fakeCursorAPI) state() cursorState {
	return cursorState{
		mouseFocus: func() *sdl.Window { return f.focus },
		mouseState: func(x, y *float32) sdl.MouseButtonFlags {
			f.samples++
			*x, *y = f.position.X, f.position.Y
			return 0
		},
		create: func(kind sdl.SystemCursor) *sdl.Cursor {
			f.created = append(f.created, kind)
			if kind == f.missing {
				return nil
			}
			return &new(cursorTestHandle).cursor
		},
		active:       func() *sdl.Cursor { return f.active },
		defaultArrow: func() *sdl.Cursor { return f.arrow },
		set: func(cursor *sdl.Cursor) bool {
			Expect(cursor).NotTo(BeNil())
			f.switches = append(f.switches, cursor)
			if cursor == f.failSet {
				return false
			}
			f.active = cursor
			return true
		},
		destroy: func(cursor *sdl.Cursor) {
			Expect(cursor).NotTo(BeIdenticalTo(f.active))
			Expect(cursor).NotTo(BeIdenticalTo(f.arrow))
			f.destroyed = append(f.destroyed, cursor)
		},
	}
}

var _ = Describe("native cursor selection", func() {
	var api *fakeCursorAPI
	var first, second *Platform

	BeforeEach(func() {
		arrow := &new(cursorTestHandle).cursor
		api = &fakeCursorAPI{arrow: arrow, active: arrow, missing: sdl.SystemCursorCount}
		session := &Session{cursors: api.state()}
		first = &Platform{session: session, window: &new(cursorTestWindow).window}
		second = &Platform{session: session, window: &new(cursorTestWindow).window}
	})

	It("selects per-window artwork before the shared system fallback", func() {
		pointer := &new(cursorTestHandle).cursor
		arrow := &new(cursorTestHandle).cursor
		first.customCursors = map[ui.Cursor]*sdl.Cursor{ui.CursorPointer: pointer, ui.CursorDefault: arrow}
		api.focus = first.window
		first.SetCursor(ui.CursorDefault)
		Expect(api.active).To(BeIdenticalTo(arrow))
		first.SetCursor(ui.CursorPointer)
		first.SetCursor(ui.CursorPointer)
		Expect(api.switches).To(HaveLen(2))
		Expect(api.active).To(BeIdenticalTo(pointer))
		first.SetCursor(ui.CursorGrab)
		Expect(api.created).To(Equal([]sdl.SystemCursor{sdl.SystemCursorPointer}))
		system := api.active
		api.failSet = pointer
		first.SetCursor(ui.CursorPointer)
		Expect(api.active).To(BeIdenticalTo(system))
		api.failSet = nil
		first.SetCursor(ui.CursorPointer)
		api.focus = second.window
		second.SetCursor(ui.CursorPointer)
		Expect(api.active).To(BeIdenticalTo(system))
		first.closeCustomCursors()
		first.closeCustomCursors()
		Expect(api.destroyed).To(ConsistOf(BeIdenticalTo(arrow), BeIdenticalTo(pointer)))
		Expect(api.active).To(BeIdenticalTo(system))
	})
	It("refreshes active artwork once after a scale change, not on ordinary motion", func() {
		custom := &new(cursorTestHandle).cursor
		first.customCursors = map[ui.Cursor]*sdl.Cursor{ui.CursorPointer: custom}
		api.focus = first.window
		first.windowID = 17
		first.SetCursor(ui.CursorPointer)
		first.processEvent(syntheticTargetedEvent(sdl.EventWindowDisplayScaleChanged, 19))
		first.SetCursor(ui.CursorPointer)
		Expect(api.switches).To(HaveLen(1))
		first.processEvent(syntheticTargetedEvent(sdl.EventWindowDisplayScaleChanged, 17))
		first.SetCursor(ui.CursorPointer)
		first.SetCursor(ui.CursorPointer)
		Expect(api.switches).To(HaveLen(3))
		Expect(api.switches[1]).To(BeIdenticalTo(api.arrow))
		Expect(api.active).To(BeIdenticalTo(custom))
	})
	It("detaches a custom cursor on teardown even after mouse focus leaves", func() {
		custom := &new(cursorTestHandle).cursor
		first.customCursors = map[ui.Cursor]*sdl.Cursor{ui.CursorText: custom}
		api.focus = first.window
		first.SetCursor(ui.CursorText)
		api.focus = nil
		first.closeCustomCursors()
		Expect(api.active).To(BeIdenticalTo(api.arrow))
		Expect(api.destroyed).To(HaveLen(1))
	})
	It("does not switch, allocate, or sample without native mouse focus", func() {
		for _, focus := range []*sdl.Window{nil, second.window, &new(cursorTestWindow).window} {
			api.focus = focus
			first.SetCursor(ui.CursorText)
			point, ok := first.MousePosition()
			Expect(ok).To(BeFalse())
			Expect(point).To(BeZero())
		}
		api.focus = first.window
		first.window = nil
		first.SetCursor(ui.CursorPointer)
		_, ok := first.MousePosition()
		Expect(ok).To(BeFalse())
		Expect(api.created).To(BeEmpty())
		Expect(api.switches).To(BeEmpty())
		Expect(api.samples).To(BeZero())
	})

	It("resamples SDL's logical position without requiring a motion event or keyboard focus", func() {
		api.focus = first.window
		for _, want := range []ui.Point{{X: 20.25, Y: 80.5}, {X: -0.5, Y: 40.125}} {
			api.position = want
			point, ok := first.MousePosition()
			Expect(ok).To(BeTrue())
			Expect(point).To(Equal(want))
		}
		Expect(api.samples).To(Equal(2))
	})

	DescribeTable("selects the corresponding native system shape",
		func(cursor ui.Cursor, want sdl.SystemCursor) {
			api.focus = first.window
			first.SetCursor(cursor)
			Expect(api.created).To(Equal([]sdl.SystemCursor{want}))
			Expect(api.switches).To(HaveLen(1))
			Expect(api.active).NotTo(BeIdenticalTo(api.arrow))
		},
		Entry("pointer", ui.CursorPointer, sdl.SystemCursorPointer),
		Entry("grab", ui.CursorGrab, sdl.SystemCursorPointer),
		Entry("grabbing", ui.CursorGrabbing, sdl.SystemCursorMove),
		Entry("text", ui.CursorText, sdl.SystemCursorText),
		Entry("horizontal resize", ui.CursorEWResize, sdl.SystemCursorEWResize),
		Entry("vertical resize", ui.CursorNSResize, sdl.SystemCursorNSResize),
		Entry("not allowed", ui.CursorNotAllowed, sdl.SystemCursorNotAllowed),
		Entry("progress", ui.CursorProgress, sdl.SystemCursorProgress),
	)

	It("reuses one handle across session windows and skips switches to the active handle", func() {
		api.focus = first.window
		first.SetCursor(ui.CursorAuto)
		first.SetCursor(ui.CursorText)
		text := api.active
		first.SetCursor(ui.CursorText)
		api.focus = second.window
		second.SetCursor(ui.CursorText)
		second.SetCursor(ui.CursorPointer)
		pointer := api.active
		first.SetCursor(ui.CursorDefault)
		second.SetCursor(ui.CursorText)
		Expect(api.created).To(Equal([]sdl.SystemCursor{sdl.SystemCursorText, sdl.SystemCursorPointer}))
		Expect(api.switches).To(Equal([]*sdl.Cursor{text, pointer, text}))
	})

	It("returns to the borrowed arrow and caches unsupported native creation", func() {
		api.focus = first.window
		api.missing = sdl.SystemCursorNSResize
		first.SetCursor(ui.CursorText)
		text := api.active
		for _, cursor := range []ui.Cursor{ui.CursorNSResize, ui.CursorNSResize, ui.Cursor(255), ui.CursorAuto, ui.CursorDefault} {
			first.SetCursor(cursor)
			Expect(api.active).To(BeIdenticalTo(api.arrow))
		}
		Expect(api.created).To(Equal([]sdl.SystemCursor{sdl.SystemCursorText, sdl.SystemCursorNSResize}))
		Expect(api.switches).To(Equal([]*sdl.Cursor{text, api.arrow}))
	})

	It("falls back when SDL refuses a switch and keeps the handle for a later retry", func() {
		api.focus = first.window
		first.SetCursor(ui.CursorText)
		text := api.active
		first.SetCursor(ui.CursorPointer)
		api.failSet = text
		first.SetCursor(ui.CursorText)
		Expect(api.active).To(BeIdenticalTo(api.arrow))
		api.failSet = nil
		first.SetCursor(ui.CursorText)
		Expect(api.active).To(BeIdenticalTo(text))
		Expect(api.created).To(Equal([]sdl.SystemCursor{sdl.SystemCursorText, sdl.SystemCursorPointer}))
	})

	It("does not replace a cursor it did not create during cleanup", func() {
		api.focus = first.window
		first.SetCursor(ui.CursorText)
		text := api.active
		foreign := &new(cursorTestHandle).cursor
		api.active = foreign
		first.session.cursors.close()
		Expect(api.active).To(BeIdenticalTo(foreign))
		Expect(api.switches).To(HaveLen(1))
		Expect(api.destroyed).To(ConsistOf(text))
	})

	It("leaves an undetachable active handle for SDL to reclaim at quit", func() {
		api.focus = first.window
		first.SetCursor(ui.CursorText)
		text := api.active
		first.SetCursor(ui.CursorPointer)
		pointer := api.active
		api.failSet = api.arrow
		first.session.cursors.close()
		Expect(api.active).To(BeIdenticalTo(pointer))
		Expect(api.destroyed).To(ConsistOf(text))
	})

	It("resets and destroys session-owned handles before dummy video quits, not when a window closes", withSDLSession(func(session *Session) {
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
		session.cursors = api.state()
		destroy := session.cursors.destroy
		session.cursors.destroy = func(cursor *sdl.Cursor) {
			Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
			destroy(cursor)
		}
		window, err := session.NewPlatform("cursor session", 32, 32, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		api.focus = window.window
		window.SetCursor(ui.CursorText)
		text := api.active
		window.SetCursor(ui.CursorPointer)
		pointer := api.active

		Expect(window.Close()).To(Succeed())
		Expect(api.destroyed).To(BeEmpty())
		Expect(session.Close()).To(Succeed())
		Expect(api.active).To(BeIdenticalTo(api.arrow))
		Expect(api.destroyed).To(ConsistOf(text, pointer))
		Expect(session.Close()).To(Succeed())
		Expect(api.destroyed).To(HaveLen(2))
	}))
})
