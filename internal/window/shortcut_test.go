package window

import (
	"errors"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Window keyboard shortcuts", func() {
	var p *fakePlatform
	var w *window

	attach := func(root ui.Element) {
		var err error
		w, err = newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
	}
	key := func(name ui.Key, mods sdl.Keymod, repeat bool) {
		Expect(w.routeNative(sdl3.EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: name}, Modifiers: mods, Repeat: repeat,
		})).To(Succeed())
	}

	BeforeEach(func() {
		p = &fakePlatform{size: testViewport, focus: true}
	})

	It("gives the focused control first refusal, without evaluating a handled command", func() {
		var order []string
		consume := true
		root := &testElement{id: "root", event: func(_ *ui.EventContext, _ ui.Event) bool {
			order = append(order, "focused")
			return consume
		}}
		attach(root)
		Expect(w.router.Focus(root.ID())).To(Succeed())
		Expect(w.commands.Register(shortcut.Command{
			ID: "find", Shortcut: "Ctrl+F",
			Enabled: func() bool { order = append(order, "enabled"); return true },
			Execute: func() { order = append(order, "execute") },
		}, false)).To(Succeed())
		key("F", sdl.KeymodLCtrl, false)
		Expect(order).To(Equal([]string{"focused"}))
		consume = false
		key("F", sdl.KeymodLCtrl, false)
		Expect(order).To(Equal([]string{"focused", "focused", "enabled", "execute"}))
	})

	DescribeTable("matches only eligible exact logical keydowns", func(kind ui.EventType, mods sdl.Keymod, repeat, suppress, executes bool) {
		attach(&testElement{id: "root"})
		called := false
		Expect(w.commands.Bind("Ctrl+Alt+Shift+Super+F", func() { called = true }, false)).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{
			Event: ui.Event{Type: kind, Key: "f"}, Modifiers: mods, Repeat: repeat, SuppressKeyboard: suppress,
		})).To(Succeed())
		Expect(called).To(Equal(executes))
	},
		Entry("either modifier side, locks ignored", ui.EventKeyDown, sdl.KeymodLCtrl|sdl.KeymodRAlt|sdl.KeymodLShift|sdl.KeymodRGui|sdl.KeymodCaps|sdl.KeymodNum|sdl.KeymodScroll, false, false, true),
		Entry("another modifier set", ui.EventKeyDown, sdl.KeymodCtrl|sdl.KeymodAlt|sdl.KeymodGui, false, false, false),
		Entry("AltGr", ui.EventKeyDown, sdl.KeymodCtrl|sdl.KeymodAlt|sdl.KeymodShift|sdl.KeymodGui|sdl.KeymodMode, false, false, false),
		Entry("level five", ui.EventKeyDown, sdl.KeymodCtrl|sdl.KeymodAlt|sdl.KeymodShift|sdl.KeymodGui|sdl.KeymodLevel5, false, false, false),
		Entry("keyup", ui.EventKeyUp, sdl.KeymodCtrl|sdl.KeymodAlt|sdl.KeymodShift|sdl.KeymodGui, false, false, false),
		Entry("repeat", ui.EventKeyDown, sdl.KeymodCtrl|sdl.KeymodAlt|sdl.KeymodShift|sdl.KeymodGui, true, false, false),
		Entry("suppressed native keyboard", ui.EventKeyDown, sdl.KeymodCtrl|sdl.KeymodAlt|sdl.KeymodShift|sdl.KeymodGui, false, true, false),
	)

	It("leaves typing in the focused editor and executes a non-text chord there", func() {
		state := widget.NewTextState()
		editor := widget.NewInputBox("editor", state, widget.DefaultStyle(), nil)
		attach(editor)
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		for _, binding := range []string{"A", "Shift+A", "Alt+A", "Space"} {
			Expect(w.commands.Bind(binding, func() { Fail("printable binding stole editor input") }, false)).To(Succeed())
		}
		called := false
		Expect(w.commands.Bind("Ctrl+A", func() { Fail("window command stole Select All") }, false)).To(Succeed())
		Expect(w.commands.Bind("Ctrl+S", func() { called = true }, false)).To(Succeed())
		key("A", 0, false)
		key("A", sdl.KeymodShift, false)
		key("A", sdl.KeymodAlt, false)
		key("Space", 0, false)
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Text: "aA "}})).To(Succeed())
		Expect(state.Text()).To(Equal("aA "))
		key("A", sdl.KeymodCtrl, false)
		anchor, active := state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{0, len(state.Text())}))
		key("ArrowLeft", sdl.KeymodRShift|sdl.KeymodCaps, false)
		anchor, active = state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{0, 2}))
		key("S", sdl.KeymodCtrl, false)
		Expect(called).To(BeTrue())
	})

	It("does not consume Ctrl+Shift+A as the editor's plain Select All", func() {
		state := widget.NewTextState()
		state.SetText("abc")
		field := widget.NewInputBox("field", state, widget.DefaultStyle(), nil)
		attach(field)
		Expect(w.router.Focus(field.ID())).To(Succeed())
		called := 0
		Expect(w.commands.Bind("Ctrl+Shift+A", func() { called++ }, false)).To(Succeed())
		key("A", sdl.KeymodLShift|sdl.KeymodRCtrl, false)
		Expect(called).To(Equal(1))
		anchor, active := state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{3, 3}))
	})

	It("leaves the first Escape to cancel editor preedit and allows a subsequent fresh Escape", func() {
		editor := widget.NewInputBox("editor", widget.NewTextState(), widget.DefaultStyle(), nil)
		attach(editor)
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		var calls []string
		for _, binding := range []string{"Enter", "Escape", "Ctrl+F"} {
			Expect(w.commands.Bind(binding, func() { calls = append(calls, binding) }, false)).To(Succeed())
		}
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "候補"}})).To(Succeed())
		key("Enter", 0, false)
		key("F", sdl.KeymodLCtrl, false)
		key("Escape", 0, false)
		key("Escape", 0, true)
		Expect(calls).To(BeEmpty())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyUp, Key: "Escape"}})).To(Succeed())
		key("Escape", 0, false)
		Expect(calls).To(Equal([]string{"Escape"}))
	})

	DescribeTable("keeps native preedit active after a custom editor declines Escape", func(rendersPreedit bool) {
		root := &testElement{id: "root", intent: ui.TextInputIntent{Owner: "root", Mode: ui.TextInputText}}
		root.event = func(_ *ui.EventContext, event ui.Event) bool {
			return rendersPreedit && event.Type == ui.EventTextEditing
		}
		attach(root)
		Expect(w.router.Focus(root.ID())).To(Succeed())
		called := 0
		Expect(w.commands.Bind("Escape", func() { called++ }, false)).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "候補"}})).To(Succeed())
		key("Escape", 0, false)
		key("Escape", 0, false)
		Expect(called).To(BeZero())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing}})).To(Succeed())
		key("Escape", 0, false)
		Expect(called).To(Equal(1))
	}, Entry("when the editor displays preedit", true), Entry("when the editor ignores preedit events", false))

	It("preserves Tab traversal and prevents only opted-in activation repeats from reaching a button", func() {
		clicks := 0
		button := widget.NewButton("button", "Button", widget.DefaultStyle(), func() { clicks++ })
		attach(button)
		Expect(w.commands.Bind("Tab", func() { Fail("Tab shortcut overrode traversal") }, false)).To(Succeed())
		key("Tab", 0, false)
		Expect(w.router.Focused()).To(Equal(button.ID()))
		key("Enter", 0, true)
		Expect(clicks).To(Equal(1), "unbound keys retain focused repeat behavior")
		Expect(w.commands.Bind("Enter", func() { Fail("button did not get first refusal") }, false)).To(Succeed())
		key("Enter", 0, false)
		key("Enter", 0, true)
		Expect(clicks).To(Equal(2))
	})

	It("keeps composition when a custom editor consumes Escape for another purpose", func() {
		root := &testElement{id: "editor", intent: ui.TextInputIntent{Owner: "editor", Mode: ui.TextInputText}}
		cancellations := 0
		root.event = func(_ *ui.EventContext, event ui.Event) bool {
			if event.Type == ui.EventTextEditing && event.Text == "" {
				cancellations++
			}
			return event.Type == ui.EventTextEditing || event.Key == "Escape"
		}
		attach(root)
		Expect(w.router.Focus(root.ID())).To(Succeed())
		calls := 0
		Expect(w.commands.Bind("Ctrl+F", func() { calls++ }, false)).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "候補"}})).To(Succeed())
		key("Escape", 0, false)
		key("F", sdl.KeymodLCtrl, false)
		w.frameHidden = true
		Expect(w.syncTextInput()).To(Succeed())
		Expect(calls).To(BeZero())
		Expect(cancellations).To(Equal(1))
	})

	It("lets a searchable dropdown consume Enter and Escape before the window", func() {
		state := widget.NewDropdownState()
		selections := 0
		dropdown := widget.NewDropdown("menu", []string{"One", "Two"}, state, widget.DefaultStyle(), func(int) { selections++ }, true)
		attach(dropdown)
		Expect(w.router.Focus(dropdown.ID())).To(Succeed())
		var calls []string
		for _, binding := range []string{"Enter", "Escape"} {
			Expect(w.commands.Bind(binding, func() { calls = append(calls, binding) }, false)).To(Succeed())
		}
		key("Enter", 0, false)
		key("Enter", 0, true)
		Expect(state.Open()).To(BeTrue())
		Expect(selections).To(BeZero())
		key("Enter", 0, false)
		Expect(state.Open()).To(BeFalse())
		Expect(selections).To(Equal(1))
		key("Enter", 0, false)
		Expect(w.router.Focus(dropdown.SearchInput().ID())).To(Succeed())
		key("Escape", 0, false)
		key("Escape", 0, true)
		Expect(state.Open()).To(BeFalse())
		Expect(w.router.Focused()).To(Equal(dropdown.ID()))
		Expect(calls).To(BeEmpty())
		key("Escape", 0, false)
		Expect(calls).To(Equal([]string{"Escape"}))
	})

	It("does not run a disabled command, replaced command, or predicate after close", func() {
		attach(&testElement{id: "root"})
		var calls []string
		fired := func() { calls = append(calls, "stale") }
		command := shortcut.Command{ID: "find", Shortcut: "Ctrl+F", Execute: fired, Enabled: func() bool { return false }}
		Expect(w.commands.Register(command, false)).To(Succeed())
		key("F", sdl.KeymodCtrl, false)
		command.Enabled = func() bool {
			Expect(w.commands.Bind("Ctrl+F", func() { calls = append(calls, "replacement") }, true)).To(Succeed())
			return true
		}
		Expect(w.commands.Register(command, false)).To(Succeed())
		key("F", sdl.KeymodCtrl, false)
		Expect(calls).To(BeEmpty())
		key("F", sdl.KeymodCtrl, false)
		Expect(calls).To(Equal([]string{"replacement"}))

		command.Enabled = func() bool {
			calls = append(calls, "close")
			Expect(w.Close()).To(Succeed())
			return true
		}
		Expect(w.commands.Register(command, true)).To(Succeed())
		key("F", sdl.KeymodCtrl, false)
		key("F", sdl.KeymodCtrl, false)
		Expect(calls).To(Equal([]string{"replacement", "close"}))
	})

	It("allows Execute to replace the binding and close without running native sync after close", func() {
		editor := widget.NewInputBox("editor", widget.NewTextState(), widget.DefaultStyle(), nil)
		attach(editor)
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.commands.Bind("F8", func() {
			Expect(w.commands.Bind("F8", func() { Fail("closed window executed the replacement") }, true)).To(Succeed())
			w.router.Blur()
			Expect(w.Close()).To(Succeed())
		}, false)).To(Succeed())
		p.ownerErr = errors.New("native sync after close")
		key("F8", 0, false)
		Expect(p.intent.Owner).To(Equal(editor.ID()), "teardown owns stopping the native session")
		key("F8", 0, false)
	})

	It("invalidates and reconciles native text input after execution and propagates sync failures", func() {
		editor := widget.NewInputBox("editor", widget.NewTextState(), widget.DefaultStyle(), nil)
		attach(editor)
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(p.intent.Owner).To(Equal(editor.ID()))
		Expect(w.commands.Bind("F8", func() { Expect(w.router.SetDisabled(editor.ID(), true)).To(Succeed()) }, false)).To(Succeed())
		w.dirty, w.layoutDirty = false, false
		p.ownerErr = errors.New("test sync failure")
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "F8"}})).To(MatchError(p.ownerErr))
		Expect(w.dirty && w.layoutDirty).To(BeTrue())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(p.intent).To(BeZero())
	})
})
