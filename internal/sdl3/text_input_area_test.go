package sdl3

import (
	"errors"
	"math"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Native text input area", func() {
	text := ui.TextInputIntent{Owner: "field", Mode: ui.TextInputText}
	next := ui.TextInputIntent{Owner: "next", Mode: ui.TextInputText}

	It("publishes clipped window geometry only for the active owner and clears stale areas without restarting input", func() {
		p, err := NewPlatform("text input area test", 160, 120)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		p.windowFocused = true
		query := func(want sdl.Rect, wantCursor int32) {
			var area sdl.Rect
			var cursor int32
			Expect(sdl.GetTextInputArea(p.window, &area, &cursor)).To(BeTrue())
			Expect(area).To(Equal(want))
			Expect(cursor).To(Equal(wantCursor))
		}

		frame := ui.NewPaintContext(ui.Point{X: 10.25, Y: 8.5})
		viewport := frame.Child(ui.Point{X: 20, Y: 13})
		viewport.SetClip(ui.Rect{X: 4, Y: 3, Width: 42, Height: 17})
		content := viewport.Child(ui.Point{X: 2, Y: 1})
		field := ui.TextInputArea{Owner: text.Owner, Bounds: ui.Rect{X: 1, Y: 1, Width: 80, Height: 24}, Cursor: 14.5}
		content.ReportTextInputArea(field)
		frame.ReportTextInputArea(ui.TextInputArea{Owner: next.Owner, Bounds: ui.Rect{X: 60, Y: 30, Width: 20, Height: 12}, Cursor: 62})
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		query(sdl.Rect{}, 0)

		starts, stops := 0, 0
		p.textInput.start = func(mode ui.TextInputMode) error {
			starts++
			return p.startTextInput(mode)
		}
		p.textInput.stop = func() error {
			stops++
			return p.stopTextInput()
		}
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		want := sdl.Rect{X: 34, Y: 24, W: 43, H: 18}
		query(want, 13)
		field.Cursor = 100
		content.ReportTextInputArea(field)
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		query(want, 42)

		Expect(p.SyncTextInputArea(ui.NewPaintContext(ui.Point{}))).To(Succeed())
		query(sdl.Rect{}, 0)
		Expect(sdl.TextInputActive(p.window)).To(BeTrue())
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		Expect(p.SetTextInput(next)).To(Succeed())
		query(sdl.Rect{}, 0)
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		query(sdl.Rect{X: 70, Y: 38, W: 21, H: 13}, 2)

		p.windowFocused = false
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		query(sdl.Rect{}, 0)
		Expect(starts).To(Equal(1))
		Expect(stops).To(BeZero())
		Expect(p.SetTextInput(next)).To(Succeed())
		Expect(sdl.TextInputActive(p.window)).To(BeFalse())
		p.windowFocused = true
		Expect(p.SetTextInput(next)).To(Succeed())
		Expect(p.SyncTextInputArea(ui.NewPaintContext(ui.Point{}))).To(Succeed())
		query(sdl.Rect{}, 0)

		password := ui.TextInputIntent{Owner: "password", Mode: ui.TextInputPassword}
		field.Owner = password.Owner
		content.ReportTextInputArea(field)
		Expect(p.SetTextInput(password)).To(Succeed())
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		query(want, 42)
		p.windowFocused = false
		Expect(p.SetTextInput(password)).To(Succeed())
		query(sdl.Rect{}, 0)
	})

	It("ignores text input and geometry updates after shutdown", withIdleEventPlatform(func(p *Platform) {
		p.windowFocused = true
		Expect(p.SetTextInput(text)).To(Succeed())
		frame := ui.NewPaintContext(ui.Point{})
		frame.ReportTextInputArea(ui.TextInputArea{Owner: text.Owner, Bounds: ui.Rect{Width: 10, Height: 10}, Cursor: 5})
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		Expect(p.Close()).To(Succeed())

		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(p.SyncTextInputArea(frame)).To(Succeed())
		Expect(p.SetTextInput(ui.TextInputIntent{})).To(Succeed())
		Expect(p.SyncTextInputArea(nil)).To(Succeed())
		Expect(p.textInput.current).To(BeZero())
		Expect(p.textInput.areaSet).To(BeFalse())
	}))

	It("propagates native set and clear failures and retries cleanup before giving geometry to another owner", func() {
		setErr, clearErr := errors.New("set area failed"), errors.New("clear area failed")
		var set, clear error
		p := &Platform{windowFocused: true, textInput: textInputSession{
			current: text,
			clear:   func() error { return nil },
			stop:    func() error { return nil },
			discard: func() {},
			setArea: func(rect *sdl.Rect, _ int32) error {
				if rect == nil {
					return clear
				}
				return set
			},
		}}
		frame := ui.NewPaintContext(ui.Point{})
		frame.ReportTextInputArea(ui.TextInputArea{Owner: text.Owner, Bounds: ui.Rect{Width: 10, Height: 10}, Cursor: 5})
		set, clear = setErr, clearErr
		Expect(p.SyncTextInputArea(frame)).To(And(MatchError(setErr), MatchError(clearErr)))
		Expect(p.SyncTextInputArea(nil)).To(MatchError(clearErr))
		Expect(p.SetTextInput(next)).To(MatchError(clearErr))
		Expect(p.textInput.current).To(Equal(text))

		p.windowFocused = false
		Expect(p.SetTextInput(text)).To(MatchError(clearErr))
		Expect(p.textInput.current).To(BeZero(), "stop still runs after clear fails")
		Expect(p.SetTextInput(text)).To(MatchError(clearErr), "retry even after the session stopped")
		clear = nil
		Expect(p.SetTextInput(text)).To(Succeed())
		Expect(p.textInput.areaSet).To(BeFalse())
	})

	It("rejects geometry outside the SDL integer range and clears the previous area", func() {
		calls := 0
		p := &Platform{windowFocused: true, textInput: textInputSession{
			current: text,
			areaSet: true,
			setArea: func(rect *sdl.Rect, cursor int32) error {
				calls++
				Expect(rect).To(BeNil())
				Expect(cursor).To(BeZero())
				return nil
			},
		}}
		frame := ui.NewPaintContext(ui.Point{})
		frame.ReportTextInputArea(ui.TextInputArea{Owner: text.Owner, Bounds: ui.Rect{X: math.MaxInt32 + 1, Width: 512, Height: 20}, Cursor: math.MaxInt32 + 1})
		Expect(p.SyncTextInputArea(frame)).To(MatchError(ContainSubstring("text input area exceeds SDL coordinate range")))
		Expect(calls).To(Equal(1))
	})
})
