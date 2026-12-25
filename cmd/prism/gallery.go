package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	basics ui.ID = "basics"
	inputs ui.ID = "inputs"
	files  ui.ID = "files"
	states ui.ID = "states"
	level  ui.ID = "level"
)

type hit struct {
	id            ui.ID
	rect          ui.Rect
	content       bool
	activate      func()
	target        ui.Element
	activationKey ui.Key // Adapts Enter and Space for targets that handle only one.
}

// The gallery owns hit testing, focus, and press capture. Only an eligible
// release or keyboard activation reaches the widget, through the event
// context so disabled widgets still refuse delivery.
func (h hit) handleActivation(e ui.Event) bool {
	if h.target != nil {
		e.Target = h.id
		if e.Type == ui.EventKeyDown && h.activationKey != "" && (e.Key == "Enter" || e.Key == "Space") {
			e.Key = h.activationKey
		}
		return (*ui.EventContext)(nil).HandleEvent(h.target, e)
	}
	if h.activate != nil {
		h.activate()
		return true
	}
	return false
}

type editor struct {
	text *widget.TextState
	box  *widget.InputBox
}

type gallery struct {
	theme        *themeStyles
	backend      string
	paintContext *ui.PaintContext
	hits         []hit
	body         ui.Rect
	scroll       float32
	maxScroll    float32
	focus        ui.ID
	hover        ui.ID
	press        ui.ID
	keyboard     bool
	levelTrack   ui.Rect
	editors      map[ui.ID]*editor
	buttons      [4]actionButton
	tabs         *widget.TabState
	checks       [2]*widget.CheckboxState
	switches     [2]*widget.SwitchState
	radio        *widget.RadioGroupState
	slider       *widget.SliderState
	galleryOpen  bool
	controlsOpen bool
	latched      bool
	selected     int
	sortBy       int
	descending   bool
	activations  int
	message      string
	problem      bool
}

func newGallery(dir string, initial css.Theme) (*gallery, error) {
	theme, err := newThemeStyles(dir, initial)
	if err != nil {
		return nil, fmt.Errorf("prism: load theme: %w", err)
	}
	g := &gallery{
		theme: theme, tabs: widget.NewTabState(), radio: widget.NewRadioGroupState(), slider: widget.NewSliderState(),
		galleryOpen: true, controlsOpen: true,
		editors: map[ui.ID]*editor{
			"sample": {text: widget.NewTextState()},
			"editor": {text: widget.NewTextState()},
		},
	}
	g.initButtons()
	for i := range g.checks {
		g.checks[i] = widget.NewCheckboxState()
		g.switches[i] = widget.NewSwitchState()
	}
	g.reset()
	g.tabs.Select(basics)
	g.setFocus("editor", true)
	g.message = "Styles loaded"
	return g, nil
}

func (g *gallery) reset() {
	g.cancelPreedit()
	g.editors["sample"].text.SetText("Text input")
	g.editors["editor"].text.SetText("Focused input")
	g.checks[0].SetChecked(true)
	g.checks[1].SetChecked(false)
	g.switches[0].SetChecked(true)
	g.switches[1].SetChecked(false)
	g.radio.Select("radio-a")
	g.slider.SetValue(68)
	g.latched = false
	g.selected, g.sortBy, g.descending = 1, 0, false
	g.activations = 0
	g.note("Samples reset")
}

func (g *gallery) note(message string) {
	g.message, g.problem = message, false
}

func (g *gallery) reloadTheme() {
	if err := g.theme.refresh(); err != nil {
		g.message, g.problem = "Reload rejected · previous theme kept", true
		// Diagnostics may contain control characters from the edited stylesheet.
		fmt.Fprintf(os.Stderr, "prism: reload rejected: %q\n", err.Error())
		return
	}
	g.note(fmt.Sprintf("Styles reloaded · revision %d", g.theme.current().Generation()))
}

func (g *gallery) switchTheme() {
	next, name := css.ThemeDark, "Dark"
	if g.theme.current().ActiveTheme() == css.ThemeDark {
		next, name = css.ThemeLight, "Light"
	}
	if err := g.theme.SwitchTheme(next); err != nil {
		g.message, g.problem = "Could not switch theme", true
		return
	}
	g.note(name + " theme active")
}

func (g *gallery) selectTab(id ui.ID) {
	if g.tabs.Selected() != id {
		g.tabs.Select(id)
		g.scroll = 0
		g.hover = ""
	}
}

func (g *gallery) setFocus(id ui.ID, keyboard bool) {
	if g.focus != id {
		if old := g.editors[g.focus]; old != nil && old.box != nil {
			old.box.SetStateMetadata(ui.StateMetadata{})
		}
	}
	g.focus, g.keyboard = id, keyboard
	if ed := g.editors[id]; ed != nil && ed.box != nil {
		ed.box.SetStateMetadata(ui.StateMetadata{Focus: true})
	}
}

func (g *gallery) intent() ui.TextInputIntent {
	ed := g.editors[g.focus]
	if ed == nil || ed.box == nil || !valid(g.body) {
		return ui.TextInputIntent{}
	}
	// Use the latest layout, not the caret report, which only exists for
	// the editor that was focused when paint commands were generated.
	h, ok := g.find(g.focus)
	if !ok || max(h.rect.X, g.body.X) >= min(h.rect.X+h.rect.Width, g.body.X+g.body.Width) ||
		max(h.rect.Y, g.body.Y) >= min(h.rect.Y+h.rect.Height, g.body.Y+g.body.Height) {
		return ui.TextInputIntent{}
	}
	return ed.box.TextInputIntent(nil)
}

func (g *gallery) cancelPreedit() bool {
	ed := g.editors[g.focus]
	return ed != nil && ed.box != nil && ed.box.HandleEvent(nil, ui.Event{
		Type: ui.EventTextEditing, Target: g.focus, EditStart: -1, EditLength: -1,
	})
}

func (g *gallery) find(id ui.ID) (hit, bool) {
	i := slices.IndexFunc(g.hits, func(h hit) bool { return h.id == id })
	if i < 0 {
		return hit{}, false
	}
	return g.hits[i], true
}

func (g *gallery) hitAt(p ui.Point) hit {
	for i := len(g.hits) - 1; i >= 0; i-- {
		h := g.hits[i]
		if h.rect.Contains(p) && (!h.content || g.body.Contains(p)) {
			return h
		}
	}
	return hit{}
}

func (g *gallery) reveal(h hit) {
	if !h.content {
		return
	}
	if h.rect.Y < g.body.Y {
		g.scroll = max(0, g.scroll+h.rect.Y-g.body.Y-8)
	} else if end := h.rect.Y + h.rect.Height - g.body.Y - g.body.Height; end > 0 {
		g.scroll = min(g.maxScroll, g.scroll+end+8)
	}
}

func (g *gallery) setLevel(x float32) {
	r := g.levelTrack
	if r.Width > 0 {
		g.slider.SetValue(float32(math.Round(float64(100 * min(1, max(0, (x-r.X)/r.Width))))))
	}
}

func (g *gallery) event(e ui.Event) bool {
	switch e.Type {
	case ui.EventPointerCancel:
		changed := g.hover != "" || g.press != ""
		g.hover, g.press = "", ""
		return changed
	case ui.EventPointerMove:
		id := g.hitAt(e.Pointer).id
		changed := id != g.hover
		g.hover = id
		if g.press == level {
			before := g.slider.Value()
			g.setLevel(e.Pointer.X)
			changed = changed || before != g.slider.Value()
		}
		return changed
	case ui.EventPointerDown:
		h := g.hitAt(e.Pointer)
		g.hover, g.press = h.id, h.id
		g.setFocus(h.id, false)
		if h.id == level {
			g.setLevel(e.Pointer.X)
		}
		return true
	case ui.EventPointerUp:
		h := g.hitAt(e.Pointer)
		owner := g.press
		g.hover, g.press = h.id, ""
		if owner != "" && owner == h.id {
			h.handleActivation(e)
		}
		return owner != ""
	case ui.EventMouseWheel:
		if !g.body.Contains(e.Pointer) {
			return false
		}
		if e.Wheel.Y != 0 {
			return g.scrollBy(-e.Wheel.Y * 42)
		}
		return false
	case ui.EventKeyDown:
		return g.key(e)
	case ui.EventTextInput, ui.EventTextEditing:
		return g.edit(e)
	}
	return false
}

func (g *gallery) scrollBy(delta float32) bool {
	before := g.scroll
	g.scroll = min(g.maxScroll, max(0, g.scroll+delta))
	if before != g.scroll {
		g.hover = ""
		return true
	}
	return false
}

func (g *gallery) edit(e ui.Event) bool {
	if e.Type == ui.EventTextEditing && e.Text == "" {
		return g.cancelPreedit()
	}
	if g.intent().Mode == ui.TextInputNone {
		return false
	}
	e.Target = g.focus
	return g.editors[g.focus].box.HandleEvent(nil, e)
}

func (g *gallery) key(e ui.Event) bool {
	switch e.Key {
	case "Tab":
		if len(g.hits) == 0 {
			return false
		}
		i := slices.IndexFunc(g.hits, func(h hit) bool { return h.id == g.focus })
		next := g.hits[(i+1)%len(g.hits)]
		g.setFocus(next.id, true)
		g.reveal(next)
		return true
	case "F5":
		g.reloadTheme()
		return true
	case "F6":
		g.switchTheme()
		return true
	case "PageUp":
		return g.scrollBy(-max(40, g.body.Height-40))
	case "PageDown":
		return g.scrollBy(max(40, g.body.Height-40))
	}
	if g.edit(e) {
		return true
	}
	switch e.Key {
	case "Enter", "Space":
		if h, ok := g.find(g.focus); ok {
			return h.handleActivation(e)
		}
	case "ArrowLeft", "ArrowRight", "Home", "End":
		if g.focus == level {
			value := g.slider.Value()
			switch e.Key {
			case "ArrowLeft":
				value--
			case "ArrowRight":
				value++
			case "Home":
				value = 0
			case "End":
				value = 100
			}
			g.slider.SetValue(min(100, max(0, value)))
			return true
		}
	case "ArrowUp", "ArrowDown":
		if strings.HasPrefix(string(g.focus), "radio-") {
			next := ui.ID("radio-a")
			if g.focus == next {
				next = "radio-b"
			}
			g.radio.Select(next)
			g.setFocus(next, true)
			return true
		}
	}
	return false
}
