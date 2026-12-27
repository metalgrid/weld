package window

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func (w *window) testFocusScope(id ui.ID) *shortcut.Registry {
	w.scopeMu.Lock()
	defer w.scopeMu.Unlock()
	if w.scopes[id] == nil {
		w.setFocusedCommandsLocked(id, new(shortcut.Registry))
	}
	return w.scopes[id]
}

var _ = Describe("Scoped keyboard shortcuts", func() {
	var w *window
	var root, child, other *testElement

	BeforeEach(func() {
		root = &testElement{id: "root"}
		child = &testElement{id: "child"}
		other = &testElement{id: "other"}
		var err error
		w, err = newWindow(&fakePlatform{size: testViewport, focus: true}, root, child, other)
		Expect(err).NotTo(HaveOccurred())
		w.appCommands = new(shortcut.Registry)
		Expect(w.router.Focus(child.ID())).To(Succeed())
	})

	press := func(key ui.Key, mods sdl.Keymod, repeat bool) {
		Expect(w.routeNative(sdl3.EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: key}, Modifiers: mods, Repeat: repeat,
		})).To(Succeed())
	}

	It("gives the control first refusal, then resolves the exact focus, window, and application in order", func() {
		var calls []string
		consume := true
		child.event = func(_ *ui.EventContext, _ ui.Event) bool {
			calls = append(calls, "control")
			return consume
		}
		Expect(w.testFocusScope(root.ID()).Bind("F8", func() { Fail("shortcut reached the root scope") }, false)).To(Succeed())
		focus := w.testFocusScope(child.ID())
		Expect(focus.Register(shortcut.Command{
			ID: "focus", Shortcut: "F8",
			Enabled: func() bool { calls = append(calls, "enabled"); return true },
			Execute: func() { calls = append(calls, "focus") },
		}, false)).To(Succeed())
		Expect(w.commands.Bind("F8", func() { calls = append(calls, "window") }, false)).To(Succeed())
		Expect(w.appCommands.Bind("F8", func() { calls = append(calls, "app") }, false)).To(Succeed())

		press("F8", 0, false)
		Expect(calls).To(Equal([]string{"control"}))
		consume = false
		press("F8", 0, false)
		Expect(focus.Remove("focus")).To(BeTrue())
		press("F8", 0, false)
		Expect(w.commands.Unbind(shortcut.FromKey("F8", 0))).To(BeTrue())
		press("F8", 0, false)
		w.router.Blur()
		press("F8", 0, false)
		Expect(calls).To(Equal([]string{"control", "control", "enabled", "focus", "control", "window", "control", "app", "app"}))
	})

	DescribeTable("lets a disabled winning binding block lower scopes", func(inFocus bool) {
		winner := &w.commands
		if inFocus {
			winner = w.testFocusScope(child.ID())
			Expect(w.commands.Bind("F8", func() { Fail("disabled focus binding fell through to window") }, false)).To(Succeed())
		}
		Expect(w.appCommands.Bind("F8", func() { Fail("disabled binding fell through to application") }, false)).To(Succeed())
		checks := 0
		Expect(winner.Register(shortcut.Command{
			ID: "disabled", Shortcut: "F8",
			Enabled: func() bool { checks++; return false },
			Execute: func() { Fail("disabled binding executed") },
		}, false)).To(Succeed())
		press("F8", 0, false)
		Expect(checks).To(Equal(1))
	}, Entry("for a focused binding", true), Entry("for a window binding", false))

	It("suppresses a held Enter after search transfers focus to its parent", func() {
		state := widget.NewDropdownState()
		selections := 0
		menu := widget.NewDropdown("menu", []string{"One", "Two"}, state, widget.DefaultStyle(), func(int) { selections++ }, true)
		var err error
		w, err = newWindow(&fakePlatform{size: testViewport, focus: true}, menu)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(menu.ID())).To(Succeed())
		press("Enter", 0, false)
		search := menu.SearchInput().ID()
		Expect(w.router.Focus(search)).To(Succeed())
		Expect(w.testFocusScope(search).Bind("Enter", func() { Fail("search owns Enter") }, false)).To(Succeed())
		press("Enter", 0, false)
		Expect(w.router.Focused()).To(Equal(menu.ID()))
		Expect(state.Open()).To(BeFalse())
		press("Enter", sdl.KeymodMode, true)
		Expect(state.Open()).To(BeFalse())
		press("Enter", 0, true)
		Expect(selections).To(Equal(1))
		press("Enter", 0, false)
		Expect(state.Open()).To(BeTrue())
	})

	It("does not run commands between a hide and the next frame or while hidden", func() {
		calls := 0
		Expect(w.appCommands.Bind("F8", func() { calls++ }, false)).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true, CancelPointer: true})).To(Succeed())
		press("F8", 0, false)
		Expect(calls).To(BeZero())
		w.frameHidden = true
		press("F8", 0, false)
		Expect(calls).To(BeZero())
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true, Redraw: true})).To(Succeed())
		press("F8", 0, false)
		Expect(calls).To(Equal(1))
	})

	It("resolves printable commands after a non-editor declines the press", func() {
		calls := 0
		child.event = func(_ *ui.EventContext, _ ui.Event) bool {
			Expect(w.commands.Bind("A", func() { calls++ }, false)).To(Succeed())
			return false
		}
		press("A", 0, false)
		Expect(calls).To(Equal(1))
	})

	It("resolves the binding after a declining control changes it", func() {
		focus := w.testFocusScope(child.ID())
		Expect(focus.Bind("F8", func() { Fail("control replaced the binding") }, false)).To(Succeed())
		calls := 0
		child.event = func(_ *ui.EventContext, _ ui.Event) bool {
			Expect(focus.Bind("F8", func() { calls++ }, true)).To(Succeed())
			return false
		}
		press("F8", 0, false)
		Expect(calls).To(Equal(1))
	})

	DescribeTable("does not reuse a press after the declining control moves focus", func(originalEligible bool) {
		var calls []string
		child.event = func(ctx *ui.EventContext, _ ui.Event) bool {
			Expect(ctx.Focus(other.ID())).To(Succeed())
			w.eligible = func(id ui.ID) bool { return id != child.ID() || originalEligible }
			return false
		}
		Expect(w.testFocusScope(child.ID()).Bind("F8", func() { calls = append(calls, "original") }, false)).To(Succeed())
		Expect(w.testFocusScope(other.ID()).Bind("F8", func() { calls = append(calls, "new focus") }, false)).To(Succeed())
		Expect(w.appCommands.Bind("F8", func() { calls = append(calls, "app") }, false)).To(Succeed())
		press("F8", 0, false)
		press("F8", 0, false)
		Expect(calls).To(Equal([]string{"new focus"}))
	},
		Entry("when the original control stays eligible", true),
		Entry("when the original control becomes ineligible", false),
	)

	DescribeTable("rejects a stale key even if focus returns to its original ID", func(inHandler bool) {
		switchBack := func() {
			Expect(w.router.Focus(other.ID())).To(Succeed())
			Expect(w.router.Focus(child.ID())).To(Succeed())
		}
		child.event = func(_ *ui.EventContext, _ ui.Event) bool {
			if inHandler {
				switchBack()
			}
			return false
		}
		Expect(w.commands.Register(shortcut.Command{
			ID: "find", Shortcut: "F8",
			Enabled: func() bool {
				if !inHandler {
					switchBack()
				}
				return true
			},
			Execute: func() { Fail("focus was lost during dispatch") },
		}, false)).To(Succeed())
		press("F8", 0, false)
	}, Entry("during event handling", true), Entry("during Enabled", false))

	DescribeTable("does not execute or retry a winner invalidated by Enabled", func(mutation string) {
		winning := w.appCommands
		var next string
		checks := 0
		Expect(winning.Register(shortcut.Command{
			ID: "original", Shortcut: "F8",
			Enabled: func() bool {
				checks++
				switch mutation {
				case "focus":
					Expect(w.router.Focus(other.ID())).To(Succeed())
					Expect(w.testFocusScope(other.ID()).Bind("F8", func() { next = "other" }, false)).To(Succeed())
				case "eligibility":
					w.eligible = func(id ui.ID) bool { return id != child.ID() }
				case "close":
					Expect(w.Close()).To(Succeed())
				case "replace":
					Expect(winning.Bind("F8", func() { next = "replacement" }, true)).To(Succeed())
				case "shadow":
					Expect(w.commands.Bind("F8", func() { next = "window" }, false)).To(Succeed())
				case "new focus registry":
					Expect(w.testFocusScope(child.ID()).Bind("F8", func() { next = "focus" }, false)).To(Succeed())
				}
				return true
			},
			Execute: func() { Fail("stale binding executed") },
		}, false)).To(Succeed())

		press("F8", 0, false)
		Expect(checks).To(Equal(1))
		Expect(next).To(BeEmpty())
		switch mutation {
		case "focus", "replace", "shadow", "new focus registry":
			press("F8", 0, false)
			Expect(next).NotTo(BeEmpty())
		}
	},
		Entry("focus changes", "focus"),
		Entry("focus becomes ineligible", "eligibility"),
		Entry("the window closes", "close"),
		Entry("the registration is replaced", "replace"),
		Entry("the window adds a higher binding", "shadow"),
		Entry("the focus adds a higher binding in a new registry", "new focus registry"),
	)

	It("keeps printable presses with a text editor and suppresses bound activation repeats in either new scope", func() {
		child.intent = ui.TextInputIntent{Owner: child.ID(), Mode: ui.TextInputText}
		calls := 0
		child.event = func(_ *ui.EventContext, event ui.Event) bool {
			if event.Key == "Enter" || event.Key == "Escape" {
				calls++
			}
			return false
		}
		focus := w.testFocusScope(child.ID())
		Expect(focus.Bind("A", func() { Fail("focused binding stole a printable press") }, false)).To(Succeed())
		Expect(w.appCommands.Bind("B", func() { Fail("application binding stole a printable press") }, false)).To(Succeed())
		Expect(focus.Bind("Enter", func() { Fail("focused binding executed on repeat") }, false)).To(Succeed())
		Expect(w.appCommands.Bind("Escape", func() { Fail("application binding executed on repeat") }, false)).To(Succeed())
		press("A", 0, false)
		press("B", 0, false)
		press("Enter", 0, true)
		press("Escape", 0, true)
		Expect(calls).To(BeZero())
	})
})
