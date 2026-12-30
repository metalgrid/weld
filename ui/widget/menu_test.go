package widget

import (
	"strconv"
	"strings"
	"testing/fstest"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Menu", func() {
	const layerID = "menu-layer"
	var menu *Menu
	var host *OverlayHost
	var handle *OverlayHandle
	var router ui.Router
	var style Style
	var size ui.Size

	ginkgo.BeforeEach(func() {
		router = ui.Router{}
		style = DefaultStyle()
		style.Padding = 2
		size = ui.Size{Width: 140, Height: 100}
	})

	open := func() {
		ginkgo.GinkgoHelper()
		var err error
		handle, err = host.ShowAt(layerID, ui.Point{})
		Expect(err).NotTo(HaveOccurred())
		Expect(router.Focus(menu.ID())).To(Succeed())
	}
	mount := func(items ...MenuItem) {
		ginkgo.GinkgoHelper()
		menu = NewMenu("menu", style, items...)
		host = NewOverlayHost("host", nil, Overlay{ID: layerID, Content: menu})
		Expect(router.Register(host)).To(Succeed())
		Expect(router.Register(menu)).To(Succeed())
		open()
	}
	layout := func() {
		ginkgo.GinkgoHelper()
		Expect(host.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
		_ = hostPaintCommands(host)
	}
	point := func(index int) ui.Point {
		ginkgo.GinkgoHelper()
		r := menu.rowRect(index)
		Expect(r).NotTo(BeZero())
		return ui.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
	}
	send := func(event ui.Event) bool {
		ginkgo.GinkgoHelper()
		handled, err := router.Route(event)
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	key := func(k ui.Key) bool {
		ginkgo.GinkgoHelper()
		return send(ui.Event{Type: ui.EventKeyDown, Key: k})
	}
	pointer := func(kind ui.EventType, index int) {
		ginkgo.GinkgoHelper()
		send(ui.Event{Type: kind, Target: host.ID(), Pointer: point(index)})
	}

	ginkgo.It("highlights on hover and activates only a matching press and release", func() {
		style.Margin = ui.Edges{Left: 5, Top: 7}
		var executed []string
		mount(
			MenuItem{Label: "Cut", Execute: func() { executed = append(executed, "Cut") }},
			MenuItem{Label: "Copy", Execute: func() {
				Expect(handle.Open()).To(BeFalse())
				executed = append(executed, "Copy")
			}},
		)
		layout()
		Expect(menu.TabStop()).To(BeTrue())
		Expect(menu.StyleMetadata().Type).To(Equal("menu"))
		pointer(ui.EventPointerMove, 1)
		Expect(menu.active).To(Equal(1))
		Expect(hostPaintCommands(menu)).To(ContainElement(HaveField("Color", style.SelectionColor)))
		pointer(ui.EventPointerUp, 1)
		pointer(ui.EventPointerDown, 0)
		pointer(ui.EventPointerUp, 1)
		pointer(ui.EventPointerDown, 1)
		Expect(send(ui.Event{Type: ui.EventPointerCancel})).To(BeTrue())
		pointer(ui.EventPointerUp, 1)
		Expect(executed).To(BeEmpty())
		Expect(handle.Open()).To(BeTrue())
		pointer(ui.EventPointerDown, 1)
		pointer(ui.EventPointerUp, 1)
		Expect(executed).To(Equal([]string{"Copy"}))
	})

	ginkgo.It("skips separators and dynamically disabled actions and leaves Escape to the window", func() {
		var executions int
		enabled := true
		mount(
			MenuItem{Label: "First", Enabled: func() bool { return enabled }, Execute: func() { executions++ }},
			MenuItem{Separator: true, Label: "not a label", Enabled: func() bool {
				ginkgo.Fail("separators must not evaluate Enabled")
				return true
			}},
			MenuItem{Label: "Disabled", Enabled: func() bool { return false }, Execute: func() { ginkgo.Fail("activated a disabled item") }},
			MenuItem{Label: "Last", Execute: func() { executions += 10 }},
		)
		layout()
		commands := hostPaintCommands(menu)
		Expect(commands).NotTo(ContainElement(HaveField("Text", "not a label")))
		disabledColor := style.TextColor
		disabledColor.A /= 2
		Expect(commands).To(ContainElement(And(HaveField("Text", "Disabled"), HaveField("Color", disabledColor))))
		for _, index := range []int{1, 2} {
			pointer(ui.EventPointerDown, index)
			pointer(ui.EventPointerUp, index)
			Expect(handle.Open()).To(BeTrue())
		}
		Expect(key("ArrowDown")).To(BeTrue())
		Expect(menu.active).To(Equal(0))
		Expect(key("ArrowDown")).To(BeTrue())
		Expect(menu.active).To(Equal(3))
		Expect(key("ArrowUp")).To(BeTrue())
		Expect(menu.active).To(Equal(0))
		Expect(key("End")).To(BeTrue())
		Expect(menu.active).To(Equal(3))
		Expect(key("Home")).To(BeTrue())
		Expect(menu.active).To(Equal(0))
		Expect(key("Escape")).To(BeFalse())
		enabled = false
		Expect(key("Space")).To(BeTrue())
		Expect(executions).To(BeZero())
		Expect(handle.Open()).To(BeTrue())
		Expect(key("Home")).To(BeTrue())
		Expect(menu.active).To(Equal(3))
		Expect(key("Enter")).To(BeTrue())
		Expect(executions).To(Equal(10))
		Expect(handle.Open()).To(BeFalse())
	})

	ginkgo.It("does not activate a stale selection when Enabled closes and reopens the menu", func() {
		var executions int
		var check func()
		mount(MenuItem{Label: "Rename", Execute: func() { executions++ }, Enabled: func() bool {
			if check != nil {
				check()
			}
			return true
		}})
		layout()
		old := handle
		pointer(ui.EventPointerDown, 0)
		check = func() {
			Expect(old.Close()).To(BeTrue())
			open()
		}
		pointer(ui.EventPointerUp, 0)
		Expect(old.Open()).To(BeFalse())
		Expect(handle.Open()).To(BeTrue())
		Expect(menu.active).To(Equal(-1))
		Expect(menu.pressed).To(Equal(-1))
		Expect(executions).To(BeZero())
		check = nil
		layout()
		pointer(ui.EventPointerUp, 0)
		Expect(executions).To(BeZero())
	})

	ginkgo.It("keeps wheel and keyboard movement inside the viewport and resets on reopen", func() {
		size.Height = 45
		var items []MenuItem
		for i := range 12 {
			items = append(items, MenuItem{Label: "Row " + strconv.Itoa(i)})
		}
		mount(items...)
		layout()
		last := len(items) - 1
		Expect(menu.rowRect(last)).To(BeZero())
		Expect(send(ui.Event{Type: ui.EventMouseWheel, Target: host.ID(), Pointer: point(0), Wheel: ui.Point{Y: -100}})).To(BeTrue())
		Expect(menu.rowRect(0)).To(BeZero())
		Expect(menu.rowRect(last)).NotTo(BeZero())
		Expect(key("Home")).To(BeTrue())
		Expect(menu.scroll.Offset()).To(BeZero())
		Expect(key("End")).To(BeTrue())
		Expect(menu.active).To(Equal(last))
		Expect(menu.rowRect(last).Height).To(Equal(menu.rowBox(last).Height))
		Expect(handle.Close()).To(BeTrue())
		open()
		layout()
		Expect(menu.active).To(Equal(-1))
		Expect(menu.scroll.Offset()).To(BeZero())
		Expect(menu.rowRect(last)).To(BeZero())
	})

	ginkgo.It("reveals the keyboard selection when the viewport shrinks", func() {
		var executions int
		mount(MenuItem{Label: "First"}, MenuItem{Label: "Middle"}, MenuItem{Label: "Last", Execute: func() { executions++ }})
		layout()
		last := len(menu.items) - 1
		Expect(key("End")).To(BeTrue())
		Expect(menu.rowRect(last)).NotTo(BeZero())
		rowHeight := menu.rowBox(last).Height
		size.Height = rowHeight
		layout()
		Expect(menu.active).To(Equal(last))
		Expect(menu.rowRect(last).Height).To(Equal(rowHeight))
		size.Height = 0
		layout()
		Expect(key("Enter")).To(BeTrue())
		Expect(executions).To(BeZero())
		size.Height = rowHeight
		layout()
		Expect(menu.rowRect(last).Height).To(Equal(rowHeight))
		Expect(key("Enter")).To(BeTrue())
		Expect(executions).To(Equal(1))
	})

	ginkgo.It("clears the keyboard selection only when wheel scrolling hides it", func() {
		size.Height = 45
		var executions int
		mount(MenuItem{Label: "First", Execute: func() { executions++ }}, MenuItem{Label: "Middle"}, MenuItem{Label: "Last"})
		layout()
		Expect(key("Home")).To(BeTrue())
		wheel := func(y float32) {
			Expect(send(ui.Event{Type: ui.EventMouseWheel, Target: host.ID(), Pointer: point(0), Wheel: ui.Point{Y: y}})).To(BeTrue())
		}
		wheel(-0.1)
		Expect(menu.rowRect(0).Height).To(BeNumerically("<", menu.rowBox(0).Height))
		Expect(menu.active).To(Equal(0))
		wheel(-100)
		Expect(menu.rowRect(0)).To(BeZero())
		Expect(menu.active).To(Equal(-1))
		Expect(key("Enter")).To(BeTrue())
		Expect(executions).To(BeZero())
		Expect(handle.Open()).To(BeTrue())
	})

	ginkgo.It("resolves host and row-part cursors without calling Enabled", func() {
		var checks int
		style.Margin = ui.Edges{Left: 5, Top: 7}
		mount(MenuItem{Label: "First"}, MenuItem{Separator: true}, MenuItem{Label: "Disabled", Enabled: func() bool {
			checks++
			return false
		}})
		files := fstest.MapFS{
			"base.css": {Data: []byte(`
				menu:hover { cursor: grab; }
				menu::part(selection) { cursor: grabbing; }
				menu::part(separator) { cursor: progress; }
				menu::part(disabled) { cursor: not-allowed; }
			`)},
			"light.css": {},
			"dark.css":  {},
		}
		Expect(LoadThemeFS(files, "base.css", "light.css", "dark.css", menu)).Error().NotTo(HaveOccurred())
		layout()
		Expect(key("Home")).To(BeTrue())
		before := checks
		Expect(host.CursorAt(point(0))).To(Equal(ui.CursorGrabbing))
		Expect(host.CursorAt(point(1))).To(Equal(ui.CursorProgress))
		Expect(host.CursorAt(point(2))).To(Equal(ui.CursorNotAllowed))
		Expect(checks).To(Equal(before))
		Expect(host.CursorAt(ui.Point{})).To(Equal(ui.CursorDefault))
		Expect(handle.Close()).To(BeTrue())
		open()
		layout()
		Expect(host.CursorAt(point(0))).To(Equal(ui.CursorGrab))
	})

	ginkgo.DescribeTable("includes the ellipsis in its 256-byte measurement budget", func(label string, width float32) {
		style.Padding = 0
		mount(MenuItem{Label: label})
		ctx := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			Expect(len(text)).To(BeNumerically("<=", 256))
			Expect(utf8.ValidString(text)).To(BeTrue())
			Expect(text).NotTo(ContainSubstring("\n"))
			return ui.Size{Width: float32(utf8.RuneCountInString(text)), Height: 8}, nil
		}}
		Expect(menu.Layout(ctx, ui.Constraints{Max: ui.Size{Width: width, Height: 10}})).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(menu)).To(ContainElement(HaveField("Text", strings.Repeat("a", 253)+"…")))
	},
		ginkgo.Entry("when a newline ends the label at the byte limit", strings.Repeat("a", 255)+"\n", float32(256)),
		ginkgo.Entry("when the full label only just exceeds the width", strings.Repeat("a", 256), float32(255)),
	)

	ginkgo.It("bounds text measurement, painted captions, and hit geometry", func() {
		size = ui.Size{Width: 28, Height: 5}
		mount(MenuItem{Label: strings.Repeat("界", 1000)}, MenuItem{Label: "hidden"})
		ctx := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			Expect(len(text)).To(BeNumerically("<=", 256))
			Expect(utf8.ValidString(text)).To(BeTrue())
			return ui.Size{Width: float32(utf8.RuneCountInString(text) * 4), Height: 8}, nil
		}}
		Expect(menu.Layout(ctx, ui.Constraints{Max: size})).To(Equal(size))
		r := menu.rowRect(0)
		Expect(r.Height).To(Equal(size.Height))
		Expect(menu.rowRect(1)).To(BeZero())
		Expect(menu.rowAt(ui.Point{X: 1, Y: size.Height})).To(Equal(-1))
		var captions []ui.PaintCommand
		for _, command := range hostPaintCommands(menu) {
			if command.Type == ui.PaintText {
				captions = append(captions, command)
			}
		}
		Expect(captions).To(HaveLen(1))
		Expect(captions[0].Text).To(HaveSuffix("…"))
		Expect(captions[0].Rect.Width).To(BeNumerically("<=", size.Width))
		Expect(captions[0].RenderClip()).NotTo(BeNil())
		Expect(captions[0].RenderClip().Height).To(BeNumerically("<=", size.Height))
	})
})
