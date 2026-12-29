package window

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type testViewportSlot = viewport.Slot[ui.Rect]

type viewportProbe struct {
	*inputParent
	testViewportSlot
}

func newViewportProbe(id ui.ID, child ui.Element) *viewportProbe {
	return &viewportProbe{inputParent: &inputParent{
		testElement: &testElement{id: id, layout: child.Layout},
		children:    []ui.Element{child},
	}}
}

var _ = Describe("Viewport focus reveal", func() {
	It("carries the target after inner scrolling through existing placement before paint", func() {
		p := &fakePlatform{size: testViewport, focus: true}
		leaf := &testElement{id: "leaf"}
		inner := newViewportProbe("inner", leaf)
		spaced := ui.NewSpaced(inner, ui.Edges{Left: 2, Top: 3}, ui.Edges{Left: 4, Top: 5})
		grid := ui.NewGrid("grid", 2, 2, ui.GridCell{Element: spaced, Row: 1, Column: 1})
		outer := newViewportProbe("outer", grid)
		// The sibling precedes the containing subtree but is not an ancestor.
		sibling := newViewportProbe("sibling", &testElement{id: "sibling-leaf"})
		sibling.layout = func(*ui.LayoutContext, ui.Constraints) (ui.Size, error) {
			return ui.Size{Height: 10}, nil
		}
		root := ui.NewColumn("root", sibling, outer)
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())

		var calls []string
		viewport.Bind(&sibling.testViewportSlot, func(string, ui.Rect) ui.Rect {
			Fail("reveal reached a preceding sibling")
			return ui.Rect{}
		}, nil)
		viewport.Bind(&inner.testViewportSlot, func(id string, local ui.Rect) ui.Rect {
			calls = append(calls, "inner")
			Expect(id).To(Equal("leaf"))
			Expect(local).To(BeZero())
			return ui.Rect{X: 1, Y: 2, Width: 10, Height: 6}
		}, nil)
		viewport.Bind(&outer.testViewportSlot, func(id string, local ui.Rect) ui.Rect {
			calls = append(calls, "outer")
			Expect(id).To(Equal("grid"))
			Expect(local).To(Equal(ui.Rect{X: 57, Y: 35, Width: 10, Height: 6}))
			return local
		}, nil)
		outer.paint = func(*ui.PaintContext) { calls = append(calls, "paint") }
		outer.event = func(_ *ui.EventContext, event ui.Event) bool {
			if event.Type == ui.EventMouseWheel {
				calls = append(calls, "wheel")
				return true
			}
			return false
		}
		wheel := ui.Event{Type: ui.EventMouseWheel, Pointer: ui.Point{Y: 20}}

		Expect(w.applyFocusRequest(leaf.ID(), false)).To(Succeed())
		Expect(calls).To(BeEmpty())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(calls).To(Equal([]string{"inner", "outer", "paint"}))

		calls = nil
		Expect(w.route(wheel)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(calls).To(Equal([]string{"wheel", "paint"}))

		calls = nil
		Expect(w.applyFocusRequest("", true)).To(Succeed())
		Expect(w.applyFocusRequest(leaf.ID(), false)).To(Succeed())
		Expect(w.route(wheel)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(calls).To(Equal([]string{"inner", "outer", "wheel", "paint"}))
	})

	DescribeTable("skips a focus target that becomes ineligible before layout",
		func(makeIneligible func(*viewportProbe)) {
			p := &fakePlatform{size: testViewport, focus: true}
			leaf := &testElement{id: "leaf"}
			root := newViewportProbe("root", leaf)
			viewport.Bind(&root.testViewportSlot, func(string, ui.Rect) ui.Rect {
				Fail("reveal reached an ineligible branch")
				return ui.Rect{}
			}, nil)
			w, err := newWindow(p, root)
			Expect(err).NotTo(HaveOccurred())
			Expect(w.applyFocusRequest(leaf.ID(), false)).To(Succeed())
			makeIneligible(root)
			Expect(w.draw(p.size)).To(BeTrue())
			Expect(w.router.Focused()).To(BeEmpty())
		},
		Entry("hidden", func(root *viewportProbe) { root.hidden = true }),
		Entry("disabled", func(root *viewportProbe) { root.state.Disabled = true }),
	)
})

var _ = Describe("Viewport keyboard fallback", func() {
	var w *window
	var p *fakePlatform
	var leaf *testElement
	var calls []string
	var innerMoves, outerMoves bool

	BeforeEach(func() {
		p = &fakePlatform{size: testViewport, focus: true}
		calls = nil
		innerMoves, outerMoves = true, true
		leaf = &testElement{id: "leaf", event: func(*ui.EventContext, ui.Event) bool {
			calls = append(calls, "leaf")
			return false
		}}
		inner := newViewportProbe("inner", leaf)
		spaced := ui.NewSpaced(inner, ui.Edges{}, ui.Edges{})
		outer := newViewportProbe("outer", spaced)
		viewport.Bind(&inner.testViewportSlot, nil, func(string) bool {
			calls = append(calls, "inner")
			return innerMoves
		})
		viewport.Bind(&outer.testViewportSlot, nil, func(string) bool {
			calls = append(calls, "outer")
			return outerMoves
		})
		var err error
		w, err = newWindow(p, outer)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.applyFocusRequest(leaf.ID(), false)).To(Succeed())
	})

	press := func(result sdl3.EventResult) {
		Expect(w.routeNative(result)).To(Succeed())
	}
	arrow := sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "ArrowDown"}}

	It("tries the nearest ancestor first, then outer ancestors and the window shortcut at their limits", func() {
		Expect(w.commands.Bind("ArrowDown", func() { calls = append(calls, "command") }, false)).To(Succeed())
		press(arrow)
		innerMoves = false
		press(arrow)
		outerMoves = false
		press(arrow)
		Expect(calls).To(Equal([]string{"leaf", "inner", "leaf", "inner", "outer", "leaf", "inner", "outer", "command"}))
	})

	It("preserves focused commands and does not offer a focused viewport its own key again", func() {
		Expect(w.testFocusScope(leaf.ID()).Bind("ArrowDown", func() { calls = append(calls, "focused command") }, false)).To(Succeed())
		press(arrow)
		Expect(w.applyFocusRequest("inner", false)).To(Succeed())
		press(arrow)
		Expect(calls).To(Equal([]string{"leaf", "focused command", "outer"}))
	})

	It("honors handled keys, focus changes, and active preedit", func() {
		leaf.event = func(*ui.EventContext, ui.Event) bool { return true }
		press(arrow)
		leaf.event = func(*ui.EventContext, ui.Event) bool {
			Expect(w.router.Focus("outer")).To(Succeed())
			Expect(w.router.Focus(leaf.ID())).To(Succeed())
			return false
		}
		press(arrow)
		leaf.event = nil
		leaf.intent = ui.TextInputIntent{Mode: ui.TextInputText, Owner: leaf.ID()}
		press(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "候補"}})
		Expect(w.preeditOwner).To(Equal(leaf.ID()))
		press(arrow)
		Expect(calls).To(BeEmpty())
	})

	It("rejects modified or unrelated keys, key-up, unfocused events, and explicit nonfocus targets", func() {
		for _, mods := range []sdl.Keymod{sdl.KeymodShift, sdl.KeymodCtrl, sdl.KeymodAlt, sdl.KeymodGui, sdl.KeymodMode} {
			withMod := arrow
			withMod.Modifiers = mods
			press(withMod)
		}
		press(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Escape"}})
		press(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyUp, Key: "ArrowDown"}})
		press(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Home", Target: "inner"}})
		suppressed := arrow
		suppressed.SuppressKeyboard = true
		press(suppressed)
		Expect(calls).To(HaveLen(7))
		Expect(calls).To(HaveEach("leaf"))
	})

	It("allows repeated navigation and lock-state modifiers", func() {
		for _, key := range []ui.Key{"ArrowUp", "ArrowLeft", "ArrowRight", "PageUp", "PageDown", "Home", "End"} {
			press(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: key}, Repeat: true, Modifiers: sdl.KeymodCaps | sdl.KeymodNum})
		}
		Expect(calls).To(HaveLen(14))
		Expect(calls[1]).To(Equal("inner"))
	})
})
