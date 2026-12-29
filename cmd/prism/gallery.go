package main

import (
	"fmt"
	"os"
	"slices"

	"github.com/metalgrid/weld/internal/css"
	editorinput "github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/presentation"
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
	cursors       hitCursors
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

const editorFontSize = 14

type editor struct {
	text *widget.TextState
	box  *widget.InputBox
}

func newEditor(id ui.ID) *editor {
	text := widget.NewTextState()
	style := widget.DefaultStyle()
	style.FontSize = editorFontSize
	box := widget.NewInputBox(id, text, style, nil)
	box.SetPlaceholder("Type here")
	return &editor{text: text, box: box}
}

func (ed *editor) layoutInCell(ctx *ui.LayoutContext, box ui.Size, style presentation.LayoutStyle) error {
	style.FixedBorderBox = true
	_, err := presentation.LayoutBound(ed.box, ctx, ui.Constraints{Min: box, Max: box}, style)
	return err
}

func (ed *editor) handleEvent(e ui.Event, mods editorinput.Modifiers) bool {
	// Prism already owns focus and capture. This context is only for this
	// dispatch, so modifiers cannot carry over to another key or text event.
	ctx := &ui.EventContext{}
	editorinput.SetKeys(ctx, mods)
	e.Target = ed.box.ID()
	return ed.box.HandleEvent(ctx, e)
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
	pressCursor  ui.Cursor
	keyboard     bool
	editors      map[ui.ID]*editor
	buttons      [4]actionButton
	reloadButton actionButton
	resetButton  actionButton
	themeButton  actionButton
	levelDown    actionButton
	levelUp      actionButton
	sidebar      sidebarButtons
	tabs         *widget.TabState
	slider       *widget.SliderState
	levelControl *widget.Slider
	levelRouter  ui.Router
	galleryOpen  bool
	controlsOpen bool
	latched      bool
	selected     int
	sortBy       int
	descending   bool
	activations  int
	message      string
	problem      bool

	headerTitle    chromeLabel
	headerCaption  chromeLabel
	toolbarSamples chromeLabel
	footerBackend  chromeLabel

	checks         [3]*widget.CheckboxState
	checkboxes     [3]*widget.Checkbox
	switches       [3]*widget.SwitchState
	switchControls [3]*widget.Switch
	radio          *widget.RadioGroupState
	radios         [3]*widget.Radio
}

func newGallery(dir string, initial css.Theme) (*gallery, error) {
	theme, err := newThemeStyles(dir, initial)
	if err != nil {
		return nil, fmt.Errorf("prism: load theme: %w", err)
	}
	g := &gallery{
		theme: theme, tabs: widget.NewTabState(), radio: widget.NewRadioGroupState(),
		galleryOpen: true, controlsOpen: true,
		editors: map[ui.ID]*editor{
			"sample": newEditor("sample"),
			"editor": newEditor("editor"),
		},
	}
	if err := g.initSlider(); err != nil {
		return nil, err
	}
	g.initButtons()
	g.initSidebar()
	g.headerTitle = newChromeLabel("header-title", "title", "Weld — Widget gallery")
	g.headerCaption = newChromeLabel("header-caption", "caption", "P R I S M   /   G A L L E R Y")
	g.toolbarSamples = newChromeLabel("toolbar-samples", "muted", "Widget samples")
	g.footerBackend = newChromeLabel("footer-backend", "caption", "")
	g.initChoices()
	g.reset()
	g.tabs.Select(basics)
	g.setFocus("editor", true)
	g.message = "Styles loaded"
	return g, nil
}

func (g *gallery) initChoices() {
	style := widget.DefaultStyle()
	for i, suffix := range [...]ui.ID{"a", "b", "disabled"} {
		g.checks[i] = widget.NewCheckboxState()
		g.switches[i] = widget.NewSwitchState()
		g.checkboxes[i] = widget.NewCheckbox("check-"+suffix, "", g.checks[i], style, nil)
		g.switchControls[i] = widget.NewSwitch("switch-"+suffix, "", g.switches[i], style, nil)
		g.radios[i] = widget.NewRadio("radio-"+suffix, g.radio, "", style, nil)
	}
	g.checks[2].SetChecked(true)
	meta := ui.StateMetadata{Disabled: true}
	g.checkboxes[2].SetStateMetadata(meta)
	g.switchControls[2].SetStateMetadata(meta)
	g.radios[2].SetStateMetadata(meta)
}

func (g *gallery) reset() {
	g.cancelPreedit()
	g.editors["sample"].text.SetText("Text input")
	g.editors["editor"].text.SetText("Focused input")
	g.checks[0].SetChecked(true)
	g.checks[1].SetChecked(false)
	g.switches[0].SetChecked(true)
	g.switches[1].SetChecked(false)
	g.radio.Select(g.radios[0].ID())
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
		if old := g.editors[g.focus]; old != nil {
			if g.press == g.focus {
				g.cancelPress()
			}
			old.box.SetStateMetadata(ui.StateMetadata{})
		}
	}
	g.focus, g.keyboard = id, keyboard
	if ed := g.editors[id]; ed != nil {
		ed.box.SetStateMetadata(ui.StateMetadata{Focus: true})
	}
}

func (g *gallery) intent() ui.TextInputIntent {
	ed := g.editors[g.focus]
	if ed == nil || !g.editorVisible(g.focus) {
		return ui.TextInputIntent{}
	}
	return ed.box.TextInputIntent(nil)
}

func (g *gallery) editorVisible(id ui.ID) bool {
	// Use the latest layout, not the caret report, which only exists for
	// the editor that was focused when paint commands were generated.
	h, ok := g.find(id)
	return ok && valid(g.body) &&
		max(h.rect.X, g.body.X) < min(h.rect.X+h.rect.Width, g.body.X+g.body.Width) &&
		max(h.rect.Y, g.body.Y) < min(h.rect.Y+h.rect.Height, g.body.Y+g.body.Height)
}

func (g *gallery) cancelPreedit() bool {
	ed := g.editors[g.focus]
	return ed != nil && ed.handleEvent(ui.Event{
		Type: ui.EventTextEditing, EditStart: -1, EditLength: -1,
	}, editorinput.Modifiers{})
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

func (g *gallery) routeSlider(e ui.Event, h hit) bool {
	// The gallery owns focus and capture. The private router supplies the
	// context Slider needs to accept a press, and receives only slider events.
	e.Target = h.id
	switch e.Type {
	case ui.EventPointerDown, ui.EventPointerMove, ui.EventPointerUp:
		e.Pointer.X -= h.rect.X
		e.Pointer.Y -= h.rect.Y
	}
	handled, err := g.levelRouter.Route(e)
	return err == nil && handled
}

func (g *gallery) routeEditorPointer(e ui.Event, h hit, mods editorinput.Modifiers) bool {
	e.Pointer.X -= h.rect.X
	e.Pointer.Y -= h.rect.Y
	return g.editors[h.id].handleEvent(e, mods)
}

func (g *gallery) cancelPress() {
	if ed := g.editors[g.press]; ed != nil {
		ed.handleEvent(ui.Event{Type: ui.EventPointerCancel}, editorinput.Modifiers{})
	}
	g.levelRouter.CancelPointer()
	g.press = ""
}

func (g *gallery) event(e ui.Event) bool {
	return g.eventWithModifiers(e, editorinput.Modifiers{})
}

func (g *gallery) eventWithModifiers(e ui.Event, mods editorinput.Modifiers) bool {
	switch e.Type {
	case ui.EventPointerCancel:
		changed := g.hover != "" || g.press != ""
		g.cancelPress()
		g.hover = ""
		return changed
	case ui.EventPointerMove:
		id := g.hitAt(e.Pointer).id
		changed := id != g.hover
		g.hover = id
		if captured, ok := g.find(g.press); ok {
			switch {
			case captured.id == level:
				before := g.slider.Value()
				g.routeSlider(e, captured)
				changed = changed || before != g.slider.Value()
			case g.editors[captured.id] != nil:
				changed = g.routeEditorPointer(e, captured, mods) || changed
			}
		}
		return changed
	case ui.EventPointerDown:
		h := g.hitAt(e.Pointer)
		if g.press != "" {
			g.cancelPress()
		}
		g.hover = h.id
		g.setFocus(h.id, false)
		g.press = h.id
		if h.id == level || g.editors[h.id] != nil {
			g.pressCursor = g.hitCursor(h, e.Pointer)
		}
		switch {
		case h.id == level:
			if !g.routeSlider(e, h) {
				g.press = ""
			}
		case g.editors[h.id] != nil:
			if !g.routeEditorPointer(e, h, mods) {
				g.press = ""
			}
		}
		return true
	case ui.EventPointerUp:
		h := g.hitAt(e.Pointer)
		owner := g.press
		g.hover, g.press = h.id, ""
		if ed := g.editors[owner]; ed != nil {
			if captured, ok := g.find(owner); ok {
				g.routeEditorPointer(e, captured, mods)
			} else {
				ed.handleEvent(ui.Event{Type: ui.EventPointerCancel}, editorinput.Modifiers{})
			}
		} else if owner == level {
			if captured, ok := g.find(level); ok {
				g.routeSlider(e, captured)
			} else {
				g.levelRouter.CancelPointer()
			}
		} else if owner != "" && owner == h.id {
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
		return g.key(e, mods)
	case ui.EventTextInput, ui.EventTextEditing:
		return g.edit(e, editorinput.Modifiers{})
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

func (g *gallery) edit(e ui.Event, mods editorinput.Modifiers) bool {
	if e.Type == ui.EventTextEditing && e.Text == "" {
		return g.cancelPreedit()
	}
	if g.intent().Mode == ui.TextInputNone {
		return false
	}
	return g.editors[g.focus].handleEvent(e, mods)
}

func (g *gallery) key(e ui.Event, mods editorinput.Modifiers) bool {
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
	if g.edit(e, mods) {
		return true
	}
	switch e.Key {
	case "Enter", "Space":
		if h, ok := g.find(g.focus); ok {
			return h.handleActivation(e)
		}
	case "ArrowLeft", "ArrowRight", "Home", "End":
		if g.focus == level {
			if h, ok := g.find(level); ok {
				return g.routeSlider(e, h)
			}
		}
	case "ArrowUp":
		return g.moveRadio(-1)
	case "ArrowDown":
		return g.moveRadio(1)
	}
	return false
}

func (g *gallery) moveRadio(delta int) bool {
	current := slices.IndexFunc(g.radios[:], func(r *widget.Radio) bool { return r.ID() == g.focus })
	if current < 0 {
		return false
	}
	var ctx *ui.EventContext
	if h, ok := g.find(g.focus); !ok || ctx.IsDisabled(h.target) {
		return false
	}
	// The arrows move relative to the focused option, not the selected one.
	// Use the destination hit so selection goes through its widget handler.
	n := len(g.radios)
	for step := 1; step < n; step++ {
		next := g.radios[(current+n+step*delta)%n].ID()
		if h, ok := g.find(next); ok && h.handleActivation(ui.Event{Type: ui.EventKeyDown, Key: "Enter"}) {
			g.setFocus(next, true)
			return true
		}
	}
	return false
}
