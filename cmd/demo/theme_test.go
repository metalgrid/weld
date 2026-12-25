package main

import (
	"encoding/json/v2"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Demo file theme", func() {
	paintedText := func(d *demo) map[string]ui.PaintCommand {
		GinkgoHelper()
		frame, err := d.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(frame.Presented).To(BeTrue())
		text := make(map[string]ui.PaintCommand)
		for _, command := range d.paintCommands {
			if command.Type == ui.PaintText {
				text[command.Text] = command
			}
		}
		return text
	}
	newDemo := func() *demo {
		return &demo{platform: &loopPlatform{viewport: ui.Size{Width: 1024, Height: 720}}}
	}
	write := func(dir, name, source string) {
		GinkgoHelper()
		Expect(os.WriteFile(filepath.Join(dir, name+".css"), []byte(source), 0o600)).To(Succeed())
	}

	DescribeTable("loads the default file palette from the package directory",
		func(name string, ink, background ui.Color) {
			d := newDemo()
			Expect(d.prepare(name, "", "gallery")).To(Succeed())
			painted := paintedText(d)
			Expect(painted["Reference controls"].Color).To(Equal(ink))
			Expect(painted["Prism — Widget gallery"].Color).To(Equal(ink))
			clear, err := d.windowClear()
			Expect(err).NotTo(HaveOccurred())
			Expect(clear).To(Equal(background))
		},
		Entry("light", "light", ui.Color{R: 24, G: 32, B: 48, A: 255}, ui.Color{R: 224, G: 235, B: 250, A: 255}),
		Entry("dark", "dark", ui.Color{R: 238, G: 242, B: 255, A: 255}, ui.Color{R: 23, G: 32, B: 46, A: 255}),
	)

	DescribeTable("preserves geometry and every paint command for all Gallery controls",
		func(name string) {
			// These frames were recorded from the old stylesheet-based reference at e967495.
			data, err := os.ReadFile(filepath.Join("testdata", "gallery-"+name+".json"))
			Expect(err).NotTo(HaveOccurred())
			var expected map[string]struct {
				Size     ui.Size
				Commands []ui.PaintCommand
			}
			Expect(json.Unmarshal(data, &expected, json.RejectUnknownMembers(true))).To(Succeed())

			d := newDemo()
			Expect(d.prepare(name, "", "gallery")).To(Succeed())
			controls := make(map[ui.ID]ui.Element)
			for _, element := range d.elements {
				controls[element.ID()] = element
			}
			compare := func(id ui.ID, snapshot string, constraints ui.Constraints) {
				GinkgoHelper()
				control := controls[id]
				Expect(control).NotTo(BeNil(), "missing Gallery control %s", id)
				Expect(expected).To(HaveKey(snapshot))
				want := expected[snapshot]
				size, err := control.Layout(nil, constraints)
				Expect(err).NotTo(HaveOccurred())
				Expect(size).To(Equal(want.Size), "%s layout at %v", snapshot, constraints)
				paint := ui.NewPaintContext(ui.Point{})
				control.Paint(paint)
				Expect(paint.Commands()).To(Equal(want.Commands), "%s paint at %v", snapshot, constraints)
			}
			for _, id := range []ui.ID{"gallery-label", "gallery-slider", "gallery-switch", "gallery-progress", "gallery-table"} {
				compare(id, string(id), ui.Constraints{Max: ui.Size{Width: 400, Height: 160}})
			}
			for _, choice := range []struct {
				name    string
				checked bool
			}{{"unchecked", false}, {"checked", true}} {
				d.gallerySwitchState.SetChecked(choice.checked)
				for _, state := range []ui.StateMetadata{
					{}, {Hover: true, Focus: true, Active: true}, {Disabled: true},
				} {
					// The recorded frames did not change across these interaction states.
					controls["gallery-switch"].(*widget.Switch).SetStateMetadata(state)
					narrow := ui.Size{Width: 220, Height: 300}
					wide := ui.Size{Width: 800, Height: 600}
					compare("gallery-panel", "panel-"+choice.name+"-narrow", ui.Constraints{Min: narrow, Max: narrow})
					compare("gallery-panel", "panel-"+choice.name+"-wide", ui.Constraints{Min: wide, Max: wide})
				}
			}
		},
		Entry("light", "light"),
		Entry("dark", "dark"),
	)

	It("rejects a missing explicit directory instead of loading the defaults", func() {
		d := newDemo()
		dir := filepath.Join(GinkgoT().TempDir(), "missing")
		Expect(d.prepare("light", dir, "gallery")).To(MatchError(And(
			ContainSubstring(dir), ContainSubstring("base.css"),
		)))
	})

	It("uses the precompiled compact hosts below 800px without replacing routed labels", func() {
		dir := GinkgoT().TempDir()
		write(dir, "base", `
#chrome-layouts { font-size: 19px; }
label.compact-sidebar { font-size: 11px; }
#chrome-layouts-compact:disabled { color: #fedcba; }
`)
		write(dir, "light", `#chrome-layouts-compact { color: #123456; }`)
		write(dir, "dark", `#chrome-layouts-compact { color: #abcdef; }`)
		platform := &loopPlatform{viewport: ui.Size{Width: 1024, Height: 720}}
		d := &demo{platform: platform}
		Expect(d.prepare("light", dir, "buttons")).To(Succeed())
		Expect(paintedText(d)["Layouts"].FontSize).To(Equal(float32(19)))
		wide := d.shell.rects["chrome-layouts"]
		Expect(wide.Width).To(BeNumerically(">", 0))

		resize := func(width float32) ui.PaintCommand {
			GinkgoHelper()
			platform.viewport.Width = width
			Expect(d.routeNative(sdl3.EventResult{GeometryChanged: true})).To(Succeed())
			Expect(d.dirty).To(BeTrue())
			Expect(d.hitLayoutDirty).To(BeTrue())
			painted := paintedText(d)["Layouts"]
			Expect(d.shell.rects).To(HaveKey(ui.ID("chrome-layouts")))
			Expect(d.shell.rects).NotTo(HaveKey(ui.ID("chrome-layouts-compact")))
			return painted
		}

		Expect(os.Remove(filepath.Join(dir, "base.css"))).To(Succeed())
		Expect(resize(799).Color).To(Equal(ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 255}))
		Expect(d.setTheme(true)).To(Succeed())
		compact := paintedText(d)["Layouts"]
		Expect(compact.FontSize).To(Equal(float32(11)))
		Expect(compact.Color).To(Equal(ui.Color{R: 0xab, G: 0xcd, B: 0xef, A: 255}))
		Expect(d.shell.rects["chrome-layouts"].Width).To(BeNumerically("<", wide.Width))
		Expect(d.router.SetDisabled("chrome-layouts", true)).To(Succeed())
		Expect(paintedText(d)["Layouts"].Color).To(Equal(ui.Color{R: 0xfe, G: 0xdc, B: 0xba, A: 255}))
		Expect(resize(800).FontSize).To(Equal(float32(19)))
		Expect(d.shell.rects["chrome-layouts"]).To(Equal(wide))
		Expect(resize(640).FontSize).To(Equal(float32(11)))

		write(dir, "base", `label.compact-sidebar { font-size: 13px; }`)
		Expect(d.route(ui.Event{Type: ui.EventKeyDown, Key: "F5"})).To(Succeed())
		Expect(d.themeErr).NotTo(HaveOccurred())
		Expect(paintedText(d)["Layouts"].FontSize).To(Equal(float32(13)))
	})

	It("reloads CSS across all tabs on SDL F5 and rejects a bad inactive palette", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		platform, err := sdl3.NewPlatform("Demo F5 reload", 1024, 900)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(platform.Close()).To(Succeed()) }()
		windows := sdl.GetWindows()
		Expect(windows).To(HaveLen(1))
		dir := GinkgoT().TempDir()
		write(dir, "base", `
button.primary, #radios, #list, #tree, #input, #font, #size, #theme-switch,
#plain-dropdown, #searchable-dropdown, #gallery-label, #tabs,
#preview, #chrome-title, #chrome-status, #chrome-count, #chrome-minimize,
#chrome-maximize, #chrome-close, #chrome-search, #chrome-menu, #chrome-settings {
  color: var(--ink);
}
#searchable-dropdown-search { color: #ff0000; }
`)
		write(dir, "light", `:root { --ink: #123456; }`)
		write(dir, "dark", `:root { --ink: #abcdef; }`)
		light := ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 255}
		dark := ui.Color{R: 0xab, G: 0xcd, B: 0xef, A: 255}
		updated := ui.Color{R: 0x21, G: 0x43, B: 0x65, A: 255}
		d := &demo{platform: platform}
		Expect(d.prepare("dark", dir, "gallery")).To(Succeed())
		d.inputState.SetText("preserved input")
		d.plainDropdownState.Select(1)
		d.searchableDropdownState.Select(2)
		d.searchableDropdownState.SetOpen(true)
		d.searchableDropdownState.SetSearchText("Alp")
		expectTabs := func(color ui.Color) {
			GinkgoHelper()
			selected := d.tabState.Selected()
			defer d.tabState.Select(selected)
			for _, tab := range []struct {
				id   ui.ID
				text []string
			}{
				{"buttons", []string{"Increment", "One", "Two"}},
				{"collections", []string{"Item 1", "Root"}},
				{"inputs", []string{"preserved input"}},
				{"typography", []string{"Go Regular", "16 pt"}},
				{"dropdowns", []string{"Switch theme", "Beta", "Alpine", "Alp"}},
				{"gallery", []string{"Reference controls"}},
			} {
				d.tabState.Select(tab.id)
				painted := paintedText(d)
				for _, label := range append(tab.text, "Buttons") {
					Expect(painted).To(HaveKey(label), "tab %s", tab.id)
					Expect(painted[label].Color).To(Equal(color), "tab %s, text %q", tab.id, label)
				}
				for _, label := range []string{"Prism — Widget gallery", "Ready", "6 items"} {
					Expect(painted[label].Color).To(Equal(color), "shell text %q", label)
				}
				for _, glyph := range []rune{icons.IconMinimize, icons.IconMaximize, icons.IconClose, icons.IconSearch, icons.IconMenu, icons.IconSettings} {
					icon := painted[string(glyph)]
					Expect(icon.Color).To(Equal(color), "icon %U", glyph)
					Expect(icon.FontPath).To(Equal(icons.FontIdentifier), "icon %U", glyph)
				}
				if tab.id == "typography" {
					preview := painted["Live preview"]
					Expect(preview.Color).To(Equal(color))
					Expect(preview.FontPath).To(Equal(sdl3.GoRegularFontIdentifier))
					Expect(preview.FontSize).To(BeNumerically("==", 16))
				}
			}
		}
		expectClear := func(want color.RGBA) {
			GinkgoHelper()
			frame, err := d.drawFrame(true)
			Expect(err).NotTo(HaveOccurred())
			Expect(frame.Screenshot).NotTo(BeNil())
			Expect(frame.Screenshot.RGBAAt(0, 0)).To(Equal(want))
		}
		expectTabs(dark)
		expectClear(color.RGBA{R: 24, G: 28, B: 36, A: 255})
		Expect(d.router.Focus("gallery-slider")).To(Succeed())
		Expect(d.route(ui.Event{Type: ui.EventKeyDown, Key: "End"})).To(Succeed())
		Expect(d.router.Focus("gallery-switch")).To(Succeed())
		Expect(d.route(ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(Succeed())
		expectState := func() {
			GinkgoHelper()
			Expect(d.gallerySliderState.Value()).To(BeNumerically("==", 100))
			Expect(d.gallerySwitchState.Checked()).To(BeTrue())
			Expect(d.inputState.Text()).To(Equal("preserved input"))
			Expect(d.searchableDropdownState.Open()).To(BeTrue())
			Expect(d.searchableDropdownState.SearchText()).To(Equal("Alp"))
			Expect(d.tabState.Selected()).To(Equal(ui.ID("gallery")))
			Expect(d.router.Focused()).To(Equal(ui.ID("gallery-switch")))
		}
		reload := func() {
			GinkgoHelper()
			var raw sdl.Event
			key := (*sdl.KeyboardEvent)(unsafe.Pointer(&raw))
			key.Type, key.WindowID = sdl.EventKeyDown, sdl.GetWindowID(windows[0])
			key.Key, key.Scancode, key.Down = sdl.KeycodeF5, sdl.ScancodeF5, true
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
			d.dirty = false
			deadline := time.Now().Add(time.Second)
			for remaining := time.Until(deadline); remaining > 0; remaining = time.Until(deadline) {
				result, ok, err := platform.WaitEventTimeout(remaining)
				Expect(err).NotTo(HaveOccurred())
				if !ok {
					break
				}
				if result.Event.Type == ui.EventKeyDown {
					Expect(result.Event.Key).To(Equal(ui.Key("F5")))
					Expect(d.routeNative(result)).To(Succeed())
					Expect(d.dirty).To(BeTrue())
					return
				}
				Expect(d.routeNative(result)).To(Succeed())
			}
			Fail("SDL did not deliver the queued F5 key-down")
		}

		reloadWithPreedit := func(color ui.Color) {
			GinkgoHelper()
			d.tabState.Select("inputs")
			Expect(d.router.Focus("input")).To(Succeed())
			Expect(d.route(ui.Event{Type: ui.EventTextEditing, Text: "preedit"})).To(Succeed())
			intent := d.router.TextInput()
			Expect(intent.Owner).To(Equal(ui.ID("input")))
			reload()
			Expect(d.tabState.Selected()).To(Equal(ui.ID("inputs")))
			Expect(d.router.Focused()).To(Equal(ui.ID("input")))
			Expect(d.router.TextInput()).To(Equal(intent))
			painted := paintedText(d)
			Expect(painted).To(HaveKey("preserved inputpreedit"))
			Expect(painted["preserved inputpreedit"].Color).To(Equal(color))
			Expect(d.route(ui.Event{Type: ui.EventTextEditing})).To(Succeed())
			d.tabState.Select("gallery")
			Expect(d.router.Focus("gallery-switch")).To(Succeed())
		}

		// A bad inactive palette must prevent publication of either edit.
		write(dir, "dark", `:root { --ink: #214365; } #demo-window { background-color: #37577980; }`)
		write(dir, "light", `:root { --ink: not-a-color; }`)
		reloadWithPreedit(dark)
		Expect(d.themeErr).To(MatchError(And(ContainSubstring("reload file theme"), ContainSubstring("light"))))
		expectTabs(dark)
		expectClear(color.RGBA{R: 24, G: 28, B: 36, A: 255})
		expectState()

		write(dir, "light", `:root { --ink: #123456; }`)
		reloadWithPreedit(updated)
		Expect(d.themeErr).NotTo(HaveOccurred())
		expectTabs(updated)
		expectClear(color.RGBA{R: 0x37, G: 0x57, B: 0x79, A: 255})
		expectState()

		// The smoke reset uses the same palette switch as the interactive toggle.
		Expect(d.setTheme(false)).To(Succeed())
		expectTabs(light)
		expectClear(color.RGBA{R: 24, G: 28, B: 36, A: 255})
		expectState()

		// Switch theme in Dropdowns without rereading (now missing) CSS files.
		Expect(os.Remove(filepath.Join(dir, "dark.css"))).To(Succeed())
		d.tabState.Select("dropdowns")
		_, err = d.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(d.click("theme-switch", ui.Point{X: 10, Y: 10})).To(Succeed())
		Expect(d.themeErr).NotTo(HaveOccurred())
		Expect(d.tabState.Selected()).To(Equal(ui.ID("dropdowns")))
		expectClear(color.RGBA{R: 0x37, G: 0x57, B: 0x79, A: 255})
		d.tabState.Select("gallery")
		Expect(d.router.Focus("gallery-switch")).To(Succeed())
		expectTabs(updated)
		expectState()

		d.tabState.Select("typography")
		for _, picker := range []ui.ID{"font", "size"} {
			Expect(d.route(ui.Event{Type: ui.EventKeyDown, Target: picker, Key: "ArrowDown"})).To(Succeed())
		}
		painted := paintedText(d)
		Expect(painted["Go Mono"].Color).To(Equal(updated))
		Expect(painted["24 pt"].Color).To(Equal(updated))
		preview := painted["Live preview"]
		Expect(preview.FontPath).To(Equal(sdl3.GoMonoFontIdentifier))
		Expect(preview.FontSize).To(BeNumerically("==", 24))
		Expect(preview.Color).To(Equal(updated))

		write(dir, "dark", `:root { --ink: #124578; }`)
		reload()
		Expect(d.themeErr).NotTo(HaveOccurred())
		preview = paintedText(d)["Live preview"]
		Expect(preview.FontPath).To(Equal(sdl3.GoMonoFontIdentifier))
		Expect(preview.FontSize).To(BeNumerically("==", 24))
		Expect(preview.Color).To(Equal(ui.Color{R: 0x12, G: 0x45, B: 0x78, A: 255}))
	})
})
