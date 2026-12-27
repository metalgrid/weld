package window

import (
	"errors"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type clipboardPlatform struct {
	fakePlatform
	contents string
	reads    int
	writes   []string
	writeErr error
	onRead   func()
	onWrite  func()
}

func (p *clipboardPlatform) KeyboardFocused() bool { return p.focus }

func (p *clipboardPlatform) ReadClipboard() (string, error) {
	p.reads++
	if p.onRead != nil {
		p.onRead()
	}
	return p.contents, nil
}

func (p *clipboardPlatform) WriteClipboard(text string) error {
	p.writes = append(p.writes, text)
	if p.onWrite != nil {
		p.onWrite()
	}
	if p.writeErr != nil {
		return p.writeErr
	}
	p.contents = text
	return nil
}

var _ = Describe("Window clipboard shortcuts", func() {
	var p *clipboardPlatform
	var w *window

	attach := func(root ui.Element) {
		var err error
		w, err = newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
	}
	keydown := func(key ui.Key, mods sdl.Keymod) sdl3.EventResult {
		return sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: key}, Modifiers: mods}
	}
	key := func(name ui.Key) {
		Expect(w.routeNative(keydown(name, sdl.KeymodLCtrl))).To(Succeed())
	}
	var state *widget.TextState
	var changes []string
	input := func(id ui.ID) *widget.InputBox {
		return widget.NewInputBox(id, state, widget.DefaultStyle(), func(value string) {
			changes = append(changes, value)
		})
	}
	attachInput := func() {
		editor := input("editor")
		attach(editor)
		Expect(w.router.Focus(editor.ID())).To(Succeed())
	}
	expectSelection := func(anchor, active int) {
		a, b := state.Selection()
		Expect([]int{a, b}).To(Equal([]int{anchor, active}))
	}

	BeforeEach(func() {
		p = &clipboardPlatform{fakePlatform: fakePlatform{size: testViewport, focus: true}}
		state = widget.NewTextState()
		state.SetText("aéz")
		Expect(state.SetSelection(len("aé"), len("a"))).To(Succeed())
		changes = nil
	})

	DescribeTable("gives the focused input first refusal before all shortcut scopes", func(name ui.Key, reads int, writes []string, text string, notifications []string) {
		attachInput()
		p.contents = "猫"
		var calls []string
		w.appCommands = new(shortcut.Registry)
		for _, scope := range []*shortcut.Registry{w.focusedCommands("editor", true), &w.commands, w.appCommands} {
			Expect(scope.Register(shortcut.Command{
				ID: "clipboard", Shortcut: "Ctrl+" + string(name),
				Enabled: func() bool { calls = append(calls, "enabled"); return true },
				Execute: func() { calls = append(calls, "execute") },
			}, false)).To(Succeed())
		}

		Expect(w.routeNative(keydown(name, sdl.KeymodRCtrl|sdl.KeymodCaps|sdl.KeymodNum|sdl.KeymodScroll))).To(Succeed())
		Expect(calls).To(BeEmpty(), "a handled clipboard chord must not evaluate the binding")
		Expect(p.reads).To(Equal(reads))
		Expect(p.writes).To(Equal(writes))
		Expect(state.Text()).To(Equal(text))
		Expect(changes).To(Equal(notifications))
		switch name {
		case "C":
			expectSelection(len("aé"), len("a"))
		case "X":
			expectSelection(len("a"), len("a"))
		case "V":
			expectSelection(len("a猫"), len("a猫"))
		}
	},
		Entry("copy", ui.Key("C"), 0, []string{"é"}, "aéz", []string(nil)),
		Entry("cut", ui.Key("X"), 0, []string{"é"}, "az", []string{"az"}),
		Entry("paste", ui.Key("V"), 1, []string(nil), "a猫z", []string{"a猫z"}),
	)

	DescribeTable("rejects ineligible clipboard key events", func(kind ui.EventType, mods sdl.Keymod, repeat, suppress bool) {
		attachInput()
		p.contents = "new"
		for _, name := range []ui.Key{"C", "X", "V"} {
			Expect(w.commands.Bind("Ctrl+"+string(name), func() { Fail("ineligible key reached its exact binding") }, false)).To(Succeed())
			Expect(w.routeNative(sdl3.EventResult{
				Event: ui.Event{Type: kind, Key: name}, Modifiers: mods, Repeat: repeat, SuppressKeyboard: suppress,
			})).To(Succeed())
		}
		Expect(p.reads).To(BeZero())
		Expect(p.writes).To(BeEmpty())
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())
	},
		Entry("without Ctrl", ui.EventKeyDown, sdl.Keymod(0), false, false),
		Entry("extra Shift", ui.EventKeyDown, sdl.KeymodLCtrl|sdl.KeymodRShift, false, false),
		Entry("extra Alt", ui.EventKeyDown, sdl.KeymodLCtrl|sdl.KeymodLAlt, false, false),
		Entry("extra Super", ui.EventKeyDown, sdl.KeymodLCtrl|sdl.KeymodLGui, false, false),
		Entry("AltGr", ui.EventKeyDown, sdl.KeymodLCtrl|sdl.KeymodMode, false, false),
		Entry("keyup", ui.EventKeyUp, sdl.KeymodLCtrl, false, false),
		Entry("repeat", ui.EventKeyDown, sdl.KeymodLCtrl, true, false),
		Entry("suppressed native keyboard", ui.EventKeyDown, sdl.KeymodLCtrl, false, true),
	)

	It("blocks clipboard and bindings during IME preedit, then accepts a fresh paste", func() {
		attachInput()
		p.contents = "新"
		for _, name := range []string{"C", "X", "V"} {
			Expect(w.commands.Bind("Ctrl+"+name, func() { Fail("clipboard binding ran") }, false)).To(Succeed())
		}
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "候補"}})).To(Succeed())
		key("C")
		key("X")
		key("V")
		Expect(p.reads).To(BeZero())
		Expect(p.writes).To(BeEmpty())
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())

		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing}})).To(Succeed())
		key("V")
		Expect(p.reads).To(Equal(1))
		Expect(changes).To(Equal([]string{"a新z"}))
	})

	It("allows password paste without copying or cutting the selected password", func() {
		password := widget.NewPasswordBox("password", state, widget.DefaultStyle(), func(value string) {
			changes = append(changes, value)
		})
		attach(password)
		Expect(w.router.Focus(password.ID())).To(Succeed())
		p.contents = "replacement"
		key("C")
		key("X")
		Expect(p.reads).To(BeZero())
		Expect(p.writes).To(BeEmpty())
		Expect(p.contents).To(Equal("replacement"))
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())

		Expect(w.commands.Bind("Ctrl+V", func() { Fail("window binding stole password paste") }, false)).To(Succeed())
		key("V")
		Expect(p.reads).To(Equal(1))
		Expect(state.Text()).To(Equal("areplacementz"))
		Expect(changes).To(Equal([]string{"areplacementz"}))
	})

	It("leaves clipboard commands to the window when only the dropdown search is disabled", func() {
		search := widget.NewDropdownState()
		search.SetOpen(true)
		menu := widget.NewDropdown("menu", []string{"One"}, search, widget.DefaultStyle(), nil, true)
		attach(menu)
		Expect(w.router.Focus(menu.ID())).To(Succeed())
		Expect(w.router.SetDisabled(menu.SearchInput().ID(), true)).To(Succeed())
		var calls []ui.Key
		for _, name := range []ui.Key{"C", "X", "V"} {
			Expect(w.commands.Bind("Ctrl+"+string(name), func() { calls = append(calls, name) }, false)).To(Succeed())
			key(name)
		}
		Expect(calls).To(Equal([]ui.Key{"C", "X", "V"}))
		Expect(p.reads).To(BeZero())
		Expect(p.writes).To(BeEmpty())
		Expect(w.router.Focused()).To(Equal(menu.ID()))
	})

	It("targets the open dropdown search from either of its focus targets", func() {
		search := widget.NewDropdownState()
		search.SetOpen(true)
		menu := widget.NewDropdown("menu", []string{"One", "Two"}, search, widget.DefaultStyle(), nil, true)
		attach(menu)
		Expect(w.router.Focus(menu.ID())).To(Succeed())
		p.contents = "On"
		key("V")
		Expect(search.SearchText()).To(Equal("On"))

		Expect(w.router.Focus(menu.SearchInput().ID())).To(Succeed())
		key("A")
		key("X")
		Expect(search.SearchText()).To(BeEmpty())
		Expect(p.writes).To(Equal([]string{"On"}))
	})

	It("uses the receiving window's editor and clipboard even when both editors have the same ID", func() {
		attachInput()
		p.contents = "first"
		secondState := widget.NewTextState()
		secondState.SetText("two")
		secondPlatform := &clipboardPlatform{fakePlatform: fakePlatform{size: testViewport, focus: true}, contents: "!"}
		secondEditor := widget.NewInputBox("editor", secondState, widget.DefaultStyle(), nil)
		secondWindow, err := newWindow(secondPlatform, secondEditor)
		Expect(err).NotTo(HaveOccurred())
		Expect(secondWindow.router.Focus(secondEditor.ID())).To(Succeed())

		Expect(secondWindow.routeNative(keydown("V", sdl.KeymodLCtrl))).To(Succeed())
		Expect(secondState.Text()).To(Equal("two!"))
		Expect(state.Text()).To(Equal("aéz"))
		Expect(p.reads).To(BeZero())
		key("V")
		Expect(state.Text()).To(Equal("afirstz"))
		Expect(secondState.Text()).To(Equal("two!"))
		Expect(p.reads).To(Equal(1))
		Expect(secondPlatform.reads).To(Equal(1))
	})

	DescribeTable("does not edit either input after the clipboard callback transfers focus", func(name ui.Key) {
		first := input("first")
		secondState := widget.NewTextState()
		secondState.SetText("untouched")
		second := widget.NewInputBox("second", secondState, widget.DefaultStyle(), nil)
		attach(ui.NewColumn("root", first, second))
		Expect(w.router.Focus(first.ID())).To(Succeed())
		p.contents = "stale"
		transfer := func() { Expect(w.router.Focus(second.ID())).To(Succeed()) }
		p.onRead, p.onWrite = transfer, transfer

		key(name)
		Expect(w.router.Focused()).To(Equal(second.ID()), "clipboard I/O must run the transfer callback")
		Expect(p.intent.Owner).To(Equal(second.ID()))
		Expect(state.Text()).To(Equal("aéz"))
		Expect(secondState.Text()).To(Equal("untouched"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())
	}, Entry("during paste read", ui.Key("V")), Entry("during cut write", ui.Key("X")))

	It("notifies once when pasting even if the notification moves focus", func() {
		secondState := widget.NewTextState()
		secondState.SetText("untouched")
		second := widget.NewInputBox("second", secondState, widget.DefaultStyle(), nil)
		first := widget.NewInputBox("first", state, widget.DefaultStyle(), func(value string) {
			changes = append(changes, value)
			Expect(w.router.Focus(second.ID())).To(Succeed())
		})
		attach(ui.NewColumn("root", first, second))
		Expect(w.router.Focus(first.ID())).To(Succeed())
		p.contents = "new"

		key("V")
		Expect(changes).To(Equal([]string{"anewz"}))
		Expect(state.Text()).To(Equal("anewz"))
		Expect(secondState.Text()).To(Equal("untouched"))
		Expect(w.router.Focused()).To(Equal(second.ID()))
		Expect(p.intent.Owner).To(Equal(second.ID()))
	})

	It("preserves text and selection if writing the cut fails", func() {
		attachInput()
		p.contents = "old"
		p.writeErr = errors.New("test clipboard write failed")
		Expect(w.commands.Bind("Ctrl+X", func() { Fail("failed cut fell through to a binding") }, false)).To(Succeed())

		// Whether the backend error is surfaced does not affect cut atomicity.
		_ = w.routeNative(keydown("X", sdl.KeymodLCtrl))
		Expect(p.writes).To(Equal([]string{"é"}))
		Expect(p.contents).To(Equal("old"))
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())
	})

	DescribeTable("pastes only the first line and preserves its Unicode text", func(lineBreak string) {
		attachInput()
		const line = "👩‍💻e\u0301猫"
		p.contents = line + lineBreak + "ignored"

		key("V")
		Expect(p.reads).To(Equal(1))
		Expect(state.Text()).To(Equal("a" + line + "z"))
		expectSelection(len("a"+line), len("a"+line))
		Expect(changes).To(Equal([]string{"a" + line + "z"}))
	}, Entry("LF", "\n"), Entry("CRLF", "\r\n"), Entry("CR", "\r"))

	DescribeTable("does not replace a selection when the clipboard has no first-line text", func(contents string) {
		attachInput()
		p.contents = contents
		key("V")
		Expect(p.reads).To(Equal(1))
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())
	}, Entry("empty clipboard", ""), Entry("empty first line", "\nignored"))

	It("does not write an empty selection when copying or cutting", func() {
		attachInput()
		p.contents = "old"
		Expect(state.SetSelection(1, 1)).To(Succeed())
		key("C")
		key("X")
		Expect(p.reads).To(BeZero())
		Expect(p.writes).To(BeEmpty())
		Expect(p.contents).To(Equal("old"))
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(1, 1)
		Expect(changes).To(BeEmpty())
	})

	It("accepts a clipboard payload at the 1 MiB boundary in bytes", func() {
		attachInput()
		const limit = 1 << 20
		p.contents = strings.Repeat("é", limit/len("é"))
		key("V")
		Expect(p.reads).To(Equal(1))
		Expect(state.Text()).To(HaveLen(limit + 2))
		Expect(state.Text() == "a"+p.contents+"z").To(BeTrue())
		expectSelection(limit+1, limit+1)
		Expect(changes).To(HaveLen(1))
	})

	It("rejects a clipboard payload one byte above 1 MiB before taking its first line", func() {
		attachInput()
		const limit = 1 << 20
		p.contents = "é\n" + strings.Repeat("é", (limit-2)/len("é"))
		Expect(p.contents).To(HaveLen(limit + 1))
		key("V")
		Expect(p.reads).To(Equal(1))
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())
	})

	DescribeTable("leaves clipboard chords to window bindings without an eligible built-in editor", func(disable bool) {
		attachInput()
		if disable {
			Expect(w.router.SetDisabled("editor", true)).To(Succeed())
		} else {
			w.router.Blur()
		}
		var calls []string
		for _, name := range []string{"C", "X", "V"} {
			Expect(w.commands.Bind("Ctrl+"+name, func() { calls = append(calls, name) }, false)).To(Succeed())
			key(ui.Key(name))
		}
		Expect(calls).To(Equal([]string{"C", "X", "V"}))
		Expect(p.reads).To(BeZero())
		Expect(p.writes).To(BeEmpty())
		Expect(state.Text()).To(Equal("aéz"))
		expectSelection(len("aé"), len("a"))
		Expect(changes).To(BeEmpty())
	}, Entry("disabled input", true), Entry("no focus owner", false))

	It("does not give a custom control clipboard access merely because it requests text input", func() {
		custom := &testElement{id: "custom", intent: ui.TextInputIntent{Owner: "custom", Mode: ui.TextInputText}}
		attach(custom)
		Expect(w.router.Focus(custom.ID())).To(Succeed())
		calls := 0
		Expect(w.commands.Bind("Ctrl+V", func() { calls++ }, false)).To(Succeed())
		p.contents = "not for the custom control"

		key("V")
		Expect(calls).To(Equal(1))
		Expect(p.reads).To(BeZero())
		Expect(p.writes).To(BeEmpty())
	})
})
