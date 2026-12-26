package main

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
)

// smoke dispatches synthetic events through the gallery, not through SDL.
// The caller presents real frames before and after the interaction sequence.
func (g *gallery) smoke() error {
	if err := g.smokeLayout(); err != nil {
		return err
	}
	if err := g.smokeEditSamples(); err != nil {
		return err
	}
	if err := g.smokeSortFiles(); err != nil {
		return err
	}
	return g.smokeRestyleAndReset()
}

func (g *gallery) smokeLayout() error {
	// Use a tall logical viewport so the controls stay reachable even with
	// taller CSS rows or an SDL window too small to show the sidebar.
	if err := g.recordFrame(ui.Size{Width: defaultWidth, Height: maxDimension}, nil, nil); err != nil {
		return fmt.Errorf("prism: smoke: synthetic layout: %w", err)
	}
	return nil
}

func (g *gallery) smokePoint(id ui.ID) (ui.Point, error) {
	h, ok := g.find(id)
	if !ok {
		return ui.Point{}, fmt.Errorf("prism: smoke: missing hit %q", id)
	}
	p := ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}
	if g.hitAt(p).id != id {
		return ui.Point{}, fmt.Errorf("prism: smoke: hit %q is clipped or covered at its center", id)
	}
	return p, nil
}

func (g *gallery) smokeClick(id ui.ID) error {
	p, err := g.smokePoint(id)
	if err != nil {
		return err
	}
	g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
	if g.press != id || !g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p}) || g.press != "" {
		return fmt.Errorf("prism: smoke: %q did not capture and release the pointer", id)
	}
	// Navigation, sorting and restyling may have changed the hit list.
	return g.smokeLayout()
}

func (g *gallery) smokeEditSamples() error {
	if err := g.smokeClick("primary"); err != nil {
		return err
	}
	if g.activations != 1 {
		return fmt.Errorf("prism: smoke: primary did not activate")
	}
	p, err := g.smokePoint("primary")
	if err != nil {
		return err
	}
	g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
	if g.press != "primary" || !g.event(ui.Event{Type: ui.EventPointerCancel}) || g.press != "" ||
		g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p}) || g.activations != 1 {
		return fmt.Errorf("prism: smoke: cancelled press activated or kept capture")
	}
	g.event(ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
	g.event(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})
	if g.focus != "secondary" || g.slider.Value() != 25 {
		return fmt.Errorf("prism: smoke: keyboard did not activate secondary")
	}
	if err := g.smokeClick("latched"); err != nil {
		return err
	}
	if err := g.smokeClick("gallery-nav"); err != nil {
		return err
	}
	_, widgets := g.find("widgets-nav")
	_, inputControls := g.find("inputs-nav")
	_, fileSamples := g.find("files-nav")
	if g.galleryOpen || widgets || inputControls || !g.controlsOpen || !fileSamples || g.tabs.Selected() != basics {
		return fmt.Errorf("prism: smoke: collapsing Gallery did not hide only its leaves and keep the page")
	}
	if err := g.smokeClick("gallery-nav"); err != nil {
		return err
	}
	if err := g.smokeClick("inputs-nav"); err != nil {
		return err
	}
	if !g.galleryOpen || g.tabs.Selected() != inputs {
		return fmt.Errorf("prism: smoke: reopened Gallery did not navigate to Inputs")
	}
	if err := g.smokeClick("editor"); err != nil {
		return err
	}
	// Clicking now places the caret. Append explicitly so the smoke check
	// still exercises composition and commit independently of field width.
	if !g.event(ui.Event{Type: ui.EventKeyDown, Key: "End"}) ||
		!g.event(ui.Event{Type: ui.EventTextEditing, Text: "候", EditStart: 1}) ||
		!g.event(ui.Event{Type: ui.EventTextInput, Text: " ✓"}) || g.editors["editor"].text.Text() != "Focused input ✓" {
		return fmt.Errorf("prism: smoke: focused editor did not handle composition and commit")
	}
	if err := g.smokeClick("level-up"); err != nil {
		return err
	}
	if err := g.smokeClick("tab-states"); err != nil {
		return err
	}
	if g.tabs.Selected() != states {
		return fmt.Errorf("prism: smoke: States tab did not navigate")
	}
	for _, id := range [...]ui.ID{"check-b", "radio-b", "switch-b"} {
		if err := g.smokeClick(id); err != nil {
			return err
		}
	}
	return nil
}

func (g *gallery) smokeSortFiles() error {
	if err := g.smokeClick("files-nav"); err != nil {
		return err
	}
	if g.tabs.Selected() != files {
		return fmt.Errorf("prism: smoke: sidebar did not navigate to Data")
	}
	// Status sorts differently from the sample insertion order in both directions.
	for _, order := range [...][4]ui.ID{{"file-3", "file-2", "file-0", "file-1"}, {"file-1", "file-0", "file-2", "file-3"}} {
		if err := g.smokeClick("column-3"); err != nil {
			return err
		}
		if err := g.smokeRowOrder(order); err != nil {
			return err
		}
	}
	if err := g.smokeClick("file-2"); err != nil {
		return err
	}
	if g.selected != 2 {
		return fmt.Errorf("prism: smoke: selecting a sorted row did not select its sample")
	}
	if err := g.smokeClick("components-nav"); err != nil {
		return err
	}
	_, fileSamples := g.find("files-nav")
	_, controlStates := g.find("states-nav")
	_, widgets := g.find("widgets-nav")
	if g.controlsOpen || fileSamples || controlStates || !g.galleryOpen || !widgets || g.tabs.Selected() != files {
		return fmt.Errorf("prism: smoke: collapsing Components did not hide only its leaves and keep the page")
	}
	return nil
}

func (g *gallery) smokeRowOrder(order [4]ui.ID) error {
	var y float32
	for i, id := range order {
		h, ok := g.find(id)
		if !ok || (i > 0 && h.rect.Y <= y) {
			return fmt.Errorf("prism: smoke: table rows not in expected order %v", order)
		}
		y = h.rect.Y
	}
	return nil
}

func (g *gallery) smokeRestyleAndReset() error {
	before := g.theme.current()
	g.event(ui.Event{Type: ui.EventKeyDown, Key: "F6"})
	if g.problem || g.theme.current().ActiveTheme() == before.ActiveTheme() {
		return fmt.Errorf("prism: smoke: switching palettes failed: %s", g.message)
	}
	if err := g.smokeKeepEdits("theme switch"); err != nil {
		return err
	}
	if err := g.smokeLayout(); err != nil {
		return err
	}
	before = g.theme.current()
	if err := g.smokeClick("reload"); err != nil {
		return err
	}
	after := g.theme.current()
	if g.problem || after.ActiveTheme() != before.ActiveTheme() || after.Generation() != before.Generation()+1 {
		return fmt.Errorf("prism: smoke: reload did not publish the active palette at the next revision: %s", g.message)
	}
	if err := g.smokeKeepEdits("reload"); err != nil {
		return err
	}
	if err := g.smokeClick("reset"); err != nil {
		return err
	}
	if g.editors["editor"].text.Text() != "Focused input" || g.checks[1].Checked() || g.switches[1].Checked() ||
		g.radio.Selected() != "radio-a" || g.slider.Value() != 68 || g.selected != 1 || g.sortBy != 0 || g.descending ||
		g.activations != 0 || g.latched {
		return fmt.Errorf("prism: smoke: reset did not restore sample defaults")
	}
	if g.tabs.Selected() != files || !g.galleryOpen || g.controlsOpen || g.theme.current() != after {
		return fmt.Errorf("prism: smoke: reset changed navigation or theme")
	}
	return g.smokeRowOrder([4]ui.ID{"file-0", "file-1", "file-2", "file-3"})
}

func (g *gallery) smokeKeepEdits(action string) error {
	if g.editors["editor"].text.Text() != "Focused input ✓" || !g.checks[1].Checked() || !g.switches[1].Checked() ||
		g.radio.Selected() != "radio-b" || g.slider.Value() != 30 || g.selected != 2 || g.sortBy != 3 || !g.descending ||
		g.activations != 1 || !g.latched || g.tabs.Selected() != files || !g.galleryOpen || g.controlsOpen {
		return fmt.Errorf("prism: smoke: sample state or navigation did not survive %s", action)
	}
	return nil
}
