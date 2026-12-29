package widget

import (
	"errors"
	"strings"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/ime"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Text area input", func() {
	var state *DocumentState
	var area *TextArea
	var changes []string
	var context *ui.EventContext

	ginkgo.BeforeEach(func() {
		state = new(DocumentState)
		changes = nil
		area = NewTextArea("area", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		area.SetStateMetadata(ui.StateMetadata{Focus: true})
		context = new(ui.EventContext)
	})

	send := func(event ui.Event) bool {
		event.Target = area.ID()
		return area.HandleEvent(context, event)
	}
	key := func(key ui.Key, keys editor.Modifiers) bool {
		editor.SetKeys(context, keys)
		return send(ui.Event{Type: ui.EventKeyDown, Key: key})
	}
	selection := func(wantAnchor, wantActive int) {
		anchor, active := state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{wantAnchor, wantActive}))
	}

	ginkgo.It("edits whole graphemes and records newline, undo and redo once each", func() {
		plain := editor.Modifiers{}
		ctrl := editor.Modifiers{Ctrl: true}
		state.SetText("a👩🏽‍💻\nb")
		Expect(state.SetSelection(1, 1)).To(Succeed())
		Expect(key("Delete", plain)).To(BeTrue())
		Expect(key("Enter", plain)).To(BeTrue())
		selection(2, 2)
		Expect(key("Backspace", plain)).To(BeTrue())
		Expect(key("z", ctrl)).To(BeTrue())
		Expect(key("Z", editor.Modifiers{Ctrl: true, Shift: true})).To(BeTrue())
		Expect(key("z", ctrl)).To(BeTrue())
		Expect(key("Y", ctrl)).To(BeTrue())
		Expect(key("y", ctrl)).To(BeTrue()) // Empty redo stack.
		Expect(state.Text()).To(Equal("a\nb"))
		Expect(changes).To(Equal([]string{"a\nb", "a\n\nb", "a\nb", "a\n\nb", "a\nb", "a\n\nb", "a\nb"}))
	})

	ginkgo.It("commits the edit and history before the change callback reenters input", func() {
		state.SetText("a")
		Expect(state.SetSelection(1, 1)).To(Succeed())
		area = NewTextArea("area", state, DefaultStyle(), func(text string) {
			changes = append(changes, text)
			if len(changes) == 1 {
				Expect(state.CanUndo()).To(BeTrue())
				selection(2, 2)
				Expect(send(ui.Event{Type: ui.EventTextInput, Text: "b"})).To(BeTrue())
			}
		})
		area.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(key("Enter", editor.Modifiers{})).To(BeTrue())
		Expect(state.Text()).To(Equal("a\nb"))
		selection(3, 3)
		Expect(changes).To(Equal([]string{"a\n", "a\nb"}))
	})

	ginkgo.It("extends by grapheme and document edge without claiming Tab or other shortcuts", func() {
		state.SetText("a\ne\u0301")
		Expect(key("Home", editor.Modifiers{Ctrl: true})).To(BeTrue())
		selection(0, 0)
		Expect(key("End", editor.Modifiers{Ctrl: true, Shift: true})).To(BeTrue())
		selection(0, len(state.Text()))
		Expect(key("ArrowRight", editor.Modifiers{})).To(BeTrue())
		selection(len(state.Text()), len(state.Text()))
		Expect(key("ArrowLeft", editor.Modifiers{Shift: true})).To(BeTrue())
		selection(len(state.Text()), len("a\n"))
		Expect(key("A", editor.Modifiers{Ctrl: true})).To(BeTrue())
		selection(0, len(state.Text()))
		Expect(key("Tab", editor.Modifiers{})).To(BeFalse())
		Expect(key("Tab", editor.Modifiers{Shift: true})).To(BeFalse())
		Expect(key("z", editor.Modifiers{Ctrl: true, Other: true})).To(BeFalse())
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("keeps preedit out of history and cancels it through the router on Escape", func() {
		state.SetText("abc")
		Expect(state.SetSelection(2, 1)).To(Succeed())
		var router ui.Router
		Expect(router.Register(area)).To(Succeed())
		Expect(router.Focus(area.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "候補", EditStart: 1, EditLength: -1})).To(BeTrue())
		Expect(area.preedit).To(Equal(preedit{text: "候補", start: 1, length: -1}))
		for _, k := range []ui.Key{"Backspace", "Delete", "Enter", "ArrowDown", "Home", "PageUp"} {
			Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: k})).To(BeTrue())
		}
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Escape"})).To(BeTrue())
		Expect(ime.Canceled(&router, string(area.ID()))).To(BeTrue())
		Expect(area.preedit).To(BeZero())
		Expect(state.CanUndo()).To(BeFalse())
		selection(2, 1)
		Expect(changes).To(BeEmpty())

		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "仮"})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "確\r\n定\t"})).To(BeTrue())
		Expect(area.preedit).To(BeZero())
		Expect(changes).To(Equal([]string{"a確\n定\tc"}))
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Text()).To(Equal("abc"))

		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "仮"})).To(BeTrue())
		router.Blur()
		Expect(area.preedit).To(BeZero())
		Expect(send(ui.Event{Type: ui.EventTextInput, Text: "stale"})).To(BeFalse())
		Expect(changes).To(Equal([]string{"a確\n定\tc", "abc"}))
	})

	ginkgo.It("captures a drag and releases it when composition starts", func() {
		state.SetText("abcd\nefgh")
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 21, Top: 7}
		area = NewTextArea("area", state, style, nil)
		measure := func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: float32(len(text)) * 10, Height: 16}, nil
		}
		Expect(area.Layout(&ui.LayoutContext{Measure: measure}, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})).Error().NotTo(HaveOccurred())
		var router ui.Router
		Expect(router.Register(area)).To(Succeed())
		Expect(router.Register(NewButton("other", "Other", style, nil))).To(Succeed())
		point := ui.Point{X: style.Margin.Left + style.Padding + 10, Y: style.Margin.Top + style.Padding + 1}
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: area.ID(), Pointer: point})).To(BeTrue())
		point.X += 20
		Expect(router.Route(ui.Event{Type: ui.EventPointerMove, Target: "other", Pointer: point})).To(BeTrue())
		selection(1, 3)
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorText))
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "候"})).To(BeTrue())
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: "other", Pointer: point})).To(BeFalse())
		selection(1, 3)
	})

	ginkgo.Describe("clipboard", func() {
		var clipboard *clipboardFake
		var keys editor.Modifiers
		ginkgo.BeforeEach(func() {
			state.SetText("ab\ncd")
			Expect(state.SetSelection(4, 1)).To(Succeed())
			clipboard = &clipboardFake{text: "\nA\r\nB\rC\u0085D\u2028E\u2029\tF\x01\x7f"}
			keys = editor.Modifiers{Ctrl: true, Clipboard: clipboard, Current: func(owner string) bool { return owner == string(area.ID()) }}
		})

		ginkgo.It("copies and cuts reversed multiline selection and retains all pasted lines", func() {
			Expect(key("c", keys)).To(BeTrue())
			Expect(changes).To(BeEmpty())
			Expect(key("X", keys)).To(BeTrue())
			Expect(clipboard.writes).To(Equal([]string{"b\nc", "b\nc"}))
			Expect(key("V", keys)).To(BeTrue())
			Expect(changes).To(Equal([]string{"ad", "a\nA\nB\nC\nD\nE\n\tFd"}))
		})

		ginkgo.It("refuses invalid payloads, repeat shortcuts, and failed cut writes", func() {
			keys.Repeat = true
			Expect(key("v", keys)).To(BeTrue())
			Expect(clipboard.reads).To(BeZero())
			keys.Repeat = false
			clipboard.writeErr = errors.New("write failed")
			Expect(key("x", keys)).To(BeTrue())
			for _, bad := range []string{"", "\xff", "\x00", "\x01", strings.Repeat("a", editor.ClipboardLimit+1)} {
				clipboard.text = bad
				Expect(key("v", keys)).To(BeTrue())
			}
			Expect(state.Text()).To(Equal("ab\ncd"))
			selection(4, 1)
			Expect(changes).To(BeEmpty())
			Expect(state.CanUndo()).To(BeFalse())
		})

		ginkgo.It("consumes clipboard chords without I/O during preedit or for a stale owner", func() {
			Expect(send(ui.Event{Type: ui.EventTextEditing, Text: "候"})).To(BeTrue())
			Expect(key("v", keys)).To(BeTrue())
			Expect(key("x", keys)).To(BeTrue())
			Expect(area.preedit.text).To(Equal("候"))
			Expect(send(ui.Event{Type: ui.EventTextEditing})).To(BeTrue())
			keys.Current = func(string) bool { return false }
			Expect(key("v", keys)).To(BeTrue())
			Expect(key("x", keys)).To(BeTrue())
			Expect(clipboard.reads).To(BeZero())
			Expect(clipboard.writes).To(BeEmpty())
			Expect(changes).To(BeEmpty())
		})

		ginkgo.It("discards paste when the owner becomes stale during the read", func() {
			current := true
			keys.Current = func(string) bool { return current }
			clipboard.reading = func() { current = false }
			Expect(key("v", keys)).To(BeTrue())
			Expect(clipboard.reads).To(Equal(1))
			selection(4, 1)
			Expect(changes).To(BeEmpty())
		})

		ginkgo.It("discards cut when an ownership callback changes the selection away and back", func() {
			checks := 0
			keys.Current = func(string) bool {
				checks++
				if checks == 2 {
					Expect(state.SetSelection(1, 1)).To(Succeed())
					Expect(state.SetSelection(4, 1)).To(Succeed())
				}
				return true
			}
			Expect(key("x", keys)).To(BeTrue())
			Expect(clipboard.writes).To(Equal([]string{"b\nc"}))
			Expect(state.Text()).To(Equal("ab\ncd"))
			selection(4, 1)
			Expect(changes).To(BeEmpty())
		})

		ginkgo.It("discards paste when its clipboard callback blurs and refocuses the editor", func() {
			clipboard.reading = func() {
				area.SetStateMetadata(ui.StateMetadata{})
				area.SetStateMetadata(ui.StateMetadata{Focus: true})
			}
			Expect(key("v", keys)).To(BeTrue())
			Expect(clipboard.reads).To(Equal(1))
			Expect(changes).To(BeEmpty())
		})
	})
})
