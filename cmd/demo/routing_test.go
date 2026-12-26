package main

import (
	"math"
	"runtime"
	"strings"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var routingTabs = []struct {
	id    ui.ID
	label string
}{
	{id: "buttons", label: "Buttons"},
	{id: "collections", label: "Collections"},
	{id: "inputs", label: "Inputs"},
	{id: "typography", label: "Typography"},
	{id: "dropdowns", label: "Dropdowns"},
	{id: "gallery", label: "Gallery"},
}

type demoClipboard struct {
	blinkPlatform
	reads, writes int
}

func (p *demoClipboard) ReadClipboard() (string, error) {
	p.reads++
	return " 例 \nsecond", nil
}

func (p *demoClipboard) WriteClipboard(string) error {
	p.writes++
	return nil
}

var _ = Describe("Demo clipboard", func() {
	It("requires native focus and never exports a password", func() {
		d := newRoutingDemo()
		d.tabState.Select("inputs")
		d.layoutRouting(routingSizes[0])
		p := &demoClipboard{}
		d.platform = p
		Expect(d.router.Focus("password")).To(Succeed())
		press := func(key ui.Key) {
			Expect(d.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: key}, Modifiers: sdl.KeymodLCtrl})).To(Succeed())
		}
		press("V")
		Expect(p.reads).To(BeZero())
		p.focus = true
		press("A")
		press("V")
		Expect(p.reads).To(Equal(1))
		press("A")
		press("C")
		press("X")
		Expect(p.writes).To(BeZero())
		Expect(d.passwordState.Text()).To(Equal(" 例 "))
	})
})

func newRoutingDemo() *demo {
	d := &demo{}
	Expect(d.prepare("light", "", "")).To(Succeed())
	return d
}

func (d *demo) layoutRouting(size ui.Size) {
	d.viewport = size
	constraints := ui.Constraints{Min: size, Max: size}
	_, err := d.content.Layout(nil, constraints)
	Expect(err).NotTo(HaveOccurred())
	paintContext := ui.NewPaintContext(ui.Point{})
	d.content.Paint(paintContext)
	d.paintCommands = paintContext.Commands()
}

type routingTabGeometry struct {
	rect ui.Rect
	clip *ui.Rect
}

func (d *demo) routingTabGeometry() map[ui.ID]routingTabGeometry {
	tabsBounds := d.shell.rects[d.tabs.ID()]
	galleryBounds := d.shell.rects[ui.ID("chrome-gallery")]
	Expect(tabsBounds.X).To(BeNumerically(">=", galleryBounds.X+galleryBounds.Width), "shell tabs must exclude the sidebar Gallery")

	geometry := make(map[ui.ID]routingTabGeometry)
	for i := range d.paintCommands {
		command := &d.paintCommands[i]
		if command.Type != ui.PaintText {
			continue
		}
		center := ui.Point{X: command.Rect.X + command.Rect.Width/2, Y: command.Rect.Y + command.Rect.Height/2}
		if center.X < tabsBounds.X || center.X > tabsBounds.X+tabsBounds.Width || center.Y < tabsBounds.Y || center.Y > tabsBounds.Y+tabsBounds.Height {
			continue
		}
		for _, tab := range routingTabs {
			if command.Text != tab.label {
				continue
			}
			_, duplicate := geometry[tab.id]
			Expect(duplicate).To(BeFalse(), "multiple painted labels for tab %s", tab.id)
			geometry[tab.id] = routingTabGeometry{rect: command.Rect, clip: command.Clip}
		}
	}
	Expect(geometry).To(HaveLen(len(routingTabs)), "could not measure every tab label inside the shell tabs bounds")

	for _, tab := range routingTabs {
		tabGeometry := geometry[tab.id]
		Expect(tabGeometry.clip).NotTo(BeNil(), "tab %s label has no paint clip", tab.id)
		if tabGeometry.clip == nil {
			continue
		}
		bounds := []struct {
			name string
			rect ui.Rect
		}{
			{name: "shell tabs", rect: tabsBounds},
			{name: "paint clip", rect: *tabGeometry.clip},
		}
		for _, bound := range bounds {
			Expect(tabGeometry.rect.X).To(BeNumerically(">=", bound.rect.X), "%s clips the left of tab %s", bound.name, tab.id)
			Expect(tabGeometry.rect.Y).To(BeNumerically(">=", bound.rect.Y), "%s clips the top of tab %s", bound.name, tab.id)
			Expect(tabGeometry.rect.X+tabGeometry.rect.Width).To(BeNumerically("<=", bound.rect.X+bound.rect.Width), "%s clips the right of tab %s", bound.name, tab.id)
			Expect(tabGeometry.rect.Y+tabGeometry.rect.Height).To(BeNumerically("<=", bound.rect.Y+bound.rect.Height), "%s clips the bottom of tab %s", bound.name, tab.id)
		}
	}
	return geometry
}

func (d *demo) pointerForTab(id ui.ID) ui.Point {
	rect := d.routingTabGeometry()[id].rect
	return ui.Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}
}

func (d *demo) clickThroughShell(pointer ui.Point) {
	for _, eventType := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
		Expect(d.route(ui.Event{Type: eventType, Pointer: pointer})).To(Succeed())
	}
}

var routingSizes = []ui.Size{{Width: 640, Height: 480}, {Width: 1024, Height: 720}}

var _ = Describe("Demo routing", func() {
	It("syncs native entry with input, password, and nested dropdown routing", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		d := &demo{tabState: widget.NewTabState()}
		style := widget.DefaultStyle()
		inputs := d.inputsPanel(style)
		d.dropdownsPanel(style)
		d.content = ui.NewRow("test-row", widget.NewLabel("test-spacer", "Left column", style), inputs)
		var input ui.Element
		for _, element := range d.elements {
			Expect(d.router.Register(element)).To(Succeed())
			switch element.ID() {
			case "input":
				input = element
			case "password":
				element.(*widget.PasswordBox).SetPlaceholder("Password hint")
			}
		}
		Expect(input).NotTo(BeNil())
		paintedInput := func() []string {
			_, err := input.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			input.Paint(paint)
			var text []string
			for _, command := range paint.Commands() {
				if command.Type == ui.PaintText {
					text = append(text, command.Text)
				}
			}
			return text
		}
		platform, err := sdl3.NewPlatform("demo text routing", 640, 480)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(platform.Close()).To(Succeed()) }()
		d.platform = platform
		windows := sdl.GetWindows()
		Expect(windows).To(HaveLen(1))
		window := windows[0]
		active := func(want bool) { Expect(sdl.TextInputActive(window)).To(Equal(want)) }
		queryArea := func() (sdl.Rect, int32) {
			var area sdl.Rect
			var cursor int32
			Expect(sdl.GetTextInputArea(window, &area, &cursor)).To(BeTrue())
			return area, cursor
		}
		expectGeometry := func(text, run string, byteOffset int) {
			frame, err := d.drawFrame(false)
			Expect(err).NotTo(HaveOccurred())
			Expect(frame.Presented).To(BeTrue())
			var matches []ui.PaintCommand
			for _, command := range d.paintCommands {
				if command.Type == ui.PaintText && command.Text == text {
					matches = append(matches, command)
				}
			}
			Expect(matches).To(HaveLen(1))
			paint := matches[0]
			Expect(paint.Clip).NotTo(BeNil())
			// These fixtures fit without ancestor clipping. The native area
			// includes the padding even though the glyph viewport does not.
			padding := float64(style.Padding)
			left := int32(math.Floor(float64(paint.Clip.X) - padding))
			top := int32(math.Floor(float64(paint.Clip.Y) - padding))
			width := int32(math.Ceil(float64(paint.Clip.X)+float64(paint.Clip.Width)+padding)) - left
			height := int32(math.Ceil(float64(paint.Clip.Y)+float64(paint.Clip.Height)+padding)) - top
			geometry, err := platform.ShapeText(run, paint.FontPath, paint.FontSize)
			Expect(err).NotTo(HaveOccurred())
			caret, err := geometry.CaretAt(byteOffset)
			Expect(err).NotTo(HaveOccurred())
			area, cursor := queryArea()
			Expect(area).To(Equal(sdl.Rect{X: left, Y: top, W: width, H: height}))
			Expect(area.X).To(BeNumerically(">", 0), "field has a nested X offset")
			Expect(area.Y).To(BeNumerically(">", 0), "field has a nested Y offset")
			Expect(cursor).To(Equal(min(max(int32(math.Round(float64(paint.Rect.X+caret.X)))-left, 0), width)))
		}
		focusWindow := func(typ sdl.EventType) {
			sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
			var raw sdl.Event
			focus := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
			focus.Type, focus.WindowID = typ, sdl.GetWindowID(window)
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
			result, ok := platform.PollEventResult()
			Expect(ok).To(BeTrue())
			Expect(d.routeNative(result)).To(Succeed())
		}
		route := func(event ui.Event) { Expect(d.route(event)).To(Succeed()) }
		poll := func() ui.Event {
			event, ok := platform.PollEvent()
			if !ok {
				// SDL's polling sentinel can precede injected events.
				event, ok = platform.PollEvent()
			}
			Expect(ok).To(BeTrue())
			return event
		}
		buffer := []byte("lp\x00")
		var pin runtime.Pinner
		pin.Pin(&buffer[0])
		defer pin.Unpin()
		pushText := func(typ sdl.EventType) {
			// The binding keeps the text pointer private. Both event types
			// share this ABI prefix; the rest of the SDL union stays zero.
			var raw sdl.Event
			text := (*struct {
				sdl.CommonEvent
				window sdl.WindowID
				text   *byte
			})(unsafe.Pointer(&raw))
			text.Type, text.window, text.text = typ, sdl.GetWindowID(window), &buffer[0]
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
		}

		focusWindow(sdl.EventWindowFocusGained)
		active(false)
		route(ui.Event{Type: ui.EventPointerDown, Target: "input"})
		active(true)
		expectGeometry("Type here", "", 0)
		route(ui.Event{Type: ui.EventTextInput, Text: "A"})
		route(ui.Event{Type: ui.EventTextEditing, Text: "é ", EditStart: 1, EditLength: 0})
		expectGeometry("Aé ", "Aé ", len("Aé"))
		route(ui.Event{Type: ui.EventTextEditing, Text: "é ", EditStart: -1, EditLength: -1})
		expectGeometry("Aé ", "Aé ", len("Aé "))
		focusWindow(sdl.EventWindowFocusLost)
		area, cursor := queryArea()
		Expect(area).To(BeZero())
		Expect(cursor).To(BeZero())
		Expect(d.frame()).To(Succeed()) // Logical focus still paints, but cannot republish while unfocused.
		area, _ = queryArea()
		Expect(area).To(BeZero())
		focusWindow(sdl.EventWindowFocusGained)
		expectGeometry("A", "A", 1)
		d.inputState.SetText("")
		route(ui.Event{Type: ui.EventTextInput, Text: "日本"})
		route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})
		Expect(d.inputState.Text()).To(Equal("日"))
		pushText(sdl.EventTextEditing)
		route(poll())
		Expect(paintedInput()).To(Equal([]string{"日lp"}))
		focusWindow(sdl.EventWindowFocusLost)
		active(false)
		Expect(d.router.Focused()).To(Equal(input.ID()))
		Expect(paintedInput()).To(Equal([]string{"日"}))
		focusWindow(sdl.EventWindowFocusGained)
		active(true)
		Expect(d.router.Focused()).To(Equal(input.ID()))
		Expect(paintedInput()).To(Equal([]string{"日"}))
		pushText(sdl.EventTextInput)
		route(poll())
		Expect(d.inputState.Text()).To(Equal("日lp"))
		Expect(d.router.SetDisabled("input", true)).To(Succeed())
		route(ui.Event{})
		active(false)

		route(ui.Event{Type: ui.EventPointerDown, Target: "password"})
		active(true)
		Expect(d.router.TextInput().Mode).To(Equal(ui.TextInputPassword))
		expectGeometry("Password hint", "", 0)
		route(ui.Event{Type: ui.EventTextEditing, Text: "preedit"})
		Expect(d.passwordState.Text()).To(BeEmpty())
		route(ui.Event{Type: ui.EventTextInput, Text: "example"})
		Expect(d.passwordState.Text()).To(Equal("example"))
		const mask = "•••••••"
		expectGeometry(mask, mask, len(mask))
		d.content = widget.NewLabel("no-field", "No editor in frame", style)
		Expect(d.frame()).To(Succeed())
		area, cursor = queryArea()
		Expect(area).To(BeZero())
		Expect(cursor).To(BeZero())
		active(true)
		route(ui.Event{Type: ui.EventPointerDown, Target: "input-label"})
		active(false)

		for _, id := range []ui.ID{"plain-dropdown", "searchable-dropdown"} {
			route(ui.Event{Type: ui.EventPointerDown, Target: id})
			active(false)
			route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})
			active(id == "searchable-dropdown")
		}
		const dropdownID ui.ID = "searchable-dropdown"
		var dropdown *widget.Dropdown
		for _, element := range d.elements {
			if element.ID() == dropdownID {
				dropdown = element.(*widget.Dropdown)
				break
			}
		}
		Expect(dropdown).NotTo(BeNil())
		d.content = dropdown
		route(ui.Event{Type: ui.EventTextInput, Text: "A"})
		expectGeometry("A", "A", 1)
		_, err = dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		dropdown.Paint(paint)
		var searchTextRects []ui.Rect
		for _, cmd := range paint.Commands() {
			if cmd.Type == ui.PaintText && cmd.Text == "A" {
				searchTextRects = append(searchTextRects, cmd.Rect)
			}
		}
		Expect(searchTextRects).To(HaveLen(1))
		searchText := searchTextRects[0]
		var raw sdl.Event
		button := (*sdl.MouseButtonEvent)(unsafe.Pointer(&raw))
		button.Type, button.WindowID = sdl.EventMouseButtonDown, sdl.GetWindowID(window)
		button.X, button.Y = searchText.X+searchText.Width, searchText.Y+searchText.Height/2
		Expect(sdl.PushEvent(&raw)).To(BeTrue())
		pushText(sdl.EventTextInput)
		route(poll())
		Expect(d.router.Focused()).To(Equal(dropdown.SearchInput().ID()))
		active(true)
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeTrue(), "search focus must not discard the editor's queued commit")
		route(poll())
		Expect(d.searchableDropdownState.SearchText()).To(Equal("Alp"))
		expectGeometry("Alp", "Alp", len("Alp"))
		route(ui.Event{Type: ui.EventTextEditing, Text: "é ", EditStart: 1})
		expectGeometry("Alpé ", "Alpé ", len("Alpé"))
		Expect(d.searchableDropdownState.SearchText()).To(Equal("Alp"))
		route(ui.Event{Type: ui.EventTextEditing})
		press := func(keycode sdl.Keycode) {
			var raw sdl.Event
			key := (*sdl.KeyboardEvent)(unsafe.Pointer(&raw))
			key.Type, key.WindowID, key.Key = sdl.EventKeyDown, sdl.GetWindowID(window), keycode
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
			route(poll())
		}
		press(sdl.KeycodeBackspace)
		press(sdl.KeycodeEscape)
		active(false)
		Expect(d.router.Focused()).To(Equal(dropdownID))
		press(sdl.KeycodeReturn)
		active(true)
		Expect(d.searchableDropdownState.SearchText()).To(Equal("Al"))

		pushText(sdl.EventTextInput)
		Expect(d.router.SetDisabled(dropdown.SearchInput().ID(), true)).To(Succeed())
		route(ui.Event{})
		active(false)
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeFalse())
		Expect(d.router.SetDisabled(dropdown.SearchInput().ID(), false)).To(Succeed())
		route(ui.Event{})
		active(true)

		pushText(sdl.EventTextInput)
		route(ui.Event{Type: ui.EventPointerDown, Target: "password"})
		active(true)
		Expect(sdl.HasEvent(sdl.EventTextInput)).To(BeFalse(), "a different editor must not inherit the queued commit")
		pushText(sdl.EventTextEditing)
		Expect(poll()).To(BeZero())
		pushText(sdl.EventTextInput)
		route(poll())
		Expect(d.passwordState.Text()).To(Equal("lpexample"), "the pointer at X=0 places the caret before the first bullet")
	})

	It("cancels a tab press on native focus loss without blurring the tabs", func() {
		d := newRoutingDemo()
		d.layoutRouting(routingSizes[0])
		pointer := d.pointerForTab("collections")
		Expect(d.route(ui.Event{Type: ui.EventPointerDown, Pointer: pointer})).To(Succeed())
		Expect(d.tabs.StateMetadata().Active).To(BeTrue())
		Expect(d.routeNative(sdl3.EventResult{FocusLost: true, Redraw: true})).To(Succeed())
		Expect(d.router.Focused()).To(Equal(d.tabs.ID()))
		Expect(d.tabs.StateMetadata().Active).To(BeFalse())
		Expect(d.route(ui.Event{Type: ui.EventPointerUp, Pointer: pointer})).To(Succeed())
		Expect(d.tabState.Selected()).To(BeEmpty())

		d.clickThroughShell(pointer)
		Expect(d.tabState.Selected()).To(Equal(ui.ID("collections")))
	})

	It("blurs a text editor when keyboard routing changes its panel", func() {
		d := newRoutingDemo()
		d.tabState.Select("inputs")
		input := widget.NewInputBox("test-input", widget.NewTextState(), widget.DefaultStyle(), nil)
		Expect(d.router.Register(input)).To(Succeed())
		Expect(d.router.Focus(input.ID())).To(Succeed())
		Expect(d.route(ui.Event{Type: ui.EventKeyDown, Target: d.tabs.ID(), Key: "ArrowRight"})).To(Succeed())
		Expect(d.tabState.Selected()).To(Equal(ui.ID("typography")))
		Expect(d.router.Focused()).To(BeEmpty())
	})

	DescribeTable("keeps complete tab labels visible within the shell",
		func(size ui.Size) {
			d := newRoutingDemo()
			d.layoutRouting(size)
			d.routingTabGeometry()
		},
		Entry("at 640x480", routingSizes[0]),
		Entry("at 1024x720", routingSizes[1]),
	)

	DescribeTable("pointer selection through the real shell",
		func(size ui.Size) {
			d := newRoutingDemo()
			d.layoutRouting(size)
			for _, tab := range routingTabs {
				d.clickThroughShell(d.pointerForTab(tab.id))
				Expect(d.tabState.Selected()).To(Equal(tab.id), "tab %s at %v", tab.id, size)
			}
		},
		Entry("at 640x480", routingSizes[0]),
		Entry("at 1024x720", routingSizes[1]),
	)

	DescribeTable("paints and routes nested search through the real Dropdowns panel",
		func(size ui.Size, theme string) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
			d := &demo{}
			Expect(d.prepare(theme, "", "dropdowns")).To(Succeed())
			platform, err := sdl3.NewPlatform("demo dropdown routing", int32(size.Width), int32(size.Height))
			Expect(err).NotTo(HaveOccurred())
			defer func() { Expect(platform.Close()).To(Succeed()) }()
			d.platform = platform
			Expect(d.frame()).To(Succeed())
			Expect(d.viewport).To(Equal(size))

			paintedText := func(text string) (ui.PaintCommand, ui.Point) {
				Expect(d.frame()).To(Succeed())
				var matches []ui.PaintCommand
				for _, command := range d.paintCommands {
					if command.Type == ui.PaintText && command.Text == text {
						matches = append(matches, command)
					}
				}
				Expect(matches).To(HaveLen(1), "paint commands for %q", text)
				command := matches[0]
				Expect(command.Clip).NotTo(BeNil())
				clip := *command.Clip
				left, right := max(command.Rect.X, clip.X), min(command.Rect.X+command.Rect.Width, clip.X+clip.Width)
				top, bottom := max(command.Rect.Y, clip.Y), min(command.Rect.Y+command.Rect.Height, clip.Y+clip.Height)
				Expect(right).To(BeNumerically(">", left), "visible text width for %q", text)
				Expect(bottom).To(BeNumerically(">", top), "visible text height for %q", text)
				return command, ui.Point{X: (left + right) / 2, Y: (top + bottom) / 2}
			}
			clickText := func(text string) {
				_, pointer := paintedText(text)
				Expect((ui.Rect{Width: size.Width, Height: size.Height}).Contains(pointer)).To(BeTrue())
				for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
					Expect(d.routeNative(sdl3.EventResult{Event: ui.Event{Type: kind, Pointer: pointer}})).To(Succeed())
				}
			}

			// Use distinct selected labels to address the real headers by their paint.
			d.plainDropdownState.Select(1)      // Beta
			d.searchableDropdownState.Select(2) // Alpine
			clickText("Beta")
			Expect(d.plainDropdownState.Open()).To(BeTrue())
			clickText("Alpha")
			Expect(d.plainDropdownState.Selected()).To(BeZero())
			Expect(d.plainDropdownState.Open()).To(BeFalse())

			clickText("Alpine")
			Expect(d.searchableDropdownState.Open()).To(BeTrue())
			Expect(d.route(ui.Event{Type: ui.EventTextInput, Text: "Alp"})).To(Succeed())
			clickText("Alp")
			Expect(d.router.Focused()).To(Equal(ui.ID("searchable-dropdown-search")))
			Expect(d.router.TextInput()).To(Equal(ui.TextInputIntent{Owner: "searchable-dropdown", Mode: ui.TextInputText}))

			// The center click placed the caret inside the query. Append at the end.
			Expect(d.route(ui.Event{Type: ui.EventKeyDown, Key: "End"})).To(Succeed())
			longQuery := strings.Repeat("q", 600) + "QUERY"
			Expect(d.route(ui.Event{Type: ui.EventTextInput, Text: longQuery})).To(Succeed())
			command, _ := paintedText(strings.Repeat("q", 251) + "QUERY")
			Expect(command.Clip.Width).To(BeNumerically("<", command.Rect.Width))
			Expect(d.searchableDropdownState.SearchText()).To(Equal("Alp" + longQuery))

			// The production button callback must still be reachable while the menu is open.
			clickText("Switch theme")
			Expect(d.themeErr).NotTo(HaveOccurred())
			Expect(d.darkTheme).To(Equal(theme == "light"))
			Expect(d.searchableDropdownState.Open()).To(BeTrue())
			Expect(d.searchableDropdownState.SearchText()).To(Equal("Alp" + longQuery))

			d.searchableDropdownState.SetSearchText("")
			clickText("Beta")
			Expect(d.searchableDropdownState.Selected()).To(Equal(1))
			Expect(d.searchableDropdownState.Open()).To(BeFalse())
		},
		Entry("light at 640x480", routingSizes[0], "light"),
		Entry("dark at 640x480", routingSizes[0], "dark"),
		Entry("light at 1024x720", routingSizes[1], "light"),
		Entry("dark at 1024x720", routingSizes[1], "dark"),
	)

	DescribeTable("keyboard selection through normal focus routing",
		func(size ui.Size) {
			d := newRoutingDemo()
			d.layoutRouting(size)
			Expect(d.router.Focus(d.tabs.ID())).To(Succeed())
			for i := range routingTabs {
				Expect(d.route(ui.Event{Type: ui.EventKeyDown, Key: ui.Key("ArrowRight")})).To(Succeed())
				d.layoutRouting(size)
				Expect(d.tabState.Selected()).To(Equal(routingTabs[(i+1)%len(routingTabs)].id))
			}
		},
		Entry("at 640x480", routingSizes[0]),
		Entry("at 1024x720", routingSizes[1]),
	)
})
