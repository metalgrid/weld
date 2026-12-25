package main

import (
	"runtime"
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

func newRoutingDemo() *demo {
	d := &demo{tabState: widget.NewTabState(), themeState: widget.NewThemeState()}
	Expect(d.themeState.SetTheme(widget.PrismLight)).To(Succeed())
	items := make([]widget.TabItem, len(routingTabs))
	for i, tab := range routingTabs {
		items[i] = widget.TabItem{ID: tab.id, Label: tab.label}
	}
	style := widget.DefaultStyle()
	d.tabs = widget.NewTabs(ui.ID("tabs"), items, d.tabState, style, nil)
	d.content = d.chromePanel(d.tabs, style)
	d.elements = append(d.elements, d.content, d.tabs)
	for _, element := range d.elements {
		Expect(d.router.Register(element)).To(Succeed())
	}
	return d
}

func (d *demo) layoutRouting(size ui.Size) {
	d.viewport = size
	layoutContext := d.themeState.LayoutContext(&ui.LayoutContext{})
	constraints := ui.Constraints{Min: size, Max: size}
	_, err := d.content.Layout(layoutContext, constraints)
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
		d := newRoutingDemo()
		start := len(d.elements)
		style := widget.DefaultStyle()
		d.inputsPanel(style)
		d.dropdownsPanel(style)
		for _, element := range d.elements[start:] {
			Expect(d.router.Register(element)).To(Succeed())
		}
		platform, err := sdl3.NewPlatform("demo text routing", 640, 480)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(platform.Close()).To(Succeed()) }()
		d.platform = platform
		windows := sdl.GetWindows()
		Expect(windows).To(HaveLen(1))
		window := windows[0]
		active := func(want bool) { Expect(sdl.TextInputActive(window)).To(Equal(want)) }
		focusWindow := func(typ sdl.EventType) {
			sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
			var raw sdl.Event
			focus := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
			focus.Type, focus.WindowID = typ, sdl.GetWindowID(window)
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
			event, ok := platform.PollEvent()
			Expect(ok).To(BeTrue())
			Expect(d.route(event)).To(Succeed())
		}
		route := func(event ui.Event) { Expect(d.route(event)).To(Succeed()) }

		focusWindow(sdl.EventWindowFocusGained)
		active(false)
		route(ui.Event{Type: ui.EventPointerDown, Target: "input"})
		active(true)
		route(ui.Event{Type: ui.EventTextInput, Text: "日本"})
		route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})
		Expect(d.inputState.Text()).To(Equal("日"))
		focusWindow(sdl.EventWindowFocusLost)
		active(false)
		Expect(d.router.Focused()).To(Equal(ui.ID("input")))
		focusWindow(sdl.EventWindowFocusGained)
		active(true)
		Expect(d.router.SetDisabled("input", true)).To(Succeed())
		route(ui.Event{})
		active(false)

		route(ui.Event{Type: ui.EventPointerDown, Target: "password"})
		active(true)
		Expect(d.router.TextInput().Mode).To(Equal(ui.TextInputPassword))
		route(ui.Event{Type: ui.EventTextEditing, Text: "preedit"})
		Expect(d.passwordState.Text()).To(BeEmpty())
		route(ui.Event{Type: ui.EventTextInput, Text: "example"})
		Expect(d.passwordState.Text()).To(Equal("example"))
		route(ui.Event{Type: ui.EventPointerDown, Target: "input-label"})
		active(false)

		for _, id := range []ui.ID{"plain-dropdown", "searchable-dropdown"} {
			route(ui.Event{Type: ui.EventPointerDown, Target: id})
			active(false)
			route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})
			active(id == "searchable-dropdown")
		}
		Expect(d.router.Focus("searchable-dropdown-search")).To(Succeed())
		route(ui.Event{})
		active(true)
		route(ui.Event{Type: ui.EventTextInput, Text: "Alp"})
		route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})
		route(ui.Event{Type: ui.EventKeyDown, Key: "Escape"})
		active(false)
		Expect(d.searchableDropdownState.SearchText()).To(Equal("Al"))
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
