package main

import (
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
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
		func(name string, expected *widget.Theme) {
			d := newDemo()
			Expect(d.prepare(name, "", "gallery")).To(Succeed())
			Expect(paintedText(d)["Reference controls"].Color).To(Equal(expected.Palette.TextColor))
			Expect(d.themeState.Theme()).To(BeIdenticalTo(expected))
		},
		Entry("light", "light", widget.PrismLight),
		Entry("dark", "dark", widget.PrismDark),
	)

	DescribeTable("matches legacy geometry and every paint command for all Gallery controls",
		func(name string) {
			d := newDemo()
			Expect(d.prepare(name, "", "gallery")).To(Succeed())
			controls := make(map[ui.ID]ui.Element)
			for _, element := range d.elements {
				controls[element.ID()] = element
			}
			style := widget.DefaultStyle()
			legacy := []ui.Element{
				widget.NewLabel("gallery-label", "Reference controls", style),
				widget.NewSlider("gallery-slider", d.gallerySliderState, 0, 100, 1, style, nil),
				widget.NewSwitch("gallery-switch", "Enabled", d.gallerySwitchState, style, nil),
				widget.NewProgressBar("gallery-progress", d.galleryProgress.Value(), style),
				widget.NewDataTable("gallery-table", []string{"Name", "Status"}, d.galleryTable.Rows(), style),
			}
			context := d.themeState.LayoutContext(nil)
			compare := func(control, reference ui.Element, constraints ui.Constraints) {
				GinkgoHelper()
				Expect(control).NotTo(BeNil(), "missing Gallery control %s", reference.ID())
				wantSize, err := reference.Layout(context, constraints)
				Expect(err).NotTo(HaveOccurred())
				size, err := control.Layout(context, constraints)
				Expect(err).NotTo(HaveOccurred())
				Expect(size).To(Equal(wantSize), "%s layout at %v", reference.ID(), constraints)
				want, got := ui.NewPaintContext(ui.Point{}), ui.NewPaintContext(ui.Point{})
				reference.Paint(want)
				control.Paint(got)
				Expect(got.Commands()).To(Equal(want.Commands()), "%s paint at %v", reference.ID(), constraints)
			}
			for _, reference := range legacy {
				compare(controls[reference.ID()], reference, ui.Constraints{Max: ui.Size{Width: 400, Height: 160}})
			}
			panel := ui.NewColumn("gallery-panel", legacy...)
			for _, checked := range []bool{false, true} {
				d.gallerySwitchState.SetChecked(checked)
				for _, state := range []ui.StateMetadata{
					{}, {Hover: true, Focus: true, Active: true}, {Disabled: true},
				} {
					controls["gallery-switch"].(*widget.Switch).SetStateMetadata(state)
					for _, size := range []ui.Size{{Width: 220, Height: 300}, {Width: 800, Height: 600}} {
						compare(controls[panel.ID()], panel, ui.Constraints{Min: size, Max: size})
					}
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
#plain-dropdown, #searchable-dropdown, #gallery-label, #tabs {
  color: var(--ink);
}
#preview, #chrome-title, #searchable-dropdown-search { color: #ff0000; }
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
				legacyInk := d.themeState.Theme().Palette.TextColor
				Expect(painted["Prism — Widget gallery"].Color).To(Equal(legacyInk))
				if tab.id == "typography" {
					preview := painted["Live preview"]
					Expect(preview.Color).To(Equal(legacyInk))
					Expect(preview.FontPath).To(Equal(sdl3.GoRegularFontIdentifier))
					Expect(preview.FontSize).To(BeNumerically("==", 16))
				}
			}
		}
		expectTabs(dark)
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
		write(dir, "dark", `:root { --ink: #214365; }`)
		write(dir, "light", `:root { --ink: not-a-color; }`)
		reloadWithPreedit(dark)
		Expect(d.themeErr).To(MatchError(And(ContainSubstring("reload file theme"), ContainSubstring("light"))))
		expectTabs(dark)
		expectState()

		write(dir, "light", `:root { --ink: #123456; }`)
		reloadWithPreedit(updated)
		Expect(d.themeErr).NotTo(HaveOccurred())
		expectTabs(updated)
		Expect(d.themeState.Theme()).To(BeIdenticalTo(widget.PrismDark))
		expectState()

		// The smoke reset uses the same palette switch as the interactive toggle.
		Expect(d.setTheme(false)).To(Succeed())
		expectTabs(light)
		Expect(d.themeState.Theme()).To(BeIdenticalTo(widget.PrismLight))
		expectState()

		// Switch theme in Dropdowns without rereading (now missing) CSS files.
		Expect(os.Remove(filepath.Join(dir, "dark.css"))).To(Succeed())
		d.tabState.Select("dropdowns")
		_, err = d.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(d.click("theme-switch", ui.Point{X: 10, Y: 10})).To(Succeed())
		Expect(d.themeErr).NotTo(HaveOccurred())
		Expect(d.tabState.Selected()).To(Equal(ui.ID("dropdowns")))
		Expect(d.themeState.Theme()).To(BeIdenticalTo(widget.PrismDark))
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
		Expect(preview.Color).To(Equal(widget.PrismDark.Palette.TextColor))
	})
})
