package window

import (
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Application SDL input", func() {
	It("keeps editor ownership and queued IME input separate across a focus handoff", func() {
		var input applicationInputTest
		first, second := newApplicationInputEditor(), newApplicationInputEditor()
		input.run(first, second, func() {
			// Arm both native text sessions before the synthetic focus loss so
			// the sibling's text is already queued when the first session stops.
			for _, w := range []applicationInputWindow{input.first, input.second} {
				w.windowEvent(sdl.EventWindowFocusGained)
				w.key(sdl.KeycodeTab)
			}
			Expect(input.second.handle.Post(func() error {
				for _, w := range []applicationInputWindow{input.first, input.second} {
					Expect(w.handle.core.Load().router.TextInput()).To(Equal(ui.TextInputIntent{
						Owner: "editor", Mode: ui.TextInputText,
					}))
					Expect(sdl.TextInputActive(w.native)).To(BeTrue())
				}

				input.text(input.first, sdl.EventTextInput, "甲")
				input.text(input.first, sdl.EventTextEditing, "未完")
				input.first.windowEvent(sdl.EventWindowFocusLost)
				input.text(input.first, sdl.EventTextEditing, "stale preedit")
				input.text(input.second, sdl.EventTextEditing, "にほ")
				input.text(input.first, sdl.EventTextInput, "stale commit")
				input.text(input.second, sdl.EventTextInput, "日本")
				return input.second.handle.Post(func() error {
					Expect(sdl.TextInputActive(input.first.native)).To(BeFalse())
					Expect(sdl.TextInputActive(input.second.native)).To(BeTrue())
					Expect(first.state.Text()).To(Equal("甲"))
					Expect(second.state.Text()).To(Equal("日本"))

					input.second.windowEvent(sdl.EventWindowFocusLost)
					input.first.windowEvent(sdl.EventWindowFocusGained)
					// Backspace would be consumed by an un-cleared composition.
					input.first.key(sdl.KeycodeBackspace)
					input.quit()
					return nil
				})
			})).To(Succeed())
		})
		Expect(first.edits).To(Equal([]ui.Event{
			{Type: ui.EventTextEditing, Target: "editor", Text: "未完", EditStart: 1, EditLength: 1},
			{Type: ui.EventTextEditing, Target: "editor", EditStart: -1, EditLength: -1},
		}))
		Expect(second.edits).To(Equal([]ui.Event{
			{Type: ui.EventTextEditing, Target: "editor", Text: "にほ", EditStart: 1, EditLength: 1},
			{Type: ui.EventTextEditing, Target: "editor", EditStart: -1, EditLength: -1},
		}))
		Expect(first.state.Text()).To(BeEmpty())
		Expect(second.state.Text()).To(Equal("日本"))
	})

	It("synchronizes queued blur and restoration before later callbacks without discarding sibling text", func() {
		var input applicationInputTest
		first, second := newApplicationInputEditor(), newApplicationInputEditor()
		input.run(first, second, func() {
			// Both native focus events must precede the shared mailbox wake.
			input.second.windowEvent(sdl.EventWindowFocusLost)
			input.first.windowEvent(sdl.EventWindowFocusGained)
			input.second.windowEvent(sdl.EventWindowFocusGained)
			for _, w := range []applicationInputWindow{input.first, input.second} {
				Expect(w.handle.RequestFocus("editor")).To(Succeed())
			}
			Expect(input.second.handle.Post(func() error {
				Expect(sdl.TextInputActive(input.first.native)).To(BeTrue())
				Expect(sdl.TextInputActive(input.second.native)).To(BeTrue())
				input.text(input.first, sdl.EventTextInput, "A")
				input.text(input.first, sdl.EventTextEditing, "未完")
				return input.first.handle.Post(func() error {
					Expect(first.edits).To(HaveLen(1))
					Expect(input.first.handle.RequestBlur()).To(Succeed())
					Expect(input.first.handle.Post(func() error {
						Expect(sdl.TextInputActive(input.first.native)).To(BeFalse())
						Expect(sdl.TextInputActive(input.second.native)).To(BeTrue())
						return nil
					})).To(Succeed())
					Expect(input.first.handle.RequestFocus(first.ID())).To(Succeed())
					Expect(input.first.handle.Post(func() error {
						Expect(sdl.TextInputActive(input.first.native)).To(BeTrue())
						Expect(first.state.Text()).To(Equal("A"))
						// Backspace must edit committed text, not stale preedit.
						input.first.key(sdl.KeycodeBackspace)
						input.text(input.first, sdl.EventTextInput, "B")
						input.quit()
						return nil
					})).To(Succeed())
					input.text(input.first, sdl.EventTextInput, "stale commit")
					input.text(input.second, sdl.EventTextInput, "日本")
					return nil
				})
			})).To(Succeed())
		})
		Expect(first.state.Text()).To(Equal("B"))
		Expect(second.state.Text()).To(Equal("日本"))
	})

	It("keeps independent selections for identical editor IDs across windows", func() {
		var input applicationInputTest
		first, second := newApplicationInputEditor(), newApplicationInputEditor()
		first.state.SetText("abc")
		second.state.SetText("abc")
		Expect(first.state.SetSelection(2, 1)).To(Succeed())
		Expect(second.state.SetSelection(0, 2)).To(Succeed())
		input.run(first, second, func() {
			input.first.windowEvent(sdl.EventWindowFocusGained)
			input.second.windowEvent(sdl.EventWindowFocusGained)
			Expect(input.first.handle.RequestFocus(first.ID())).To(Succeed())
			Expect(input.second.handle.RequestFocus(second.ID())).To(Succeed())
			Expect(input.second.handle.Post(func() error {
				input.text(input.first, sdl.EventTextInput, "X")
				input.second.key(sdl.KeycodeDelete)
				input.quit()
				return nil
			})).To(Succeed())
		})
		Expect(first.state.Text()).To(Equal("aXc"))
		Expect(second.state.Text()).To(Equal("c"))
		firstAnchor, firstActive := first.state.Selection()
		secondAnchor, secondActive := second.state.Selection()
		Expect([]int{firstAnchor, firstActive, secondAnchor, secondActive}).To(Equal([]int{2, 2, 0, 0}))
	})

	It("uses the target's geometry for wheel input and cancels only the closing window's capture", func() {
		var input applicationInputTest
		var firstClicks, secondClicks int
		first := &applicationInputButton{Button: widget.NewButton("button", "First", widget.DefaultStyle(), func() { firstClicks++ })}
		second := &applicationInputButton{Button: widget.NewButton("button", "Second", widget.DefaultStyle(), func() {
			secondClicks++
			Expect(input.first.handle.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			Expect(first.pointer).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerCancel}))
			Expect(first.StateMetadata().Active).To(BeFalse())
		})}
		input.run(first, second, func() {
			input.first.wheel(110, 1) // Outside the 96-pixel window.
			input.second.wheel(110, 2)
			Expect(input.second.handle.Post(func() error {
				Expect(first.wheels).To(BeEmpty())
				Expect(second.wheels).To(Equal([]float32{2}))
				// SDL enqueues the resize for the first window. The same point
				// must now hit it, without shrinking the wider sibling.
				Expect(sdl.SetWindowSize(input.first.native, 128, 64)).To(BeTrue(), sdl.GetError())
				input.first.wheel(110, 3)
				input.second.wheel(135, 4)
				input.first.button(sdl.EventMouseButtonDown)
				input.second.button(sdl.EventMouseButtonDown)
				return input.second.handle.Post(func() error {
					Expect(first.StateMetadata().Active).To(BeTrue())
					Expect(second.StateMetadata().Active).To(BeTrue())
					input.first.windowEvent(sdl.EventWindowCloseRequested)
					input.first.button(sdl.EventMouseButtonUp)
					input.second.button(sdl.EventMouseButtonUp)
					input.quit()
					return nil
				})
			})).To(Succeed())
		})
		Expect(first.wheels).To(Equal([]float32{3}))
		Expect(second.wheels).To(Equal([]float32{2, 4}))
		Expect(first.pointer).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerCancel}))
		Expect(second.pointer).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerUp}))
		Expect(firstClicks).To(BeZero())
		Expect(secondClicks).To(Equal(1))
	})
})

type applicationInputEditor struct {
	*widget.InputBox
	state *widget.TextState
	edits []ui.Event
}

func newApplicationInputEditor() *applicationInputEditor {
	state := widget.NewTextState()
	return &applicationInputEditor{InputBox: widget.NewInputBox("editor", state, widget.DefaultStyle(), nil), state: state}
}

func (e *applicationInputEditor) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	if event.Type == ui.EventTextEditing {
		e.edits = append(e.edits, event)
	}
	return e.InputBox.HandleEvent(ctx, event)
}

type applicationInputButton struct {
	*widget.Button
	pointer []ui.EventType
	wheels  []float32
}

func (b *applicationInputButton) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	switch event.Type {
	case ui.EventPointerDown, ui.EventPointerCancel, ui.EventPointerUp:
		b.pointer = append(b.pointer, event.Type)
	case ui.EventMouseWheel:
		b.wheels = append(b.wheels, event.Wheel.Y)
	}
	return b.Button.HandleEvent(ctx, event)
}

type applicationInputTest struct {
	first, second applicationInputWindow
	textMemory    runtime.Pinner
}

type applicationInputWindow struct {
	handle *Handle
	native *sdl.Window
	id     sdl.WindowID
}

func (test *applicationInputTest) run(first, second ui.Element, enqueue func()) {
	GinkgoHelper()
	t := GinkgoT()
	t.Setenv("SDL_VIDEO_DRIVER", "dummy")
	t.Setenv("SDL_VIDEODRIVER", "dummy")
	t.Setenv("SDL_RENDER_DRIVER", "software")
	bus := "unix:path=" + filepath.Join(t.TempDir(), "absent-bus")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", bus)
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", bus)
	// The windows do not opt into an accessibility transport.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer test.textMemory.Unpin()

	var watchdog *time.Timer
	defer func() {
		if watchdog != nil {
			watchdog.Stop()
		}
	}()
	err := RunApp(func(app *Application) error {
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
		test.first.open(app, "first", 96, first)
		test.second.open(app, "second", 144, second)
		Expect(test.first.id).NotTo(Equal(test.second.id))
		// Ignore startup events and establish all input state via our queue.
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		watchdog = time.AfterFunc(5*time.Second, func() { _ = app.Quit() })
		enqueue()
		return nil
	})
	if watchdog != nil {
		Expect(watchdog.Stop()).To(BeTrue(), "timed out dispatching the SDL input script")
	}
	Expect(err).NotTo(HaveOccurred())
}

func (test *applicationInputTest) text(w applicationInputWindow, typ sdl.EventType, text string) {
	GinkgoHelper()
	// The Go binding hides the SDL text pointer. Keep the NUL-terminated
	// payload pinned until RunApp returns, including if SDL drops the event.
	type textEvent struct {
		sdl.CommonEvent
		WindowID      sdl.WindowID
		Text          *byte
		Start, Length int32
	}
	payload := []byte(text + "\x00")
	test.textMemory.Pin(&payload[0])
	var raw sdl.Event
	*(*textEvent)(unsafe.Pointer(&raw)) = textEvent{
		Type: typ, WindowID: w.id, Text: &payload[0], Start: 1, Length: 1,
	}
	Expect(sdl.PushEvent(&raw)).To(BeTrue(), sdl.GetError())
}

func (test *applicationInputTest) quit() {
	GinkgoHelper()
	var raw sdl.Event
	(*sdl.CommonEvent)(unsafe.Pointer(&raw)).Type = sdl.EventQuit
	Expect(sdl.PushEvent(&raw)).To(BeTrue(), sdl.GetError())
}

func (w *applicationInputWindow) open(app *Application, title string, width int32, root ui.Element) {
	GinkgoHelper()
	var err error
	w.handle, err = app.NewWindow(WindowOptions{Title: title, Width: width, Height: 64, Backend: "renderer"},
		func(_ *Handle, backend string, fallback error) (ui.Element, error) {
			Expect(backend).To(Equal("renderer"))
			Expect(fallback).NotTo(HaveOccurred())
			return root, nil
		})
	Expect(err).NotTo(HaveOccurred())
	for _, native := range sdl.GetWindows() {
		if sdl.GetWindowTitle(native) == title {
			w.native, w.id = native, sdl.GetWindowID(native)
			break
		}
	}
	Expect(w.id).NotTo(BeZero())
}

func (w applicationInputWindow) key(key sdl.Keycode) {
	GinkgoHelper()
	var raw sdl.Event
	*(*sdl.KeyboardEvent)(unsafe.Pointer(&raw)) = sdl.KeyboardEvent{Type: sdl.EventKeyDown, WindowID: w.id, Key: key, Down: true}
	Expect(sdl.PushEvent(&raw)).To(BeTrue(), sdl.GetError())
}

func (w applicationInputWindow) windowEvent(typ sdl.EventType) {
	GinkgoHelper()
	var raw sdl.Event
	*(*sdl.WindowEvent)(unsafe.Pointer(&raw)) = sdl.WindowEvent{Type: typ, WindowID: w.id}
	Expect(sdl.PushEvent(&raw)).To(BeTrue(), sdl.GetError())
}

func (w applicationInputWindow) wheel(x, delta float32) {
	GinkgoHelper()
	var raw sdl.Event
	*(*sdl.MouseWheelEvent)(unsafe.Pointer(&raw)) = sdl.MouseWheelEvent{Type: sdl.EventMouseWheel, WindowID: w.id, MouseX: x, MouseY: 10, Y: delta}
	Expect(sdl.PushEvent(&raw)).To(BeTrue(), sdl.GetError())
}

func (w applicationInputWindow) button(typ sdl.EventType) {
	GinkgoHelper()
	var raw sdl.Event
	*(*sdl.MouseButtonEvent)(unsafe.Pointer(&raw)) = sdl.MouseButtonEvent{
		Type: typ, WindowID: w.id, Button: uint8(sdl.ButtonLeft), Down: typ == sdl.EventMouseButtonDown, X: 10, Y: 10,
	}
	Expect(sdl.PushEvent(&raw)).To(BeTrue(), sdl.GetError())
}
