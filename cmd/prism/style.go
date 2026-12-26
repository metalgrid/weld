package main

import (
	"fmt"
	"math/bits"
	"path/filepath"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

type visualState = presentation.State

const (
	hovered  = presentation.Hovered
	focused  = presentation.Focused
	pressed  = presentation.Pressed
	checked  = presentation.Checked
	disabled = presentation.Disabled
)

type themeStyles struct {
	*presentation.Bindings
	dir string
}

func newThemeStyles(dir string, initial css.Theme) (*themeStyles, error) {
	classes := []struct {
		name   string
		states visualState
	}{
		{"window", 0}, {"header", 0}, {"toolbar", 0}, {"sidebar", 0}, {"panel", 0},
		{"tab", hovered | focused | pressed | checked}, {"nav", hovered | focused | pressed | checked},
		{"nav-group", hovered | focused | pressed},
		{"primary", hovered | focused | pressed | disabled}, {"button", hovered | focused | pressed | checked | disabled},
		{"input", hovered | focused | pressed}, {"check", hovered | focused | pressed | checked | disabled},
		{"radio", hovered | focused | pressed | checked | disabled}, {"switch", hovered | focused | pressed | checked | disabled},
		{"slider", hovered | focused | pressed}, {"progress", 0},
		{"table", 0}, {"column", hovered | focused | pressed}, {"row", hovered | focused | pressed | checked},
		{"statusbar", 0}, {"line", 0}, {"muted", 0}, {"title", 0}, {"caption", 0}, {"icon", 0},
		{"prism", 0}, {"ready", 0}, {"syncing", 0}, {"paused", 0}, {"error", 0},
	}
	specs := make([]presentation.SubjectSpec, 0, len(classes))
	for _, class := range classes {
		spec := presentation.SubjectSpec{Key: class.name, Classes: []string{class.name}}
		if class.name == "nav-group" {
			spec.Classes = []string{"nav", "nav-group"}
		}
		if class.name == "primary" || class.name == "button" || class.name == "nav" || class.name == "nav-group" {
			spec.Parts = []string{"label"}
			// These controls consume surface decorations, not Fill or Mark.
			// Leave those targets out so the content parts fit the cascade budget.
			spec = spec.WithSurfaceParts()
		}
		if class.name == "button" || class.name == "nav" || class.name == "nav-group" {
			spec.Parts = append(spec.Parts, "icon")
		}
		if class.name == "slider" {
			spec.Parts = presentation.SliderParts[:]
			spec.OmitDecorations = true
		}
		for state := visualState(1); state < disabled*2; state++ {
			if state & ^class.states != 0 || state&pressed != 0 && state&hovered == 0 || state&disabled != 0 && state & ^(disabled|checked) != 0 {
				continue
			}
			spec.States = append(spec.States, selectorState(state))
		}
		specs = append(specs, spec)
	}
	bindings, err := presentation.NewSubjectsWithValidator(specs, initial, validateFixedCells)
	if err != nil {
		return nil, err
	}
	t := &themeStyles{bindings, dir}
	if err := t.refresh(); err != nil {
		return nil, err
	}
	return t, nil
}

// Validate the same layouts used by the fixed gallery cells before either
// palette can be published or any frame can allocate font keys.
func validateFixedCells(frame presentation.Frame) error {
	fallback := styledFrame{frame}.style("window", 0).RGBA("color")
	slider := newGallerySlider(widget.NewSliderState())
	progress := newGalleryProgress(0)
	for _, cell := range [...]struct {
		class, kind string
		layout      func(*ui.LayoutContext, ui.Size, presentation.LayoutStyle) error
	}{
		{"primary", "button", newActionButton("theme-validation", "primary", "", nil).layoutInCell},
		{"button", "button", newActionButton("theme-validation", "button", "", nil).layoutInCell},
		{"nav", "button", newNavButton("theme-validation", "nav", "", icons.IconFolder, nil).layoutInCell},
		{"nav-group", "button", newNavButton("theme-validation", "nav-group", "", icons.IconFolder, nil).layoutInCell},
		{"input", "editor", newEditor("theme-validation").layoutInCell},
		{"title", "label", newChromeLabel("theme-validation", "title", "").layoutInCell},
		{"caption", "label", newChromeLabel("theme-validation", "caption", "").layoutInCell},
		{"muted", "label", newChromeLabel("theme-validation", "muted", "").layoutInCell},
		{"check", "checkbox", choiceCellValidator(widget.NewCheckbox("theme-validation", "", widget.NewCheckboxState(), widget.DefaultStyle(), nil))},
		{"radio", "radio", choiceCellValidator(widget.NewRadio("theme-validation", widget.NewRadioGroupState(), "", widget.DefaultStyle(), nil))},
		{"switch", "switch", choiceCellValidator(widget.NewSwitch("theme-validation", "", widget.NewSwitchState(), widget.DefaultStyle(), nil))},
		{"slider", "slider", func(ctx *ui.LayoutContext, box ui.Size, style presentation.LayoutStyle) error {
			style.FixedBorderBox = true
			_, err := presentation.LayoutBound(slider, ctx, ui.Constraints{Min: box, Max: box}, style)
			return err
		}},
		{"progress", "progress bar", func(ctx *ui.LayoutContext, box ui.Size, style presentation.LayoutStyle) error {
			style.FixedBorderBox = true
			_, err := presentation.LayoutBound(progress, ctx, ui.Constraints{Min: box, Max: box}, style)
			return err
		}},
	} {
		states, ok := frame.HostStates(cell.class)
		if !ok || states == 0 {
			return fmt.Errorf("prism: .%s %s has no compiled states", cell.class, cell.kind)
		}
		for states != 0 {
			state := presentation.State(bits.TrailingZeros64(states))
			binding, _ := frame.Lookup(cell.class, state)
			if err := cell.layout(nil, ui.Size{}, presentation.LayoutStyle{
				Binding: binding, TextColorFallback: fallback,
			}); err != nil {
				return fmt.Errorf("prism: .%s %s state %#x: %w", cell.class, cell.kind, state, err)
			}
			states &= states - 1
		}
	}
	return nil
}

func choiceCellValidator(target choiceTarget) func(*ui.LayoutContext, ui.Size, presentation.LayoutStyle) error {
	return func(ctx *ui.LayoutContext, box ui.Size, style presentation.LayoutStyle) error {
		style.FixedBorderBox = true
		// Isolate each state so a failure is reported against its own selector.
		// At runtime the pair consists of separately validated states.
		style.Choice = &presentation.ChoiceLayoutStyle{Bindings: [2]presentation.Binding{style.Binding, style.Binding}}
		_, err := presentation.LayoutBound(target, ctx, ui.Constraints{Min: box, Max: box}, style)
		return err
	}
}

// The gallery uses one latch flag for both toggled and selected controls.
func selectorState(state visualState) presentation.State {
	if state&checked != 0 {
		state |= presentation.Selected
	}
	return state
}

func (t *themeStyles) refresh() error {
	return t.ReloadFiles(filepath.Join(t.dir, "base.css"), filepath.Join(t.dir, "light.css"), filepath.Join(t.dir, "dark.css"))
}

type styledFrame struct{ presentation.Frame }

func (t *themeStyles) current() styledFrame {
	frame, _ := t.Snapshot() // A gallery theme is constructed only after successful publication.
	return styledFrame{frame}
}

func (f styledFrame) binding(class string, state visualState) presentation.Binding {
	if b, ok := f.Lookup(class, selectorState(state)); ok {
		return b
	}
	b, _ := f.Lookup(class, 0)
	return b
}

func (f styledFrame) style(class string, state visualState) presentation.Slots {
	return f.binding(class, state).Slots(presentation.Host)
}
