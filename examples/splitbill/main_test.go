package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/metalgrid/weld/ui"
)

func TestEditAndResetThroughRouter(t *testing.T) {
	a := openTestApp(t, "theme")
	a.wantText("$33.23", "2 diners pay 1¢ more: $33.24.", "Total $99.71   /   Tip $15.21")
	a.wantLabel("share", "Per diner: $33.23")
	a.wantLabel("remainder", "Remainder: 2 diners pay 1¢ more: $33.24.")
	a.wantLabel("totals", "Total: $99.71; Tip: $15.21")
	a.wantLabel("theme-status", "Theme status: Light theme · CSS ready")
	a.wantLabel("validation", "")

	a.click("people")
	if got := a.router.TextInput(); got != (ui.TextInputIntent{Owner: "people", Mode: ui.TextInputText}) {
		t.Fatalf("pointer did not focus the people editor: %+v", got)
	}
	a.key("Backspace")
	a.wantText("People: enter a whole number from 1 to 100.", "Total —   /   Tip —")
	a.wantLabel("validation", "People: enter a whole number from 1 to 100.")
	invalid := a.frame()
	if _, ok := invalid.AccessibilityBounds("validation"); !ok {
		t.Error("visible validation message has no accessible bounds")
	}
	for _, id := range []ui.ID{"share", "remainder", "totals"} {
		a.wantLabel(id, "")
		if _, ok := invalid.AccessibilityBounds(id); ok {
			t.Errorf("invalid result %q still has accessible bounds", id)
		}
	}
	if _, ok := a.text("$33.23"); ok {
		t.Fatal("an invalid edit left a stale share")
	}
	a.route(ui.Event{Type: ui.EventTextEditing, Text: "4"})
	a.wantText("People: enter a whole number from 1 to 100.") // Preedit does not change the bill.
	a.route(ui.Event{Type: ui.EventTextInput, Text: "4"})
	a.wantText("$24.92", "3 diners pay 1¢ more: $24.93.")
	a.wantLabel("validation", "")
	a.wantLabel("share", "Per diner: $24.92")
	a.wantLabel("remainder", "Remainder: 3 diners pay 1¢ more: $24.93.")
	a.wantLabel("totals", "Total: $99.71; Tip: $15.21")

	a.click("amount")
	a.route(ui.Event{Type: ui.EventTextInput, Text: "0"})
	a.wantText("Bill: enter 0 to 999999.99 (up to 2 decimals).")
	a.click("tip")
	a.key("Backspace") // Only the focused field changes.
	a.wantText("84.500", "1")
	a.click("reset")
	a.wantText("84.50", "3", "18", "$33.23")
	a.wantLabel("validation", "")
	a.wantLabel("share", "Per diner: $33.23")
	a.wantLabel("remainder", "Remainder: 2 diners pay 1¢ more: $33.24.")
	a.wantLabel("totals", "Total: $99.71; Tip: $15.21")
	if a.router.Focused() != "reset" || a.router.TextInput() != (ui.TextInputIntent{}) {
		t.Fatal("reset did not leave focus on its button and end text input")
	}
}

func TestFocusAndClipping(t *testing.T) {
	a := openTestApp(t, "theme")
	want := []ui.ID{"amount", "people", "tip", "reset", "palette", "reload"}
	if !reflect.DeepEqual(a.stops, want) {
		t.Fatalf("tab stops = %v; want %v", a.stops, want)
	}
	for i, name := range []string{"Bill amount in dollars", "Number of people", "Tip percentage", "Reset", "Use dark theme", "Reload CSS"} {
		meta := a.nodes[want[i]].(ui.AccessibilityProvider).Accessibility()
		if meta.Name != name || !meta.Focusable || meta.Activatable != (i >= 3) {
			t.Errorf("%q: unexpected accessible metadata %+v", want[i], meta)
		}
	}

	// The native window owns Tab dispatch. Exercise the public router from
	// the first declared stop without a pointer event or a fake Tab walker.
	if got := a.router.Focused(); got != "" {
		t.Fatalf("initial focus = %q; want none", got)
	}
	a.focus(a.stops[0])
	if got := a.router.TextInput(); got != (ui.TextInputIntent{Owner: "amount", Mode: ui.TextInputText}) {
		t.Fatalf("first tab stop did not request text input: %+v", got)
	}
	a.key("Backspace")
	a.route(ui.Event{Type: ui.EventTextInput, Text: "9"})
	a.wantText("84.59", "Total $99.82   /   Tip $15.23", "$33.27")

	full, ok := a.frame().AccessibilityBounds("people")
	if !ok {
		t.Fatal("people editor has no bounds at startup size")
	}
	a.size = ui.Size{Width: 242, Height: 174}
	a.click("amount")
	a.route(ui.Event{Type: ui.EventTextInput, Text: strings.Repeat("9", 80)})
	frame := a.frame()
	bounds, ok := frame.AccessibilityBounds("people")
	if !ok || bounds.Width >= full.Width || bounds.X+bounds.Width > a.size.Width {
		t.Fatalf("people editor bounds not clipped to viewport: %+v, %v", bounds, ok)
	}
	for _, id := range []ui.ID{"tip", "reset", "palette", "reload"} {
		if _, ok := frame.AccessibilityBounds(id); ok {
			t.Errorf("fully clipped control %q reported action bounds", id)
		}
	}
	area, ok := frame.TextInputArea("amount")
	if !ok || area.Cursor < area.Bounds.X || area.Cursor > area.Bounds.X+area.Bounds.Width || area.Bounds.X+area.Bounds.Width > a.size.Width {
		t.Fatalf("editor exposed an offscreen caret: %+v, %v", area, ok)
	}
	for _, cmd := range frame.Commands() {
		if cmd.Clip == nil || cmd.Clip.X < 0 || cmd.Clip.Y < 0 || cmd.Clip.X+cmd.Clip.Width > a.size.Width || cmd.Clip.Y+cmd.Clip.Height > a.size.Height {
			t.Fatalf("paint escaped viewport clip: %+v", cmd)
		}
	}
}

func TestResultLabelBoundsFollowPaintClip(t *testing.T) {
	a := openTestApp(t, "theme")
	full := a.frame()
	for _, id := range []ui.ID{"share", "remainder", "totals", "theme-status"} {
		if _, ok := full.AccessibilityBounds(id); !ok {
			t.Fatalf("%q is missing bounds at startup size", id)
		}
	}
	share, _ := full.AccessibilityBounds("share")
	clip := ui.Rect{X: share.X + 2, Y: float32(int(share.Y) + 2), Width: 20, Height: 10}
	frame := a.paint(clip)
	if got, ok := frame.AccessibilityBounds("share"); !ok || got != clip {
		t.Errorf("clipped share bounds = %+v, %v; want %+v", got, ok, clip)
	}
	for _, id := range []ui.ID{"remainder", "totals", "theme-status"} {
		if _, ok := frame.AccessibilityBounds(id); ok {
			t.Errorf("fully clipped label %q still reports bounds", id)
		}
	}
}

func TestThemeActionsKeepDraftAndLastGoodCSS(t *testing.T) {
	dir := t.TempDir()
	original := make(map[string]string)
	for _, name := range []string{"base.css", "light.css", "dark.css"} {
		data, err := os.ReadFile(filepath.Join("theme", name))
		if err != nil {
			t.Fatal(err)
		}
		original[name] = string(data)
		writeCSS(t, dir, name, original[name])
	}
	a := openTestApp(t, dir)
	a.click("people")
	a.key("Backspace")
	a.route(ui.Event{Type: ui.EventTextInput, Text: "5"})
	light := a.titleColor()

	// Switching uses the compiled palettes, even when a CSS file is missing.
	if err := os.Remove(filepath.Join(dir, "dark.css")); err != nil {
		t.Fatal(err)
	}
	a.focus("palette")
	a.key("Enter")
	dark := a.titleColor()
	if dark == light || a.router.Focused() != "palette" {
		t.Fatal("keyboard theme switch did not change palette and retain focus")
	}
	a.wantText("Use light theme", "$19.94", "1 diner pays 1¢ more: $19.95.")
	a.wantLabel("theme-status", "Theme status: Dark theme · CSS ready")

	a.click("reload")
	a.wantText("CSS reload failed; previous palettes kept.", "$19.94")
	a.wantLabel("theme-status", "Theme status: CSS reload failed; previous palettes kept.")
	a.wantLabel("share", "Per diner: $19.94")
	if got := a.titleColor(); got != dark {
		t.Fatalf("missing CSS changed the active palette to %+v", got)
	}

	writeCSS(t, dir, "dark.css", original["dark.css"]+`#title { color: #fedcba; }`)
	writeCSS(t, dir, "light.css", original["light.css"]+`input { font-size: 0px; }`)
	a.key("Enter") // Reload again. Even an invalid inactive palette aborts the transaction.
	a.wantText("CSS reload failed; previous palettes kept.", "$19.94")
	if got := a.titleColor(); got != dark {
		t.Fatalf("invalid inactive CSS changed the active palette to %+v", got)
	}
	a.click("palette")
	if got := a.titleColor(); got != light {
		t.Fatalf("failed reload replaced the previous light palette: %+v", got)
	}
	a.key("Enter") // Return to dark before the successful reload.
	a.click("amount")
	a.route(ui.Event{Type: ui.EventTextInput, Text: "0"})
	writeCSS(t, dir, "light.css", original["light.css"]+`#title { color: #bbccdd; }`)
	a.click("reload")
	a.wantText("Dark theme · CSS reloaded", "Use light theme", "84.500", "Bill: enter 0 to 999999.99 (up to 2 decimals).")
	a.wantLabel("theme-status", "Theme status: Dark theme · CSS reloaded")
	a.wantLabel("validation", "Bill: enter 0 to 999999.99 (up to 2 decimals).")
	if got := a.titleColor(); got != (ui.Color{R: 0xfe, G: 0xdc, B: 0xba, A: 255}) {
		t.Fatalf("successful reload did not preserve dark selection and load edits: %+v", got)
	}
	// The same editor and draft are still routed after reload.
	a.click("amount")
	a.key("Backspace")
	a.wantText("$19.94")
}

func writeCSS(t *testing.T, dir, name, css string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(css), 0o600); err != nil {
		t.Fatal(err)
	}
}

type testApp struct {
	t      *testing.T
	root   ui.Element
	router ui.Router
	nodes  map[ui.ID]ui.Element
	stops  []ui.ID
	size   ui.Size
}

func openTestApp(t *testing.T, dir string) *testApp {
	t.Helper()
	root, err := newSplitter(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &testApp{t: t, root: root, nodes: make(map[ui.ID]ui.Element), size: ui.Size{Width: 510, Height: 440}}
	a.register(root)
	return a
}

func (a *testApp) register(e ui.Element) {
	a.t.Helper()
	if err := a.router.Register(e); err != nil {
		a.t.Fatal(err)
	}
	a.nodes[e.ID()] = e
	if stop, ok := e.(ui.TabStop); ok && stop.TabStop() {
		a.stops = append(a.stops, e.ID())
	}
	if children, ok := e.(ui.InputChildrenProvider); ok {
		children.InputChildren(func(child ui.Element, visible bool) bool {
			if !visible {
				a.t.Fatalf("unexpected hidden element %q", child.ID())
			}
			a.register(child)
			return true
		})
	}
}

func (a *testApp) frame() *ui.PaintContext {
	a.t.Helper()
	if _, err := a.root.Layout(nil, ui.Constraints{Min: a.size, Max: a.size}); err != nil {
		a.t.Fatal(err)
	}
	return a.paint(ui.Rect{Width: a.size.Width, Height: a.size.Height})
}

func (a *testApp) paint(clip ui.Rect) *ui.PaintContext {
	ctx := ui.NewPaintContext(ui.Point{})
	ctx.SetClip(clip)
	ctx.EnableAccessibilityBounds()
	a.root.Paint(ctx)
	return ctx
}

func (a *testApp) route(event ui.Event) bool {
	a.t.Helper()
	handled, err := a.router.Route(event)
	if err != nil {
		a.t.Fatal(err)
	}
	return handled
}

func (a *testApp) click(id ui.ID) {
	a.t.Helper()
	bounds, ok := a.frame().AccessibilityBounds(id)
	if !ok {
		a.t.Fatalf("%q has no visible bounds", id)
	}
	p := ui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
	if !a.route(ui.Event{Type: ui.EventPointerDown, Target: a.root.ID(), Pointer: p}) || a.router.Focused() != id {
		a.t.Fatalf("click did not focus %q; focus is %q", id, a.router.Focused())
	}
	a.route(ui.Event{Type: ui.EventPointerUp, Target: a.root.ID(), Pointer: p})
}

func (a *testApp) focus(id ui.ID) {
	a.t.Helper()
	if err := a.router.Focus(id); err != nil {
		a.t.Fatal(err)
	}
}

func (a *testApp) key(key ui.Key) {
	a.t.Helper()
	if !a.route(ui.Event{Type: ui.EventKeyDown, Key: key}) {
		a.t.Fatalf("%q did not handle %q", a.router.Focused(), key)
	}
}

func (a *testApp) text(text string) (ui.PaintCommand, bool) {
	a.t.Helper()
	for _, cmd := range a.frame().Commands() {
		if cmd.Type == ui.PaintText && cmd.Text == text {
			return cmd, true
		}
	}
	return ui.PaintCommand{}, false
}

func (a *testApp) wantText(want ...string) {
	a.t.Helper()
	for _, text := range want {
		if _, ok := a.text(text); !ok {
			a.t.Errorf("did not paint %q", text)
		}
	}
}

func (a *testApp) wantLabel(id ui.ID, name string) {
	a.t.Helper()
	provider, ok := a.nodes[id].(ui.AccessibilityProvider)
	if !ok {
		a.t.Fatalf("%q does not expose accessibility metadata", id)
	}
	want := ui.Accessibility{}
	if name != "" {
		want = ui.Accessibility{Role: ui.RoleLabel, Name: name}
	}
	if got := provider.Accessibility(); got != want {
		a.t.Errorf("%q metadata = %+v; want %+v", id, got, want)
	}
}

func (a *testApp) titleColor() ui.Color {
	a.t.Helper()
	cmd, ok := a.text("Split the bill")
	if !ok {
		a.t.Fatal("missing title")
	}
	return cmd.Color
}
