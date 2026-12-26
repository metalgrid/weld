package widget

import (
	"errors"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type clipboardFake struct {
	text              string
	reads             int
	writes            []string
	readErr, writeErr error
	reading, writing  func()
}

func (c *clipboardFake) ReadClipboard() (string, error) {
	c.reads++
	if c.reading != nil {
		c.reading()
	}
	return c.text, c.readErr
}

func (c *clipboardFake) WriteClipboard(text string) error {
	c.writes = append(c.writes, text)
	if c.writing != nil {
		c.writing()
	}
	return c.writeErr
}

var _ = ginkgo.Describe("Editor clipboard shortcuts", func() {
	var state *TextState
	var box *InputBox
	var clipboard *clipboardFake
	var keys editor.Modifiers
	var context *ui.EventContext
	var changes []string

	send := func(target ui.Element, key ui.Key) bool {
		editor.SetKeys(context, keys)
		return target.HandleEvent(context, ui.Event{Type: ui.EventKeyDown, Target: target.ID(), Key: key})
	}

	ginkgo.BeforeEach(func() {
		changes = nil
		state = NewTextState()
		state.SetText("a👩🏽‍💻b")
		Expect(state.SetSelection(len(state.Text())-1, 1)).To(Succeed())
		box = NewInputBox("field", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		clipboard = &clipboardFake{text: "é\r\nignore"}
		keys = editor.Modifiers{Ctrl: true, Clipboard: clipboard, Current: func(owner string) bool { return owner == "field" }}
		context = &ui.EventContext{}
	})

	ginkgo.It("copies and cuts a reversed grapheme selection and pastes only the first line", func() {
		Expect(send(box, "C")).To(BeTrue())
		Expect(clipboard.writes).To(Equal([]string{"👩🏽‍💻"}))
		Expect(state.Text()).To(Equal("a👩🏽‍💻b"))
		Expect(changes).To(BeEmpty())
		Expect(send(box, "x")).To(BeTrue())
		Expect(clipboard.writes).To(Equal([]string{"👩🏽‍💻", "👩🏽‍💻"}))
		Expect(state.Text()).To(Equal("ab"))
		Expect(send(box, "V")).To(BeTrue())
		Expect(clipboard.reads).To(Equal(1))
		Expect(state.Text()).To(Equal("aéb"))
		Expect(changes).To(Equal([]string{"ab", "aéb"}))
	})

	ginkgo.It("does not notify when valid pasted text matches the selected bytes", func() {
		clipboard.text = "👩🏽‍💻"
		Expect(send(box, "v")).To(BeTrue())
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(len(state.Text()) - 1))
		Expect(active).To(Equal(anchor))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("does not claim non-plain shortcuts", func() {
		for _, modifiers := range []editor.Modifiers{
			{Clipboard: clipboard, Current: keys.Current},
			{Ctrl: true, Shift: true, Clipboard: clipboard, Current: keys.Current},
			{Ctrl: true, Other: true, Clipboard: clipboard, Current: keys.Current},
		} {
			keys = modifiers
			for _, key := range []ui.Key{"c", "X", "v"} {
				Expect(send(box, key)).To(BeFalse())
			}
		}
		Expect(clipboard.reads).To(BeZero())
		Expect(clipboard.writes).To(BeEmpty())
	})

	ginkgo.It("consumes repeats, absent capabilities, and unfocused or disabled shortcuts without I/O", func() {
		attempt := func() {
			for _, key := range []ui.Key{"c", "x", "v"} {
				Expect(send(box, key)).To(BeTrue())
			}
		}
		original := keys
		keys.Repeat = true
		attempt()
		keys = original
		keys.Clipboard = nil
		attempt()
		keys = original
		keys.Current = nil
		attempt()
		keys.Current = func(string) bool { return false }
		attempt()
		keys = original
		box.SetStateMetadata(ui.StateMetadata{})
		attempt()
		box.SetStateMetadata(ui.StateMetadata{Focus: true, Disabled: true})
		attempt()
		Expect(clipboard.reads).To(BeZero())
		Expect(clipboard.writes).To(BeEmpty())
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("does not touch the clipboard during composition", func() {
		Expect(box.HandleEvent(context, ui.Event{Type: ui.EventTextEditing, Target: box.ID(), Text: "候"})).To(BeTrue())
		for _, key := range []ui.Key{"c", "x", "v"} {
			Expect(send(box, key)).To(BeTrue())
		}
		Expect(box.preedit.text).To(Equal("候"))
		Expect(clipboard.reads).To(BeZero())
		Expect(clipboard.writes).To(BeEmpty())
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("allows pasting into passwords without exporting them", func() {
		password := NewPasswordBox("field", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		password.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(send(password, "C")).To(BeTrue())
		Expect(send(password, "X")).To(BeTrue())
		Expect(clipboard.writes).To(BeEmpty())
		Expect(send(password, "v")).To(BeTrue())
		Expect(state.Text()).To(Equal("aéb"))
		Expect(changes).To(Equal([]string{"aéb"}))
	})

	ginkgo.It("consumes empty ranges, invalid exports and pastes, and failed I/O without changes", func() {
		Expect(state.SetSelection(1, 1)).To(Succeed())
		Expect(send(box, "c")).To(BeTrue())
		Expect(send(box, "x")).To(BeTrue())
		state.SetText("a\xffb")
		Expect(state.SetSelection(2, 1)).To(Succeed())
		Expect(send(box, "c")).To(BeTrue())
		Expect(send(box, "x")).To(BeTrue())
		Expect(clipboard.writes).To(BeEmpty())
		state.SetText("abc")
		Expect(state.SetSelection(2, 1)).To(Succeed())
		clipboard.writeErr = errors.New("write failed")
		Expect(send(box, "x")).To(BeTrue())
		clipboard.readErr = errors.New("read failed")
		Expect(send(box, "v")).To(BeTrue())
		clipboard.readErr = nil
		for _, text := range []string{"", "\nnext line", "\xff"} {
			clipboard.text = text
			Expect(send(box, "v")).To(BeTrue())
		}
		Expect(state.Text()).To(Equal("abc"))
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(2))
		Expect(active).To(Equal(1))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.DescribeTable("refuses stale edits after native clipboard callbacks", func(key ui.Key, during func(*InputBox, *ui.EventContext), wantText string) {
		callback := func() { during(box, context) }
		clipboard.reading, clipboard.writing = callback, callback
		Expect(send(box, key)).To(BeTrue())
		Expect(state.Text()).To(Equal(wantText))
		Expect(clipboard.reads + len(clipboard.writes)).To(Equal(1))
		Expect(changes).To(BeEmpty())
	},
		ginkgo.Entry("text change during cut", ui.Key("x"), func(b *InputBox, _ *ui.EventContext) { b.state.SetText("changed") }, "changed"),
		ginkgo.Entry("state replacement during paste", ui.Key("v"), func(b *InputBox, _ *ui.EventContext) {
			replacement := *b.state
			b.state = &replacement
		}, "a👩🏽‍💻b"),
		ginkgo.Entry("anchor changes away and back during paste", ui.Key("v"), func(b *InputBox, _ *ui.EventContext) {
			anchor, active := b.state.Selection()
			Expect(b.state.SetSelection(active, active)).To(Succeed())
			Expect(b.state.SetSelection(anchor, active)).To(Succeed())
		}, "a👩🏽‍💻b"),
		ginkgo.Entry("blur and refocus during cut", ui.Key("x"), func(b *InputBox, _ *ui.EventContext) {
			b.SetStateMetadata(ui.StateMetadata{})
			b.SetStateMetadata(ui.StateMetadata{Focus: true})
		}, "a👩🏽‍💻b"),
		ginkgo.Entry("disable during paste", ui.Key("v"), func(b *InputBox, _ *ui.EventContext) {
			b.SetStateMetadata(ui.StateMetadata{Focus: true, Disabled: true})
		}, "a👩🏽‍💻b"),
		ginkgo.Entry("composition starts during cut", ui.Key("x"), func(b *InputBox, ctx *ui.EventContext) {
			Expect(b.HandleEvent(ctx, ui.Event{Type: ui.EventTextEditing, Target: b.ID(), Text: "候"})).To(BeTrue())
		}, "a👩🏽‍💻b"),
	)

	ginkgo.It("checks ownership on both sides of clipboard I/O and revalidates after checking it", func() {
		var owners []string
		keys.Current = func(owner string) bool {
			owners = append(owners, owner)
			if len(owners) == 2 {
				Expect(state.SetSelection(0, 0)).To(Succeed())
			}
			return true
		}
		Expect(send(box, "x")).To(BeTrue())
		Expect(owners).To(Equal([]string{"field", "field"}))
		Expect(clipboard.writes).To(Equal([]string{"👩🏽‍💻"}))
		Expect(state.Text()).To(Equal("a👩🏽‍💻b"))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("does not paste when clipboard I/O invalidates ownership without changing the local text", func() {
		current := true
		keys.Current = func(string) bool { return current }
		clipboard.reading = func() { current = false }
		Expect(send(box, "v")).To(BeTrue())
		Expect(clipboard.reads).To(Equal(1))
		Expect(state.Text()).To(Equal("a👩🏽‍💻b"))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.DescribeTable("edits dropdown search through either focus path and rejects a reopened menu", func(nested bool) {
		menu := NewDropdownState()
		menu.SetOpen(true)
		menu.SetSearchText("ab")
		Expect(menu.search.SetSelection(2, 1)).To(Succeed())
		dropdown := NewDropdown("menu", []string{"acorn", "azure", "bear"}, menu, DefaultStyle(), nil, true)
		var focus ui.Element = dropdown
		if nested {
			focus = dropdown.SearchInput()
		}
		focus.(ui.StateMetadataSetter).SetStateMetadata(ui.StateMetadata{Focus: true})
		keys.Current = func(owner string) bool { return owner == "menu" }
		clipboard.text = "z"
		Expect(send(focus, "x")).To(BeTrue())
		Expect(clipboard.writes).To(Equal([]string{"b"}))
		Expect(menu.SearchText()).To(Equal("a"))
		Expect(send(focus, "v")).To(BeTrue())
		Expect(menu.SearchText()).To(Equal("az"))
		Expect(menu.activeIndex()).To(Equal(1))
		Expect(focus.HandleEvent(context, ui.Event{Type: ui.EventTextEditing, Target: focus.ID(), Text: "候"})).To(BeTrue())
		Expect(send(focus, "v")).To(BeTrue())
		Expect(clipboard.reads).To(Equal(1))
		Expect(dropdown.input.currentPreedit().text).To(Equal("候"))
		Expect(focus.HandleEvent(context, ui.Event{Type: ui.EventTextEditing, Target: focus.ID()})).To(BeTrue())
		clipboard.reading = func() {
			menu.SetOpen(false)
			menu.SetOpen(true)
		}
		Expect(send(focus, "v")).To(BeTrue())
		Expect(clipboard.reads).To(Equal(2))
		Expect(menu.SearchText()).To(Equal("az"))
	},
		ginkgo.Entry("parent focus", false),
		ginkgo.Entry("nested focus", true),
	)
})
