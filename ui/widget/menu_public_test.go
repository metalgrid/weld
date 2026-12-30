package widget_test

import (
	"strconv"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Public menus and popovers", func() {
	const layerID ui.ID = "layer"
	frame := ui.Size{Width: 240, Height: 160}
	style := widget.DefaultStyle()
	style.Padding = 0

	paintFrame := func(element ui.Element) []ui.PaintCommand {
		ginkgo.GinkgoHelper()
		context := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
			return ui.Size{Width: 48, Height: 16}, nil
		}}
		Expect(element.Layout(context, ui.Constraints{Min: frame, Max: frame})).To(Equal(frame))
		paint := ui.NewPaintContext(ui.Point{})
		element.Paint(paint)
		return paint.Commands()
	}
	visibleText := func(commands []ui.PaintCommand) map[string]ui.Rect {
		text := make(map[string]ui.Rect)
		for _, command := range commands {
			if command.Type != ui.PaintText || command.Rect.Width <= 0 || command.Rect.Height <= 0 {
				continue
			}
			r := command.Rect
			if clip := command.RenderClip(); clip != nil &&
				(max(r.X, clip.X) >= min(r.X+r.Width, clip.X+clip.Width) ||
					max(r.Y, clip.Y) >= min(r.Y+r.Height, clip.Y+clip.Height)) {
				continue
			}
			text[command.Text] = r
		}
		return text
	}
	textCenter := func(text map[string]ui.Rect, caption string) ui.Point {
		ginkgo.GinkgoHelper()
		Expect(text).To(HaveKey(caption))
		r := text[caption]
		return ui.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
	}
	newRouter := func(root ui.Element) *ui.Router {
		ginkgo.GinkgoHelper()
		router := &ui.Router{}
		var register func(ui.Element)
		register = func(element ui.Element) {
			ginkgo.GinkgoHelper()
			Expect(router.Register(element)).To(Succeed())
			if provider, ok := element.(ui.InputChildrenProvider); ok {
				provider.InputChildren(func(child ui.Element, _ bool) bool {
					register(child)
					return true
				})
			}
		}
		register(root)
		return router
	}
	route := func(router *ui.Router, event ui.Event) bool {
		ginkgo.GinkgoHelper()
		handled, err := router.Route(event)
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	click := func(router *ui.Router, target ui.ID, point ui.Point) {
		ginkgo.GinkgoHelper()
		route(router, ui.Event{Type: ui.EventPointerDown, Target: target, Pointer: point})
		route(router, ui.Event{Type: ui.EventPointerUp, Target: target, Pointer: point})
	}

	ginkgo.It("paints a point-opened menu and closes it before executing a default-enabled item", func() {
		var handle *widget.OverlayHandle
		var executions int
		menu := widget.NewMenu("actions", style, widget.MenuItem{
			ID: "rename", Label: "Rename",
			Execute: func() {
				Expect(handle.Open()).To(BeFalse(), "the menu is already closed inside Execute")
				executions++
			},
		})
		Expect(menu.ID()).To(Equal(ui.ID("actions")))
		base := widget.NewLabel("base", "Document", style)
		host := widget.NewOverlayHost("host", base, widget.Overlay{ID: layerID, Content: menu, Context: true})
		Expect(visibleText(paintFrame(host))).NotTo(HaveKey("Rename"))

		var err error
		handle, err = host.ShowAt(layerID, ui.Point{X: 24, Y: 16})
		Expect(err).NotTo(HaveOccurred())
		Expect(handle.Open()).To(BeTrue())
		target := textCenter(visibleText(paintFrame(host)), "Rename")
		Expect(executions).To(BeZero())

		click(newRouter(host), host.ID(), target)
		Expect(executions).To(Equal(1))
		Expect(handle.Open()).To(BeFalse())
		Expect(visibleText(paintFrame(host))).NotTo(HaveKey("Rename"))
	})

	ginkgo.It("leaves the menu open when clicking a disabled item or the separator between items", func() {
		var executions []ui.ID
		menu := widget.NewMenu("actions", style,
			widget.MenuItem{
				ID: "cut", Label: "Cut",
				Enabled: func() bool { return false },
				Execute: func() { executions = append(executions, "cut") },
			},
			widget.MenuItem{
				ID: "divider", Label: "Not an action", Separator: true,
				Execute: func() { executions = append(executions, "divider") },
			},
			widget.MenuItem{
				ID: "copy", Label: "Copy", Execute: func() { executions = append(executions, "copy") },
			},
		)
		host := widget.NewOverlayHost("host", widget.NewLabel("base", "Document", style), widget.Overlay{ID: layerID, Content: menu})
		handle, err := host.ShowAt(layerID, ui.Point{X: 24, Y: 16})
		Expect(err).NotTo(HaveOccurred())
		text := visibleText(paintFrame(host))
		cut, copyItem := textCenter(text, "Cut"), textCenter(text, "Copy")
		Expect(text).NotTo(HaveKey("Not an action"))
		cutBottom := text["Cut"].Y + text["Cut"].Height
		copyTop := text["Copy"].Y
		Expect(cutBottom).To(BeNumerically("<", copyTop))
		router := newRouter(host)

		click(router, host.ID(), cut)
		Expect(executions).To(BeEmpty())
		Expect(handle.Open()).To(BeTrue())

		// Use the painted labels to locate the intervening band, not row sizes.
		click(router, host.ID(), ui.Point{X: cut.X, Y: (cutBottom + copyTop) / 2})
		Expect(executions).To(BeEmpty())
		Expect(handle.Open()).To(BeTrue())

		click(router, host.ID(), copyItem)
		Expect(executions).To(Equal([]ui.ID{"copy"}))
		Expect(handle.Open()).To(BeFalse())
	})

	ginkgo.It("dismisses a point-opened menu without clicking the button behind it", func() {
		var baseClicks, executions int
		base := widget.NewButton("base", "Document", style, func() { baseClicks++ })
		menu := widget.NewMenu("actions", style, widget.MenuItem{
			ID: "rename", Label: "Rename", Execute: func() { executions++ },
		})
		host := widget.NewOverlayHost("host", base, widget.Overlay{ID: layerID, Content: menu})
		router := newRouter(host)
		paintFrame(host)
		outside := ui.Point{X: 5, Y: 5}
		click(router, base.ID(), outside)
		Expect(baseClicks).To(Equal(1))

		handle, err := host.ShowAt(layerID, ui.Point{X: 120, Y: 80})
		Expect(err).NotTo(HaveOccurred())
		Expect(visibleText(paintFrame(host))).To(HaveKey("Rename"))
		Expect(route(router, ui.Event{Type: ui.EventPointerDown, Target: host.ID(), Pointer: outside})).To(BeTrue())
		// The standalone router takes explicit targets. After the menu closes,
		// the release is once again over the base button.
		releaseTarget := host.ID()
		if !handle.Open() {
			releaseTarget = base.ID()
		}
		route(router, ui.Event{Type: ui.EventPointerUp, Target: releaseTarget, Pointer: outside})
		Expect(handle.Open()).To(BeFalse())
		Expect(baseClicks).To(Equal(1))
		Expect(executions).To(BeZero())
		Expect(visibleText(paintFrame(host))).NotTo(HaveKey("Rename"))

		click(router, base.ID(), outside)
		Expect(baseClicks).To(Equal(2))
	})

	ginkgo.It("paints a styled popover and scrolls overflowing child content", func() {
		var rows []ui.Element
		for i := range 24 {
			caption := "Detail " + strconv.Itoa(i)
			rows = append(rows, widget.NewLabel(ui.ID(caption), caption, style))
		}
		panelStyle := style
		panelStyle.BackgroundColor = ui.Color{R: 12, G: 34, B: 56, A: 255}
		popover := widget.NewPopover("details", ui.NewColumn("rows", rows...), panelStyle)
		Expect(popover.ID()).To(Equal(ui.ID("details")))
		host := widget.NewOverlayHost("host", widget.NewLabel("base", "Document", style), widget.Overlay{ID: layerID, Content: popover})
		Expect(visibleText(paintFrame(host))).NotTo(HaveKey("Detail 0"))

		handle, err := host.Show(layerID)
		Expect(err).NotTo(HaveOccurred())
		commands := paintFrame(host)
		Expect(commands).To(ContainElement(Satisfy(func(cmd ui.PaintCommand) bool {
			return cmd.Type == ui.PaintRect && cmd.Color == panelStyle.BackgroundColor && cmd.Rect.Width > 0 && cmd.Rect.Height > 0
		})))
		text := visibleText(commands)
		Expect(text).NotTo(HaveKey("Detail 23"))
		pointer := textCenter(text, "Detail 0")
		Expect(route(newRouter(host), ui.Event{
			Type: ui.EventMouseWheel, Target: host.ID(), Pointer: pointer, Wheel: ui.Point{Y: -100},
		})).To(BeTrue())

		text = visibleText(paintFrame(host))
		Expect(text).To(HaveKey("Detail 23"))
		Expect(text).NotTo(HaveKey("Detail 0"))
		Expect(handle.Close()).To(BeTrue())
		Expect(visibleText(paintFrame(host))).NotTo(HaveKey("Detail 23"))
	})
})
