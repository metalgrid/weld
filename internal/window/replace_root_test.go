package window

import (
	"runtime"
	"strconv"
	"testing/fstest"
	"weak"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type replaceRootPlatform struct {
	fakePlatform
	intentChanges []ui.TextInputIntent
}

func (p *replaceRootPlatform) SetTextInput(intent ui.TextInputIntent) error {
	previous := p.intent
	err := p.fakePlatform.SetTextInput(intent)
	if p.intent != previous {
		p.intentChanges = append(p.intentChanges, p.intent)
	}
	return err
}

var _ = Describe("Window root replacement", func() {
	const composing = "候補"
	style := widget.DefaultStyle()
	point := ui.Point{X: 8, Y: 8}
	open := func(root ui.Element) (*window, *replaceRootPlatform) {
		p := &replaceRootPlatform{size: testViewport, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		return w, p
	}
	route := func(w *window, event ui.Event) {
		Expect(w.routeNative(sdl3.EventResult{Event: event})).To(Succeed())
	}
	compose := func(w *window, p *replaceRootPlatform, id ui.ID) {
		Expect(w.router.Focus(id)).To(Succeed())
		route(w, ui.Event{Type: ui.EventTextEditing, Text: composing})
		Expect(p.intent).To(Equal(ui.TextInputIntent{Owner: id, Mode: ui.TextInputText}))
	}
	preeditPaint := And(HaveField("Type", ui.PaintText), HaveField("Text", composing))

	DescribeTable("rejects an invalid tree without disturbing the live tree", func(invalid ui.Element, diagnostic string) {
		text := widget.NewTextState()
		editor := widget.NewInputBox("editor", text, style, nil)
		clicks := 0
		button := widget.NewButton("button", "Button", style, func() { clicks++ })
		root := ui.NewColumn("root", button, editor)
		w, p := open(root)
		route(w, ui.Event{Type: ui.EventPointerDown, Pointer: point})
		Expect(button.StateMetadata().Active).To(BeTrue())
		compose(w, p, editor.ID())

		Expect(w.replaceRoot(invalid)).To(MatchError(ContainSubstring(diagnostic)))
		Expect(w.root).To(BeIdenticalTo(root))
		Expect(w.router.Focused()).To(Equal(editor.ID()))
		Expect(w.router.Focus("candidate")).To(MatchError(ContainSubstring("unknown element ID")))
		Expect(editor.StateMetadata().Focus).To(BeTrue())
		Expect(button.StateMetadata().Active).To(BeTrue())
		Expect(p.intent).To(Equal(ui.TextInputIntent{Owner: editor.ID(), Mode: ui.TextInputText}))
		Expect(p.intentChanges).To(Equal([]ui.TextInputIntent{p.intent}), "rejection must not interrupt native composition")
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).To(ContainElement(preeditPaint))

		route(w, ui.Event{Type: ui.EventPointerUp, Pointer: point})
		Expect(clicks).To(Equal(1), "the press that preceded the failed swap still owns its release")
		route(w, ui.Event{Type: ui.EventTextInput, Text: "committed"})
		Expect(text.Text()).To(Equal("committed"))
	},
		Entry("duplicate IDs in a hidden branch", ui.NewColumn("candidate", &testElement{id: "duplicate"},
			&inputParent{testElement: &testElement{id: "hidden"}, hidden: true, children: []ui.Element{&testElement{id: "duplicate"}}}),
			`duplicate element ID "duplicate"`),
		Entry("an empty root ID", &testElement{}, "element ID must not be empty"),
		Entry("an empty child ID", ui.NewColumn("candidate", &testElement{}), "element ID must not be empty"),
		Entry("a nil root", nil, "nil element"),
		Entry("a typed nil root", (*testElement)(nil), "nil element"),
		Entry("a nil child", ui.NewColumn("candidate", nil), "nil element"),
		Entry("a typed nil child", ui.NewColumn("candidate", (*testElement)(nil)), "nil element"),
		Entry("an ancestor cycle", func() ui.Element {
			cycle := &inputParent{testElement: &testElement{id: "candidate"}}
			cycle.children = []ui.Element{ui.NewColumn("inner", cycle)}
			return cycle
		}(), "cycle or reused ID"),
		Entry("excessive depth", func() ui.Element {
			var child ui.Element = &testElement{id: "leaf"}
			for i := range maxInputDepth {
				child = ui.NewColumn(ui.ID(strconv.Itoa(i)), child)
			}
			return ui.NewColumn("candidate", child)
		}(), "maximum depth"),
	)

	It("keeps focus and composition on the same editor pointer and tabs in the new order", func() {
		text := widget.NewTextState()
		editor := widget.NewInputBox("editor", text, style, nil)
		first := widget.NewButton("first", "First", style, nil)
		last := widget.NewButton("last", "Last", style, nil)
		w, p := open(ui.NewColumn("root", editor, first, last))
		compose(w, p, editor.ID())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).To(ContainElement(preeditPaint))

		Expect(w.replaceRoot(ui.NewColumn("root", first, editor, last))).To(Succeed())
		Expect(w.router.Focused()).To(Equal(editor.ID()))
		Expect(editor.StateMetadata().Focus).To(BeTrue())
		Expect(p.intent).To(Equal(ui.TextInputIntent{Owner: editor.ID(), Mode: ui.TextInputText}))
		Expect(p.intentChanges).To(Equal([]ui.TextInputIntent{p.intent}), "native composition must not be stopped and restarted")
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).To(ContainElement(preeditPaint))
		route(w, ui.Event{Type: ui.EventTextInput, Text: "committed"})
		Expect(text.Text()).To(Equal("committed"))

		route(w, ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
		Expect(w.router.Focused()).To(Equal(last.ID()))
		route(w, ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
		Expect(w.router.Focused()).To(Equal(first.ID()))
	})

	DescribeTable("clears old focus and native IME ownership", func(reuseID bool) {
		oldText := widget.NewTextState()
		old := widget.NewInputBox("editor", oldText, style, nil)
		w, p := open(ui.NewColumn("root", old))
		compose(w, p, old.ID())
		id := ui.ID("another-editor")
		if reuseID {
			id = old.ID()
		}
		newText := widget.NewTextState()
		next := widget.NewInputBox(id, newText, style, nil)

		Expect(w.replaceRoot(ui.NewColumn("root", next))).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(old.StateMetadata().Focus).To(BeFalse())
		Expect(next.StateMetadata().Focus).To(BeFalse())
		Expect(p.intent).To(BeZero())
		route(w, ui.Event{Type: ui.EventTextInput, Text: "stale commit"})
		Expect(oldText.Text()).To(BeEmpty())
		Expect(newText.Text()).To(BeEmpty())
		if !reuseID {
			Expect(w.router.Focus(old.ID())).To(MatchError(ContainSubstring("unknown element ID")))
		}
		route(w, ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
		Expect(w.router.Focused()).To(Equal(next.ID()))
		Expect(p.intent.Owner).To(Equal(next.ID()))
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).NotTo(ContainElement(preeditPaint))
		route(w, ui.Event{Type: ui.EventTextInput, Text: "fresh commit"})
		Expect(newText.Text()).To(Equal("fresh commit"))
		Expect(oldText.Text()).To(BeEmpty())
	}, Entry("after removal", false), Entry("when a different pointer reuses the ID", true))

	DescribeTable("cancels the old pointer press on a successful swap", func(nextID ui.ID, retain bool) {
		clicks := 0
		click := func() { clicks++ }
		old := widget.NewButton("button", "Old", style, click)
		next := old
		if !retain {
			next = widget.NewButton(nextID, "New", style, click)
		}
		w, _ := open(ui.NewColumn("root", old))
		down := ui.Event{Type: ui.EventPointerDown, Pointer: point}
		up := ui.Event{Type: ui.EventPointerUp, Pointer: point}
		route(w, down)
		Expect(old.StateMetadata().Active).To(BeTrue())

		Expect(w.replaceRoot(ui.NewColumn("root", next))).To(Succeed())
		Expect(old.StateMetadata().Active).To(BeFalse())
		route(w, up)
		Expect(clicks).To(BeZero())
		route(w, down)
		Expect(next.StateMetadata().Active).To(BeTrue())
		route(w, up)
		Expect(clicks).To(Equal(1))
	},
		Entry("with the same button pointer", ui.ID("button"), true),
		Entry("with a different button under the same ID", ui.ID("button"), false),
		Entry("with the pressed button removed", ui.ID("another-button"), false),
	)

	DescribeTable("does not keep focus when the same editor moves into an ineligible branch", func(hide bool) {
		text := widget.NewTextState()
		editor := widget.NewInputBox("editor", text, style, nil)
		w, p := open(ui.NewColumn("root", editor))
		compose(w, p, editor.ID())

		branch := &inputParent{
			testElement: &testElement{id: "branch"}, children: []ui.Element{editor},
			hidden: hide, state: ui.StateMetadata{Disabled: !hide},
		}
		visible := widget.NewButton("visible", "Visible", style, nil)
		Expect(w.replaceRoot(ui.NewColumn("root", branch, visible))).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(editor.StateMetadata().Focus).To(BeFalse())
		Expect(editor.StateMetadata().Disabled).To(BeFalse(), "inherited suppression must not change authored metadata")
		Expect(p.intent).To(BeZero())
		Expect(w.router.Focus(editor.ID())).To(MatchError(ContainSubstring("ineligible")))
		route(w, ui.Event{Type: ui.EventTextInput, Target: editor.ID(), Text: "blocked"})
		Expect(text.Text()).To(BeEmpty())
		route(w, ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
		Expect(w.router.Focused()).To(Equal(visible.ID()))

		branch.hidden, branch.state.Disabled = false, false
		route(w, ui.Event{Type: ui.EventTextInput, Text: "not focused"})
		Expect(text.Text()).To(BeEmpty())
		Expect(w.router.Focused()).To(Equal(visible.ID()))
		route(w, ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
		Expect(w.router.Focused()).To(Equal(editor.ID()))
	}, Entry("hidden by its parent", true), Entry("disabled by its parent", false))

	It("keeps explicit themes on instances rather than routing IDs", func() {
		kept := widget.NewLabel("kept", "Kept", style)
		old := widget.NewLabel("title", "Old", style)
		fresh := widget.NewLabel("title", "New", style)
		fs := fstest.MapFS{"base": {Data: []byte("label { color: #123456; }")}, "light": {}, "dark": {Data: []byte("label { color: #abcdef; }")}}
		theme, err := widget.LoadThemeFS(fs, "base", "light", "dark", kept, old)
		Expect(err).NotTo(HaveOccurred())
		w, p := open(ui.NewRow("row", old, kept))
		Expect(w.replaceRoot(ui.NewColumn("col", kept, fresh))).To(Succeed())
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(theme.HostStyle(fresh)).Error().To(HaveOccurred())
		Expect(p.commands).To(ContainElement(And(HaveField("Text", "Kept"), HaveField("Color", ui.Color{R: 0xab, G: 0xcd, B: 0xef, A: 255}))))
		Expect(p.commands).To(ContainElement(And(HaveField("Text", "New"), HaveField("Color", style.TextColor))))
		Expect(w.replaceRoot(ui.NewColumn("col", old, kept))).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).To(ContainElement(And(HaveField("Text", "Old"), HaveField("Color", ui.Color{R: 0xab, G: 0xcd, B: 0xef, A: 255}))))
	})

	It("does not keep a removed interacting control alive", func() {
		w, removed := func() (*window, weak.Pointer[widget.InputBox]) {
			control := widget.NewInputBox("editor", widget.NewTextState(), style, nil)
			w, p := open(ui.NewColumn("root", control))
			Expect(w.testFocusScope(control.ID()).Bind("F2", func() { runtime.KeepAlive(control) }, false)).To(Succeed())
			route(w, ui.Event{Type: ui.EventPointerDown, Pointer: point})
			Expect(control.StateMetadata().Active).To(BeTrue())
			compose(w, p, control.ID())
			return w, weak.Make(control)
		}()
		runtime.GC()
		Expect(removed.Value() != nil).To(BeTrue(), "the installed tree keeps the control alive")
		Expect(w.replaceRoot(&testElement{id: "replacement"})).To(Succeed())

		// Check reachability with the window still alive, without retaining the
		// control through a matcher or waiting indefinitely for collection.
		collected := false
		for range 10 {
			runtime.GC()
			if removed.Value() == nil {
				collected = true
				break
			}
		}
		runtime.KeepAlive(w)
		Expect(collected).To(BeTrue(), "the live window still retains the removed control")
	})
})
