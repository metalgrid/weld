package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// nativePlatform models SDL's focus gating and its separate presented-area
// state. Switching owners clears the old area, even before the next draw.
type galleryClipboard struct {
	*nativePlatform
	value string
	reads int
}

func (c *galleryClipboard) ReadClipboard() (string, error) {
	c.reads++
	return c.value, nil
}

func (c *galleryClipboard) WriteClipboard(value string) error {
	c.value = value
	return nil
}

type nativePlatform struct {
	ui.LayoutContext
	size     ui.Size
	focused  bool
	intent   ui.TextInputIntent
	area     ui.TextInputArea
	drawn    []ui.PaintCommand
	skipDraw bool
	draws    int
	wait     func() sdl3.EventResult
}

func (*nativePlatform) PollEventResult() (sdl3.EventResult, bool) { return sdl3.EventResult{}, false }
func (n *nativePlatform) WaitEvent() (sdl3.EventResult, error) {
	Expect(n.wait).NotTo(BeNil(), "unexpected untimed wait")
	return n.wait(), nil
}
func (*nativePlatform) WaitEventTimeout(time.Duration) (sdl3.EventResult, bool, error) {
	panic("unexpected timed wait")
}
func (n *nativePlatform) FrameSize() (ui.Size, error) { return n.size, nil }
func (*nativePlatform) Backend() sdl3.Backend         { return sdl3.BackendRenderer }
func (*nativePlatform) FallbackReason() error         { return nil }
func (*nativePlatform) Close() error                  { return nil }

func (n *nativePlatform) DrawFrame(_ ui.Color, commands []ui.PaintCommand, _ bool) (sdl3.FrameResult, error) {
	if n.skipDraw {
		return sdl3.FrameResult{}, nil
	}
	n.draws++
	n.drawn = commands
	return sdl3.FrameResult{Presented: true}, nil
}

func (n *nativePlatform) SetTextInput(intent ui.TextInputIntent) error {
	if !n.focused {
		intent = ui.TextInputIntent{}
	}
	if n.intent != intent {
		n.area = ui.TextInputArea{}
	}
	n.intent = intent
	return nil
}

func (n *nativePlatform) SyncTextInputArea(frame *ui.PaintContext) error {
	n.area = ui.TextInputArea{}
	if n.focused && frame != nil {
		n.area, _ = frame.TextInputArea(n.intent.Owner)
	}
	return nil
}

func (n *nativePlatform) text(p *prism, event ui.Event) {
	// SDL ignores text events until a focused native session is active.
	if n.focused && n.intent.Mode == ui.TextInputText {
		Expect(p.routeNative(sdl3.EventResult{Event: event})).To(Succeed())
	}
}

type smokeFramePlatform struct {
	*nativePlatform
	attempt func() (sdl3.FrameResult, error)
}

func (n *smokeFramePlatform) DrawFrame(_ ui.Color, _ []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	Expect(capture).To(BeFalse(), "only the separate startup screenshot captures pixels")
	return n.attempt()
}

var _ = Describe("Prism native routing", func() {
	var p *prism
	var n *nativePlatform
	var g *gallery
	var dir string
	var size = ui.Size{Width: defaultWidth, Height: defaultHeight}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		for _, name := range []string{"base.css", "light.css", "dark.css"} {
			data, err := os.ReadFile(filepath.Join(testThemeDir, name))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(dir, name), data, 0600)).To(Succeed())
		}
		var err error
		g, err = newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		n = &nativePlatform{size: size, focused: true}
		p = &prism{platform: n, gallery: g}
	})

	route := func(event ui.Event) {
		Expect(p.routeNative(sdl3.EventResult{Event: event})).To(Succeed())
	}
	key := func(name ui.Key) { route(ui.Event{Type: ui.EventKeyDown, Key: name}) }
	present := func() {
		frame, err := p.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(frame.Presented).To(BeTrue())
	}
	point := func(id ui.ID) ui.Point {
		h, ok := g.find(id)
		Expect(ok).To(BeTrue())
		return ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}
	}
	click := func(id ui.ID) {
		pos := point(id)
		route(ui.Event{Type: ui.EventPointerDown, Pointer: pos})
		route(ui.Event{Type: ui.EventPointerUp, Pointer: pos})
	}

	editorTextRun := func() ui.Rect {
		GinkgoHelper()
		text := g.editors["editor"].text.Text()
		i := slices.IndexFunc(n.drawn, func(c ui.PaintCommand) bool { return c.Type == ui.PaintText && c.Text == text })
		Expect(i).To(BeNumerically(">=", 0))
		return n.drawn[i].Rect
	}

	It("places the caret and refreshes text geometry before another click without a new frame", func() {
		n.Measure = func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
		}
		present()
		run := editorTextRun()
		clickAt := func(offset float32) {
			pos := ui.Point{X: run.X + 8*offset, Y: run.Y + run.Height/2}
			route(ui.Event{Type: ui.EventPointerDown, Pointer: pos})
			route(ui.Event{Type: ui.EventPointerUp, Pointer: pos})
		}
		clickAt(1)
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "0123456789"})
		Expect(g.editors["editor"].text.Text()).To(Equal("F0123456789ocused input"))
		clickAt(16) // Past the old text's right edge, but inside the edited text.
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "!"})
		Expect(g.editors["editor"].text.Text()).To(Equal("F0123456789ocuse!d input"))

		click("reset") // The editor is not focused when Reset changes its text.
		clickAt(1)
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "?"})
		Expect(g.editors["editor"].text.Text()).To(Equal("F?ocused input"))
	})

	It("extends a drag through release outside the editor without activating the release target", func() {
		n.Measure = func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
		}
		present()
		run := editorTextRun()
		start := ui.Point{X: run.X + 8, Y: run.Y + run.Height/2}
		middle := ui.Point{X: run.X + 32, Y: start.Y}
		route(ui.Event{Type: ui.EventPointerDown, Pointer: start})
		Expect(g.press).To(Equal(ui.ID("editor")))
		route(ui.Event{Type: ui.EventPointerMove, Pointer: middle})
		present()
		Expect(n.area.Cursor).To(Equal(middle.X))
		// Release above the editor (over another control) but to the right of
		// its text. The release location extends the same editor's selection.
		outside := point("theme")
		Expect(outside.X).To(BeNumerically(">", run.X+run.Width))
		route(ui.Event{Type: ui.EventPointerUp, Pointer: outside})
		Expect(g.press).To(BeEmpty())
		Expect(g.theme.current().ActiveTheme()).To(Equal(css.ThemeLight))
		route(ui.Event{Type: ui.EventPointerMove, Pointer: start})
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "!"})
		Expect(g.editors["editor"].text.Text()).To(Equal("F!"))
	})

	It("routes clipboard chords once to the visible editor and leaves later text events intact", func() {
		clipboard := &galleryClipboard{nativePlatform: n, value: "  🍓  \r\nnext"}
		p.platform = clipboard
		present()
		state := g.editors["editor"].text
		press := func(k ui.Key, repeat bool) {
			Expect(p.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: k}, Modifiers: sdl.KeymodRCtrl, Repeat: repeat})).To(Succeed())
		}
		press("A", false)
		press("V", false)
		press("V", true)
		Expect(clipboard.reads).To(Equal(1))
		Expect(state.Text()).To(Equal("  🍓  "))
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "v"})
		press("A", false)
		press("X", false)
		Expect(state.Text()).To(BeEmpty())
		Expect(clipboard.value).To(Equal("  🍓  v"))
		press("V", false)
		Expect(state.Text()).To(Equal(clipboard.value))
	})

	It("replaces Ctrl+A and Shift-arrow selections without leaking modifiers or using suppressed keys", func() {
		present()
		modifiedKey := func(name ui.Key, mods sdl.Keymod, suppressed bool) {
			Expect(p.routeNative(sdl3.EventResult{
				Event: ui.Event{Type: ui.EventKeyDown, Key: name}, Modifiers: mods, SuppressKeyboard: suppressed,
			})).To(Succeed())
		}
		modifiedKey("A", sdl.KeymodCtrl, false)
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "abcd"})
		Expect(g.editors["editor"].text.Text()).To(Equal("abcd"))
		modifiedKey("A", sdl.KeymodCtrl, true)
		modifiedKey("A", sdl.KeymodCtrl|sdl.KeymodAlt, false)
		modifiedKey("ArrowLeft", sdl.KeymodShift, false)
		modifiedKey("ArrowLeft", sdl.KeymodShift, false)
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "X"})
		Expect(g.editors["editor"].text.Text()).To(Equal("abX"))
		modifiedKey("ArrowLeft", sdl.KeymodShift, false)
		key("ArrowLeft") // Without Shift, collapse to the selection's start.
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "!"})
		Expect(g.editors["editor"].text.Text()).To(Equal("ab!X"))
	})

	DescribeTable("cancels the captured editor when it loses focus or becomes invisible",
		func(change string) {
			n.size.Height = 430
			present()
			run := editorTextRun()
			start := ui.Point{X: run.X, Y: run.Y + run.Height/2}
			route(ui.Event{Type: ui.EventPointerDown, Pointer: start})
			Expect(g.press).To(Equal(ui.ID("editor")))
			switch change {
			case "Tab":
				key("Tab")
				Expect(g.focus).NotTo(Equal(ui.ID("editor")))
			case "PageDown":
				key("PageDown")
				Expect(n.intent.Owner).To(BeEmpty())
				Expect(g.focus).To(Equal(ui.ID("editor")))
			case "FocusLost":
				n.focused = false
				Expect(p.routeNative(sdl3.EventResult{FocusLost: true})).To(Succeed())
				Expect(n.intent.Owner).To(BeEmpty())
			}
			Expect(g.press).To(BeEmpty())
			route(ui.Event{Type: ui.EventPointerUp, Pointer: point("reset")})
			Expect(g.message).NotTo(Equal("Samples reset"))
		},
		Entry("on logical focus transfer", "Tab"),
		Entry("on clipping by scroll", "PageDown"),
		Entry("on native focus loss", "FocusLost"),
	)

	It("presents both smoke frames at platform size, retrying skipped presents before advancing", func() {
		n.size = ui.Size{Width: 350, Height: 300}
		var attempts []ui.ID
		p.platform = &smokeFramePlatform{nativePlatform: n, attempt: func() (sdl3.FrameResult, error) {
			Expect(p.viewport).To(Equal(n.size))
			_, sidebar := g.find("gallery-nav")
			Expect(sidebar).To(BeFalse(), "native frames use the narrow viewport, not smoke geometry")
			attempts = append(attempts, g.tabs.Selected())
			if len(attempts) >= 3 {
				Expect(g.message).To(Equal("Samples reset"))
				Expect(g.theme.current().ActiveTheme()).To(Equal(css.ThemeDark))
			}
			return sdl3.FrameResult{Presented: len(attempts)%2 == 0}, nil
		}}
		Expect(p.runSmoke()).To(Succeed())
		Expect(attempts).To(Equal([]ui.ID{basics, basics, files, files}))
	})

	DescribeTable("stops smoke on a draw failure in either phase",
		func(failOn int, phase string, wantTab ui.ID) {
			failure := errors.New("synthetic draw failure")
			attempts := 0
			p.platform = &smokeFramePlatform{nativePlatform: n, attempt: func() (sdl3.FrameResult, error) {
				attempts++
				if attempts == failOn {
					return sdl3.FrameResult{}, failure
				}
				return sdl3.FrameResult{Presented: true}, nil
			}}
			Expect(p.runSmoke()).To(And(MatchError(failure), MatchError(ContainSubstring(phase))))
			Expect(attempts).To(Equal(failOn))
			Expect(g.tabs.Selected()).To(Equal(wantTab))
		},
		Entry("before routing synthetic input", 1, "present startup frame", basics),
		Entry("after routing synthetic input", 2, "present final frame", files),
	)

	It("times out when the platform never presents a one-shot frame", func() {
		n.skipDraw = true
		result, err := p.waitForFrame(false, 50*time.Millisecond)
		Expect(err).To(MatchError(ContainSubstring("no frame presented within")))
		Expect(result.Presented).To(BeFalse())
	})

	It("presents on wake but not for idle events or quit", func() {
		p.dirty, p.layoutDirty = true, true
		waits := 0
		n.wait = func() sdl3.EventResult {
			waits++
			Expect(p.dirty).To(BeFalse())
			Expect(n.area.Owner).To(Equal(ui.ID("editor")))
			switch waits {
			case 1:
				Expect(n.draws).To(Equal(1))
				return sdl3.EventResult{}
			case 2:
				Expect(n.draws).To(Equal(1))
				return sdl3.EventResult{Wake: true}
			default:
				Expect(n.draws).To(Equal(2))
				return sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}
			}
		}
		Expect(p.runEventLoop()).To(Succeed())
		Expect(waits).To(Equal(3))
		Expect(n.draws).To(Equal(2))
	})

	It("changes native owner before presentation and publishes only the new presented caret", func() {
		Expect(p.routeNative(sdl3.EventResult{Redraw: true})).To(Succeed())
		Expect(n.intent.Owner).To(Equal(ui.ID("editor")))
		Expect(n.area.Owner).To(BeEmpty())
		present()
		Expect(n.area.Owner).To(Equal(ui.ID("editor")))
		click("sample")
		Expect(n.intent.Owner).To(Equal(ui.ID("sample")))
		Expect(n.area.Owner).To(BeEmpty())
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: " ✓"})
		Expect(g.editors["sample"].text.Text()).To(Equal("Text input ✓"))
		key("Tab")
		Expect(n.intent.Owner).To(Equal(ui.ID("editor")))
		key("Backspace")
		Expect(g.editors["editor"].text.Text()).To(Equal("Focused inpu"))
		n.skipDraw = true
		frame, err := p.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(frame.Presented).To(BeFalse())
		Expect(n.area.Owner).To(BeEmpty())
		n.skipDraw = false
		present()
		Expect(n.area.Owner).To(Equal(ui.ID("editor")))
	})

	It("stops editing when scroll or resize clips the editor or removes its layout", func() {
		n.size.Height = 430
		present()
		Expect(n.intent.Owner).To(Equal(ui.ID("editor")))
		n.text(p, ui.Event{Type: ui.EventTextEditing, Text: "候", EditStart: 1})
		key("PageDown") // SDL_GetKeyName reports PageDown, without a space.
		Expect(n.intent.Owner).To(BeEmpty())
		Expect(g.focus).To(Equal(ui.ID("editor")))
		key("Backspace")
		// Check the application gate as well as native gating, independently.
		route(ui.Event{Type: ui.EventTextInput, Text: " stray"})
		Expect(g.editors["editor"].text.Text()).To(Equal("Focused input"))
		key("PageUp")
		Expect(n.intent.Owner).To(Equal(ui.ID("editor")))
		present()
		Expect(n.drawn).NotTo(ContainElement(HaveField("Text", "Focused input候")))

		for _, viewport := range []ui.Size{{Width: 350, Height: 190}, {Width: 350, Height: 110}, {}} {
			n.size = viewport
			Expect(p.routeNative(sdl3.EventResult{GeometryChanged: true})).To(Succeed())
			Expect(n.intent.Owner).To(BeEmpty())
			key("Backspace")
			route(ui.Event{Type: ui.EventTextInput, Text: " stray"})
			Expect(g.editors["editor"].text.Text()).To(Equal("Focused input"))
		}
		n.size = size
		Expect(p.routeNative(sdl3.EventResult{GeometryChanged: true})).To(Succeed())
		Expect(n.intent.Owner).To(Equal(ui.ID("editor")))
		Expect(n.area.Owner).To(BeEmpty())
		present()
		Expect(n.area.Owner).To(Equal(ui.ID("editor")))
	})

	It("paints only the IME selection using the input mark in either theme", func() {
		const owner ui.ID = "editor"
		const committed = "Focused input"
		const preedit = "候補"
		present()
		box := g.editors[owner].box
		n.text(p, ui.Event{Type: ui.EventTextEditing, Text: preedit, EditStart: 1, EditLength: 1})

		selection := func(color ui.Color) ui.PaintCommand {
			present()
			i := slices.IndexFunc(n.drawn, func(command ui.PaintCommand) bool {
				return command.Type == ui.PaintText && command.Text == committed+preedit
			})
			Expect(i).To(BeNumerically(">", 0))
			text, mark := n.drawn[i], n.drawn[i-1]
			Expect(mark.Type).To(Equal(ui.PaintRect))
			Expect(mark.Color).To(Equal(color))
			Expect(mark.Clip).NotTo(BeNil())
			Expect(mark.Clip).To(Equal(text.Clip))
			Expect(mark.Rect.Width).To(BeNumerically(">", 0))
			Expect(mark.Rect.Width).To(BeNumerically("<", text.Rect.Width))
			Expect(mark.Rect.X).To(BeNumerically(">", text.Rect.X))
			Expect(mark.Rect.Y).To(Equal(text.Rect.Y))
			Expect(mark.Rect.Height).To(Equal(text.Rect.Height))
			if color.A != 0 {
				for j, command := range n.drawn {
					if j != i-1 && command.Type == ui.PaintRect {
						Expect(command.Color).NotTo(Equal(color), "only the selection may use the mark color")
					}
				}
			}
			Expect(g.editors[owner].box).To(BeIdenticalTo(box))
			Expect(g.editors[owner].text.Text()).To(Equal(committed))
			Expect(g.focus).To(Equal(owner))
			Expect(n.intent.Owner).To(Equal(owner))
			Expect(n.area.Owner).To(Equal(owner))
			return mark
		}

		selection(ui.Color{R: 0xbc, G: 0xd2, B: 0xff, A: 255})
		key("F6")
		dark := selection(ui.Color{R: 0x46, G: 0x5b, B: 0x94, A: 255})

		file, err := os.OpenFile(filepath.Join(dir, "dark.css"), os.O_APPEND|os.O_WRONLY, 0600)
		Expect(err).NotTo(HaveOccurred())
		_, err = file.WriteString("\n.input:focus::part(mark) { background-color: transparent; }\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(file.Close()).To(Succeed())
		key("F5")
		Expect(selection(ui.Color{}).Rect).To(Equal(dark.Rect))
		Expect(g.problem).To(BeFalse())
	})

	appendStyle := func(palette, source string) {
		GinkgoHelper()
		file, err := os.OpenFile(filepath.Join(dir, palette+".css"), os.O_APPEND|os.O_WRONLY, 0o600)
		Expect(err).NotTo(HaveOccurred())
		_, err = file.WriteString("\n" + source + "\n")
		Expect(file.Close()).To(Succeed())
		Expect(err).NotTo(HaveOccurred())
	}

	It("moves the paint viewport and native caret with asymmetric CSS padding during composition", func() {
		const owner ui.ID = "editor"
		const run = "Focused input候補"
		n.Measure = func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
		}
		present()
		box := g.editors[owner].box
		n.text(p, ui.Event{Type: ui.EventTextEditing, Text: "候補", EditStart: 1, EditLength: 1})
		present()
		beforeArea, beforeIntent := n.area, n.intent
		before, ok := g.find(owner)
		Expect(ok).To(BeTrue())
		bounds := before.rect
		Expect(beforeArea.Bounds).To(Equal(bounds))

		appendStyle("light", `.input:focus { padding: 3px 11px 7px 17px; margin: 0; shadow: 0 0 0 0 #123; }`)
		key("F5")
		Expect(g.problem).To(BeFalse())
		Expect(n.intent).To(Equal(beforeIntent))
		Expect(n.area).To(Equal(beforeArea), "the session keeps its last presented area until the next frame")
		present()
		Expect(g.editors[owner].box).To(BeIdenticalTo(box))
		Expect(g.editors[owner].text.Text()).To(Equal("Focused input"))
		Expect(g.focus).To(Equal(owner))
		Expect(g.hitAt(point(owner)).rect).To(Equal(bounds))
		Expect(n.area).To(Equal(ui.TextInputArea{Owner: owner, Bounds: bounds, Cursor: bounds.X + 17 + 112}))
		clip := rect(bounds.X+17, bounds.Y+3, bounds.Width-28, bounds.Height-10)
		Expect(n.drawn).To(ContainElements(
			And(HaveField("Text", run), HaveField("Rect", rect(clip.X, clip.Y, 120, 14)), HaveField("Clip", new(clip))),
			And(HaveField("Type", ui.PaintRect), HaveField("Rect", rect(n.area.Cursor, clip.Y, 8, 14)),
				HaveField("Color", ui.Color{R: 0xbc, G: 0xd2, B: 0xff, A: 255})),
		))
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: "候補"})
		Expect(g.editors[owner].text.Text()).To(Equal(run))
	})

	DescribeTable("rejects fixed editor insets in the inactive palette without replacing either palette",
		func(declaration string) {
			const owner ui.ID = "editor"
			const run = "Focused input候補"
			present()
			n.text(p, ui.Event{Type: ui.EventTextEditing, Text: "候補", EditStart: 1, EditLength: 1})
			paintRun := func() ui.PaintCommand {
				GinkgoHelper()
				present()
				i := slices.IndexFunc(n.drawn, func(c ui.PaintCommand) bool { return c.Type == ui.PaintText && c.Text == run })
				Expect(i).To(BeNumerically(">=", 0))
				return n.drawn[i]
			}
			light := paintRun()
			key("F6")
			dark := paintRun()
			key("F6")
			Expect(paintRun()).To(Equal(light))
			before := g.theme.current()
			area, intent := n.area, n.intent
			box := g.editors[owner].box

			appendStyle("light", `.input:focus { padding: 1px 2px 3px 4px; }`)
			appendStyle("dark", `.input:hover:focus { `+declaration+` color: #fed; }`)
			Expect(g.theme.refresh()).To(MatchError(And(
				ContainSubstring("validate dark palette"),
				ContainSubstring(".input editor state 0x3"),
				ContainSubstring("nonzero margin or outward host shadow"),
			)))
			key("F5")
			Expect(g.problem).To(BeTrue())
			Expect(g.theme.current() == before).To(BeTrue())
			Expect(paintRun()).To(Equal(light))
			key("F6")
			Expect(paintRun()).To(Equal(dark))
			Expect(n.area).To(Equal(area))
			Expect(n.intent).To(Equal(intent))
			Expect(g.focus).To(Equal(owner))
			Expect(g.editors[owner].box).To(BeIdenticalTo(box))
		},
		Entry("with a nonzero margin", "margin-right: 1px;"),
		Entry("with an outward host shadow", "shadow: 0 4 20 1 #123;"),
	)

	It("keeps editor and widget state through keyboard restyling but honors native IME cancellation", func() {
		present()
		click("level-up")
		click("check-b")
		click("editor")
		n.text(p, ui.Event{Type: ui.EventTextInput, Text: " ✓"})
		n.text(p, ui.Event{Type: ui.EventTextEditing, Text: "候", EditStart: 1})
		box := g.editors["editor"].box
		present()
		key("F6")
		present()
		Expect(n.drawn).To(ContainElement(HaveField("Text", "Focused input ✓候")))

		name := filepath.Join(dir, "dark.css")
		file, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0600)
		Expect(err).NotTo(HaveOccurred())
		_, err = file.WriteString("\n.input:focus { color: #ff0000; font-size: 19px; }\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(file.Close()).To(Succeed())
		key("F5")
		present()
		Expect(g.problem).To(BeFalse())
		Expect(g.focus).To(Equal(ui.ID("editor")))
		Expect(g.checks[1].Checked()).To(BeTrue())
		Expect(g.slider.Value()).To(Equal(float32(73)))
		Expect(n.drawn).To(ContainElement(And(
			HaveField("Text", "Focused input ✓候"), HaveField("FontSize", float32(19)),
			HaveField("Color", ui.Color{R: 255, A: 255}),
		)))
		Expect(g.editors["editor"].box).To(BeIdenticalTo(box))
		Expect(n.intent.Owner).To(Equal(ui.ID("editor")))
		Expect(n.area.Owner).To(Equal(ui.ID("editor")))
		Expect(g.editors["editor"].text.Text()).To(Equal("Focused input ✓"))

		n.focused = false
		n.size = ui.Size{}
		Expect(p.routeNative(sdl3.EventResult{FocusLost: true, GeometryChanged: true,
			Event: ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}})).To(Succeed())
		Expect(n.intent.Owner).To(BeEmpty())
		n.focused, n.size = true, size
		Expect(p.routeNative(sdl3.EventResult{Redraw: true, GeometryChanged: true})).To(Succeed())
		present()
		Expect(n.drawn).NotTo(ContainElement(HaveField("Text", "Focused input ✓候")))
		Expect(n.area.Owner).To(Equal(ui.ID("editor")))
		key("Backspace")
		Expect(g.editors["editor"].text.Text()).To(Equal("Focused input "))
	})
})
