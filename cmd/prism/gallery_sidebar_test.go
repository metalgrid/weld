package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

var sidebarIDs = [...]ui.ID{"gallery-nav", "widgets-nav", "inputs-nav", "components-nav", "files-nav", "states-nav"}
var sidebarNames = [...]string{"Gallery", "Widgets", "Input controls", "Components", "File samples", "Control states"}

func TestSidebarRetainsIndependentWidgetActions(t *testing.T) {
	g, err := newGallery(testThemeDir, css.ThemeLight)
	if err != nil {
		t.Fatal(err)
	}
	var buttons [6]*widget.Button
	frame := func(width, height float32) {
		t.Helper()
		if _, err := g.frame(ui.Size{Width: width, Height: height}, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, width := range []float32{660, 659, 370, 660} {
		frame(width, 684)
		for i, id := range sidebarIDs {
			h, ok := g.find(id)
			b, retained := h.target.(*widget.Button)
			if !ok || !retained || h.activate != nil || h.content {
				t.Fatalf("%s is not a retained sidebar button: %+v", id, h)
			}
			if buttons[i] == nil {
				buttons[i] = b
			}
			want := ui.Accessibility{Role: ui.RoleButton, Name: sidebarNames[i], Focusable: true, Activatable: true}
			if b != buttons[i] || b.Accessibility() != want {
				t.Fatalf("%s changed identity or name at width %v: %+v", id, width, b.Accessibility())
			}
		}
	}
	key := func(k ui.Key) bool { return g.event(ui.Event{Type: ui.EventKeyDown, Key: k}) }
	pointer := func(typ ui.EventType, pt ui.Point) bool { return g.event(ui.Event{Type: typ, Pointer: pt}) }
	point := func(id ui.ID, trailing bool) ui.Point {
		t.Helper()
		h, ok := g.find(id)
		if !ok {
			t.Fatalf("missing hit %s", id)
		}
		x := h.rect.X + 1
		if trailing {
			x = h.rect.X + h.rect.Width - 14 // The chevron is part of the one full-cell target.
		}
		return ui.Point{X: x, Y: h.rect.Y + h.rect.Height/2}
	}
	g.setFocus("theme", true)
	if !key("Tab") || g.focus != "gallery-nav" || !g.keyboard {
		t.Fatal("Tab did not enter the sidebar before the other gallery controls")
	}
	p := point("gallery-nav", true)
	if g.hitAt(p).target != buttons[0] || pointer(ui.EventPointerUp, p) {
		t.Fatal("disclosure is not part of the group button or an uncaptured release was handled")
	}
	pointer(ui.EventPointerDown, p)
	pointer(ui.EventPointerMove, point("widgets-nav", false))
	pointer(ui.EventPointerUp, point("widgets-nav", false))
	pointer(ui.EventPointerDown, p)
	pointer(ui.EventPointerCancel, p)
	pointer(ui.EventPointerUp, p)
	if !g.galleryOpen || g.focus != "gallery-nav" || g.keyboard {
		t.Fatal("cancelled press changed the group or lost pointer focus")
	}
	pointer(ui.EventPointerDown, p)
	pointer(ui.EventPointerUp, p)
	frame(660, 684)
	if _, ok := g.find("widgets-nav"); ok || g.galleryOpen || !g.controlsOpen {
		t.Fatal("Gallery activation did not collapse only its children")
	}
	if !key("Space") || !g.galleryOpen {
		t.Fatal("Space did not reopen Gallery")
	}
	frame(660, 684)
	if h, _ := g.find("widgets-nav"); h.target != buttons[1] {
		t.Fatal("Gallery child button was replaced on reopening")
	}
	g.setFocus("components-nav", true)
	if !key("Enter") || g.controlsOpen || !g.galleryOpen || !key("Space") || !g.controlsOpen {
		t.Fatal("Components did not independently close and reopen")
	}
	frame(660, 684)
	for i, selected := range map[int]ui.ID{1: basics, 2: inputs, 4: files, 5: states} {
		g.selectTab(files)
		if selected == files {
			g.selectTab(basics)
		}
		g.scroll = 10
		g.setFocus(sidebarIDs[i], true)
		if !key("Enter") || g.tabs.Selected() != selected || g.scroll != 0 {
			t.Fatalf("%s did not select %s and reset scroll", sidebarIDs[i], selected)
		}
	}
	g.selectTab(basics)
	p = point("inputs-nav", false)
	pointer(ui.EventPointerDown, p)
	g.setFocus("gallery-nav", true)
	if !key("Enter") {
		t.Fatal("could not collapse Gallery during a captured child press")
	}
	frame(660, 684)
	if g.press != "" || !key("Enter") {
		t.Fatal("collapsing Gallery did not cancel its hidden child's press or Group lost focus")
	}
	frame(660, 684)
	if pointer(ui.EventPointerUp, p) || g.tabs.Selected() != basics {
		t.Fatal("reopening Gallery revived a cancelled press")
	}
	frame(369, 684)
	if _, ok := g.find("gallery-nav"); ok || key("Enter") {
		t.Fatal("the hidden sidebar still accepted activation")
	}
	frame(660, 135)
	for _, id := range sidebarIDs {
		if _, ok := g.find(id); ok {
			t.Fatalf("short sidebar incorrectly retained a hit for %s", id)
		}
	}
}

func TestSidebarReloadKeepsGeometryAndRollsBackBothPalettes(t *testing.T) {
	dir := t.TempDir()
	original := make(map[string]string)
	write := func(file, extra string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(original[file]+"\n"+extra), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"base.css", "light.css", "dark.css"} {
		data, err := os.ReadFile(filepath.Join(testThemeDir, file))
		if err != nil {
			t.Fatal(err)
		}
		original[file] = string(data)
		write(file, "")
	}
	g, err := newGallery(dir, css.ThemeLight)
	if err != nil {
		t.Fatal(err)
	}
	g.setFocus("gallery-nav", true)
	g.hover, g.press = "gallery-nav", "gallery-nav"
	g.selectTab(files)
	g.hover = "gallery-nav"
	paint := func(compact bool, size float32) ([]ui.PaintCommand, hit) {
		t.Helper()
		var measurements []float32
		measure := func(text, font string, size float32) (ui.Size, error) {
			if font == icons.FontIdentifier && text == string(icons.IconFolderOpen) {
				measurements = append(measurements, size)
			}
			return iconButtonMeasure(8)(text, font, size)
		}
		v := galleryButtonView(g, nil, measure)
		v.ctx.EnableAccessibilityBounds()
		v.fontSize(icons.FontIdentifier, 32)
		for size := float32(15); size <= 27; size++ {
			v.fontSize("", size)
		}
		w := float32(192)
		if compact {
			w = 54
		}
		for range 2 { // A second pass shares measurements, including all icon glyphs.
			g.hits = nil
			v.sidebar(rect(0, 0, w, 320), compact)
		}
		if v.err != nil || v.fontCount != 16 || !slices.Equal(measurements, []float32{size}) {
			t.Fatalf("bad font budget or cache: %v, %d font keys, measurements %v", v.err, v.fontCount, measurements)
		}
		h, ok := g.find("gallery-nav")
		bound, visible := v.ctx.AccessibilityBounds(h.id)
		if !ok || !visible || bound != h.rect || len(g.hits) != 6 {
			t.Fatalf("bad sidebar hits or accessible bounds: %v, %v, %v", ok, bound, g.hits)
		}
		return v.ctx.Commands(), h
	}
	_, before := paint(false, 13)
	if before.rect != rect(10, 35, 172, 34) {
		t.Fatalf("unexpected normal cell: %v", before.rect)
	}
	const lightEdit = `
		.nav.nav-group:focus:hover:active::part(icon) { color: #1b3; width: 20px; padding-left: 4px; gap: 6px; font-size: 90px; }
		.nav-group::part(label) { padding: 0 34px 0 7px; }
		.nav:checked:selected::part(icon) { color: #f08; }`
	write("light.css", lightEdit)
	if err := g.theme.refresh(); err != nil {
		t.Fatal(err)
	}
	assertRun := func(cmds []ui.PaintCommand, text string, size float32, clip ui.Rect, ink *ui.Color) ui.PaintCommand {
		t.Helper()
		for _, c := range cmds {
			if c.Text == text && c.FontSize == size && c.Clip != nil && *c.Clip == clip && (ink == nil || c.Color == *ink) {
				return c
			}
		}
		t.Fatalf("missing run %q size %v clipped to %v", text, size, clip)
		return ui.PaintCommand{}
	}
	green, magenta := ui.Color{R: 17, G: 187, B: 51, A: 255}, ui.Color{R: 255, B: 136, A: 255}
	light, after := paint(false, 32)
	if after.target != before.target || after.rect != before.rect {
		t.Fatalf("reload changed the button identity or its hit geometry: %v != %v", after, before)
	}
	assertRun(light, string(icons.IconFolderOpen), 32, rect(21, 35, 20, 34), &green)
	assertRun(light, "Gallery", 14, rect(47, 35, 101, 34), nil)
	file, _ := g.find("files-nav")
	assertRun(light, string(icons.IconTable), 13, rect(file.rect.X+5, file.rect.Y, 24, 34), &magenta)
	compact, hit := paint(true, 32)
	icon := assertRun(compact, string(icons.IconFolderOpen), 32, hit.rect, &green)
	if hit.rect != rect(10, 10, 34, 34) || icon.Rect.X != 23 {
		t.Fatalf("the compact group inset shifted the icon: hit %v, icon %v", hit.rect, icon.Rect)
	}
	for _, c := range compact {
		if c.Type == ui.PaintText && (c.FontPath != icons.FontIdentifier || c.Text == string(icons.IconChevronDown)) {
			t.Fatalf("compact sidebar painted a caption or disclosure: %q", c.Text)
		}
	}
	g.switchTheme()
	dark, _ := paint(false, 13)
	g.switchTheme()
	publication := g.theme.current()
	write("light.css", lightEdit+`.nav-group::part(label) { padding-right: 50px; }`)
	write("dark.css", `.nav.nav-group:hover:focus:active { margin-right: 1px; }`)
	err = g.theme.refresh()
	if err == nil || !strings.Contains(err.Error(), "validate dark palette") || !strings.Contains(err.Error(), ".nav-group button state 0x7") {
		t.Fatalf("inactive palette group state was not rejected: %v", err)
	}
	if g.theme.current() != publication {
		t.Fatal("the failed reload replaced the published palettes")
	}
	for i, want := range [][]ui.PaintCommand{light, dark} {
		got, after := paint(false, [...]float32{32, 13}[i])
		if !reflect.DeepEqual(got, want) || after.target != before.target || after.rect != before.rect {
			t.Fatal("the failed reload changed a palette's paint, hit, or target")
		}
		g.switchTheme()
	}
}

func TestSidebarMeasureFailureClearsFrameAndCancelsPress(t *testing.T) {
	g, err := newGallery(testThemeDir, css.ThemeLight)
	if err != nil {
		t.Fatal(err)
	}
	size := ui.Size{Width: 660, Height: 684}
	if _, err := g.frame(size, nil, nil); err != nil {
		t.Fatal(err)
	}
	h, _ := g.find("gallery-nav")
	p := ui.Point{X: h.rect.X + 1, Y: h.rect.Y + 1}
	g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
	failure := errors.New("synthetic folder metric error")
	measure := func(text, font string, size float32) (ui.Size, error) {
		if text == string(icons.IconFolderOpen) && font == icons.FontIdentifier {
			return ui.Size{}, failure
		}
		return (*ui.LayoutContext)(nil).MeasureText(text, font, size)
	}
	commands, err := g.frame(size, measure, nil)
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "gallery-nav") || commands != nil || len(g.hits) != 0 || g.paintContext != nil || g.press != "" {
		t.Fatalf("failed layout left paint or live targets: %v, %d commands, %d hits, captured %q", err, len(commands), len(g.hits), g.press)
	}
	if _, err := g.frame(size, nil, nil); err != nil {
		t.Fatal(err)
	}
	if restored, _ := g.find(h.id); restored.target != h.target || restored.rect != h.rect || g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p}) || !g.galleryOpen {
		t.Fatal("recovery replaced the button or released a cancelled press")
	}
}
