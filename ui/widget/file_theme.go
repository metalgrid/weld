package widget

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// FileTheme holds two compiled palettes for a fixed set of widgets. Use it
// on the UI thread between frames, and lay out again after a successful change.
// A FileTheme must be created with LoadFileTheme.
type FileTheme struct {
	bindings          *presentation.Bindings
	base, light, dark string
}

const fileThemeInteractionCount = 16

var fileThemeStates = func() [2*fileThemeInteractionCount - 1]presentation.State {
	var states [2*fileThemeInteractionCount - 1]presentation.State
	flags := [...]presentation.State{presentation.Hovered, presentation.Focused, presentation.Pressed, presentation.Disabled, presentation.Checked}
	for i := 1; i <= len(states); i++ {
		for bit, flag := range flags {
			if i&(1<<bit) != 0 {
				states[i-1] |= flag
			}
		}
	}
	return states
}()

// LoadFileTheme reads three trusted local CSS files, validates both palettes,
// and attaches the light palette to elements. It snapshots IDs, classes, and
// style defaults. Only the listed elements are attached; tab panels keep
// their own styles unless explicitly attached. If loading fails, all previous
// attachments are left intact.
//
// Supported elements are Button, Label, InputBox, PasswordBox, Checkbox, Radio,
// Switch, Slider, ProgressBar, List, Tree, DataTable, Tabs, Dropdown, FontPicker,
// FontSizePicker, and RadioGroup. Use ordinary Layout; attached elements ignore
// LayoutContext.StyleSheet and inline declarations. A Dropdown's owned search
// field and a RadioGroup's owned radio options use their host's resolved style
// without its margin. They are not separate selector targets.
func LoadFileTheme(base, light, dark string, elements ...ui.Element) (*FileTheme, error) {
	const maxElements = (css.MaxSubjects - 1) / fileThemeInteractionCount // One subject is reserved for :root.
	if len(elements) == 0 || len(elements) > maxElements {
		return nil, fmt.Errorf("widget: file theme requires 1 to %d elements, got %d", maxElements, len(elements))
	}

	type attachment struct {
		metadata *styleMetadata
		binding  *hostCSSBinding
	}
	attachments := make([]attachment, len(elements))
	specs := make([]compiledHostSpec, len(elements))
	ids := make(map[ui.ID]int, len(elements))
	for i, element := range elements {
		meta, states, parts, err := fileThemeRegistration(element)
		if err != nil {
			return nil, fmt.Errorf("widget: file theme element %d: %w", i+1, err)
		}
		id := element.ID()
		if id == "" {
			return nil, fmt.Errorf("widget: file theme element %d: element ID must not be empty", i+1)
		}
		if previous, exists := ids[id]; exists {
			return nil, fmt.Errorf("widget: file theme elements %d and %d: duplicate element ID %.32q", previous+1, i+1, id)
		}
		ids[id] = i
		attachments[i].metadata = meta
		defaults := meta.defaultStyle.clone()
		defaults.FontPath = strings.Clone(defaults.FontPath)
		if defaults.Background != nil {
			defaults.Background.Path = strings.Clone(defaults.Background.Path)
		}
		specs[i] = compiledHostSpec{
			subject: presentation.SubjectSpec{
				Key: strconv.Itoa(i), Type: meta.typeName, ID: string(id), Classes: meta.classes,
				States: states, Parts: parts, OmitDecorations: true,
			},
			defaults: defaults,
		}
	}

	bindings, err := newCompiledHostBindings(specs, css.ThemeLight)
	if err != nil {
		return nil, fmt.Errorf("widget: file theme registration: %w", err)
	}
	if err := bindings.ReloadFiles(base, light, dark); err != nil {
		return nil, fmt.Errorf("widget: load file theme: %w", err)
	}
	for i, spec := range specs {
		binding, err := newHostCSSBinding(bindings, spec.subject.Key, spec.subject.Type)
		if err != nil {
			return nil, fmt.Errorf("widget: file theme attach element %d: %w", i+1, err)
		}
		binding.defaults = new(spec.defaults)
		attachments[i].binding = binding
	}
	for _, attachment := range attachments {
		attachment.metadata.hostBinding = attachment.binding
	}
	return &FileTheme{bindings: bindings, base: strings.Clone(base), light: strings.Clone(light), dark: strings.Clone(dark)}, nil
}

func fileThemeRegistration(element ui.Element) (*styleMetadata, []presentation.State, []string, error) {
	value := reflect.ValueOf(element)
	switch value.Kind() {
	case reflect.Invalid:
		return nil, nil, nil, errors.New("nil element")
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return nil, nil, nil, fmt.Errorf("nil element (%T)", element)
		}
	}
	states := fileThemeStates[:fileThemeInteractionCount-1]
	var parts []string
	switch element.(type) {
	case *Switch:
		parts = []string{"track", "thumb"}
		states = fileThemeStates[:]
	case *Checkbox, *Radio:
		states = fileThemeStates[:]
	case *Button, *Label, *InputBox, *PasswordBox, *Slider, *ProgressBar, *List, *Tree, *DataTable, *Tabs, *Dropdown,
		*FontPicker, *FontSizePicker, *RadioGroup:
	default:
		return nil, nil, nil, fmt.Errorf("unsupported element type %T", element)
	}
	// The supported concrete types all embed styleMetadata.
	return element.(interface{ fileThemeMetadata() *styleMetadata }).fileThemeMetadata(), states, parts, nil
}

func (m *styleMetadata) fileThemeMetadata() *styleMetadata { return m }

// Reload rereads all three paths and validates both palettes. It preserves the
// active variant and leaves the previous palettes in place on failure.
func (t *FileTheme) Reload() error {
	if t == nil || t.bindings == nil {
		return errors.New("widget: file theme is not loaded")
	}
	if err := t.bindings.ReloadFiles(t.base, t.light, t.dark); err != nil {
		return fmt.Errorf("widget: reload file theme: %w", err)
	}
	return nil
}

// SetDark selects a previously compiled palette without rereading the files.
func (t *FileTheme) SetDark(dark bool) error {
	if t == nil || t.bindings == nil {
		return errors.New("widget: file theme is not loaded")
	}
	theme := css.ThemeLight
	if dark {
		theme = css.ThemeDark
	}
	return t.bindings.SwitchTheme(theme)
}
