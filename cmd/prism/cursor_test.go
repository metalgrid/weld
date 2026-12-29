package main

import (
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type cursorPrismPlatform struct {
	*nativePlatform
	mouse  ui.Point
	inside bool
	cursor ui.Cursor
}

func (p *cursorPrismPlatform) MousePosition() (ui.Point, bool) { return p.mouse, p.inside }
func (p *cursorPrismPlatform) SetCursor(cursor ui.Cursor)      { p.cursor = cursor }

var _ = Describe("Prism cursor routing", func() {
	It("selects visible text and actionable hits and applies host CSS after a stationary reload", func() {
		dir := GinkgoT().TempDir()
		for _, name := range []string{"base.css", "light.css", "dark.css"} {
			data, err := os.ReadFile(filepath.Join(testThemeDir, name))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(dir, name), data, 0o600)).To(Succeed())
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		fake := &cursorPrismPlatform{
			nativePlatform: &nativePlatform{size: ui.Size{Width: defaultWidth, Height: defaultHeight}},
			inside:         true,
		}
		p := &prism{platform: fake, gallery: g}
		_, err = p.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())

		point := func(id ui.ID) ui.Point {
			h, ok := g.find(id)
			Expect(ok).To(BeTrue(), "expected hit for %s", id)
			return ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}
		}
		move := func(at ui.Point) {
			fake.mouse = at
			Expect(p.routeNative(sdl3.EventResult{
				Event: ui.Event{Type: ui.EventPointerMove, Pointer: at},
			})).To(Succeed())
		}

		fake.mouse = point("sample")
		Expect(p.routeNative(sdl3.EventResult{MouseEntered: true})).To(Succeed())
		Expect(fake.cursor).To(Equal(ui.CursorText))
		Expect(p.routeNative(sdl3.EventResult{MouseLeft: true})).To(Succeed())
		Expect(fake.cursor).To(Equal(ui.CursorDefault))
		Expect(p.dirty).To(BeFalse())
		Expect(g.hover).To(BeEmpty())
		Expect(fake.draws).To(Equal(1))

		Expect(p.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown, Pointer: point("sample")}})).To(Succeed())
		move(point("reload"))
		Expect(fake.cursor).To(Equal(ui.CursorText))
		Expect(p.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerUp, Pointer: point("reload")}})).To(Succeed())
		Expect(fake.cursor).To(Equal(ui.CursorPointer))
		move(ui.Point{X: 1, Y: 1})
		Expect(fake.cursor).To(Equal(ui.CursorDefault))

		move(point("tab-inputs"))
		Expect(fake.cursor).To(Equal(ui.CursorPointer))
		light := filepath.Join(dir, "light.css")
		data, err := os.ReadFile(light)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(light, append(data, []byte("\n.tab:hover { cursor: progress; } .slider:hover:active { cursor: grabbing; }\n")...), 0o600)).To(Succeed())
		Expect(p.routeNative(sdl3.EventResult{
			Event: ui.Event{Type: ui.EventKeyDown, Key: "F5"},
		})).To(Succeed())
		_, err = p.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(fake.cursor).To(Equal(ui.CursorProgress))
		g.hover = ""
		_, err = p.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(fake.cursor).To(Equal(ui.CursorProgress))
		at := point(level)
		Expect(p.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown, Pointer: at}})).To(Succeed())
		move(point("reload"))
		_, err = p.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(fake.cursor).To(Equal(ui.CursorGrabbing))
		Expect(p.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerUp, Pointer: fake.mouse}})).To(Succeed())
		Expect(fake.cursor).To(Equal(ui.CursorPointer))
	})

	It("ignores clipped content and leaves disabled controls and passive chrome on the arrow", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		view := galleryButtonView(g, nil, chromeMetrics)
		view.content = true
		g.body = rect(0, 40, 200, 200)
		view.actionButton(rect(10, 20, 120, 40), g.buttons[0], false)
		Expect(view.err).NotTo(HaveOccurred())
		Expect(g.CursorAt(ui.Point{X: 70, Y: 30})).To(Equal(ui.CursorDefault))
		Expect(g.CursorAt(ui.Point{X: 70, Y: 50})).To(Equal(ui.CursorPointer))

		view.actionButton(rect(10, 70, 120, 40), g.buttons[2], false)
		Expect(view.err).NotTo(HaveOccurred())
		Expect(g.CursorAt(ui.Point{X: 70, Y: 90})).To(Equal(ui.CursorDefault))
		Expect(g.CursorAt(ui.Point{X: 1, Y: 1})).To(Equal(ui.CursorDefault))
	})
})
