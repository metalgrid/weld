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
// their own styles unless explicitly attached. Up to 4,096 elements can be
// registered, subject to the stylesheet compiler's resource limits. A Slider
// reserves 11 optional part names in the 32,768-part aggregate budget. Rules
// targeting those parts can also use more of the 1,024 representative slots,
// so themes with many Sliders can reach a limit before 4,096 elements. If
// loading fails, all previous attachments are left intact.
//
// Supported elements are Button, Label, InputBox, PasswordBox, Checkbox, Radio,
// Switch, Slider, ProgressBar, List, Tree, DataTable, Tabs, Dropdown, FontPicker,
// FontSizePicker, and RadioGroup. Use ordinary Layout with attached elements.
// A Dropdown's owned search field and a RadioGroup's owned radio options use
// their host's resolved style without its margin. They are not separate
// selector targets.
func LoadFileTheme(base, light, dark string, elements ...ui.Element) (*FileTheme, error) {
	if len(elements) == 0 || len(elements) > css.MaxSparseHosts {
		return nil, fmt.Errorf("widget: file theme requires 1 to %d elements, got %d", css.MaxSparseHosts, len(elements))
	}

	type attachment struct {
		metadata *styleMetadata
		binding  *hostCSSBinding
	}
	attachments := make([]attachment, len(elements))
	subjects := make([]presentation.SubjectSpec, len(elements))
	ids := make(map[ui.ID]int, len(elements))
	switchParts := []string{"track", "thumb"}
	rowParts := []string{"row"}
	tabParts := []string{"tab"}
	tableParts := []string{"header", "cell"}
	dropdownParts := []string{"option", "search"}
	radioGroupParts := []string{"option"}
	sliderParts := []string{
		"track", "range", "thumb",
		"track-top", "track-highlight", "track-shadow", "track-glow",
		"thumb-top", "thumb-highlight", "thumb-shadow", "thumb-glow",
	}
	progressParts := []string{"track", "range"}
	buttonParts := []string{"label"}
	for i, element := range elements {
		meta, err := fileThemeMetadata(element)
		if err != nil {
			return nil, fmt.Errorf("widget: file theme element %d: %w", i+1, err)
		}
		id := element.ID()
		if id == "" {
			return nil, fmt.Errorf("widget: file theme element %d: element ID must not be empty", i+1)
		}
		// Bound the ID before hashing it. Presentation checks the full identity budget.
		const maxIDBytes = 4096
		if len(id) > maxIDBytes {
			return nil, fmt.Errorf("widget: file theme element %d: element ID size limit exceeded (%d bytes)", i+1, maxIDBytes)
		}
		if previous, exists := ids[id]; exists {
			return nil, fmt.Errorf("widget: file theme elements %d and %d: duplicate element ID %.32q", previous+1, i+1, id)
		}
		ids[id] = i
		attachments[i].metadata = meta
		states := fileThemeStates[:fileThemeInteractionCount-1]
		if _, ok := element.(fileThemeChoice); ok {
			states = fileThemeStates[:]
		}
		var parts, optionalParts []string
		var decorations bool
		switch widget := element.(type) {
		case *Button:
			optionalParts, decorations = buttonParts, true
		case *InputBox, *PasswordBox, *Checkbox, *Radio:
			decorations = true
		case *Switch:
			parts, decorations = switchParts, true
		case *List, *Tree:
			optionalParts = rowParts
		case *Tabs:
			optionalParts = tabParts
		case *DataTable:
			optionalParts = tableParts
		case *Dropdown:
			optionalParts = dropdownParts[:1]
			if widget.Searchable() {
				optionalParts = dropdownParts
			}
		case *RadioGroup:
			optionalParts = radioGroupParts
		case *Slider:
			optionalParts = sliderParts
		case *ProgressBar:
			optionalParts, decorations = progressParts, true
		}
		subjects[i] = presentation.SubjectSpec{
			Key: strconv.Itoa(i), Type: meta.typeName, ID: string(id), Classes: meta.classes,
			States: states, Parts: parts, OptionalParts: optionalParts, OmitDecorations: true, OptionalDecorations: decorations,
		}
	}

	hosts := make(compiledHosts, len(elements))
	bindings, err := presentation.NewSparseSubjectsWithValidator(subjects, css.ThemeLight, hosts.validateRepresentatives)
	if err != nil {
		return nil, fmt.Errorf("widget: file theme registration: %w", err)
	}
	for i, subject := range subjects {
		defaults := attachments[i].metadata.defaultStyle.clone()
		// A short path may retain a much larger caller string.
		defaults.FontPath = strings.Clone(defaults.FontPath)
		if defaults.Background != nil {
			defaults.Background.Path = strings.Clone(defaults.Background.Path)
		}
		// The validator needs only the key, type, and an owned style, not the identity or states.
		hosts[i] = compiledHostSpec{
			subject:  presentation.SubjectSpec{Key: subject.Key, Type: subject.Type},
			defaults: defaults,
		}
	}
	if err := bindings.ReloadFiles(base, light, dark); err != nil {
		return nil, fmt.Errorf("widget: load file theme: %w", err)
	}
	for i := range hosts {
		host := &hosts[i]
		binding, err := newHostCSSBinding(bindings, host.subject.Key, host.subject.Type)
		if err != nil {
			return nil, fmt.Errorf("widget: file theme attach element %d: %w", i+1, err)
		}
		binding.defaults = &host.defaults
		attachments[i].binding = binding
	}
	for _, attachment := range attachments {
		attachment.metadata.hostBinding = attachment.binding
	}
	return &FileTheme{bindings: bindings, base: strings.Clone(base), light: strings.Clone(light), dark: strings.Clone(dark)}, nil
}

type fileThemeChoice interface {
	checkedForStyle() (bool, error)
}

func fileThemeMetadata(element ui.Element) (*styleMetadata, error) {
	value := reflect.ValueOf(element)
	switch value.Kind() {
	case reflect.Invalid:
		return nil, errors.New("nil element")
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return nil, fmt.Errorf("nil element (%T)", element)
		}
	}
	switch element.(type) {
	case *Button, *Label, *InputBox, *PasswordBox, *Checkbox, *Radio, *Switch, *Slider, *ProgressBar, *List, *Tree,
		*DataTable, *Tabs, *Dropdown, *FontPicker, *FontSizePicker, *RadioGroup:
	default:
		return nil, fmt.Errorf("unsupported element type %T", element)
	}
	// The supported concrete types all embed styleMetadata.
	return element.(interface{ fileThemeMetadata() *styleMetadata }).fileThemeMetadata(), nil
}

func (m *styleMetadata) fileThemeMetadata() *styleMetadata { return m }

// HostStyle returns an owned snapshot of the element's compiled host style for
// the active palette and current selector state. It uses the ID, classes, and
// defaults frozen by LoadFileTheme.
// The snapshot excludes named parts and host properties not represented by
// Style, such as width, height, and border width/color. For Button, InputBox,
// and PasswordBox, unequal effective padding projects to the constructor's
// scalar padding; ordinary Layout uses the resolved CSS edges.
//
// Call HostStyle on the UI thread. It does not lay out the widget, measure
// text, or visit children. You may edit the result and pass it to LayoutResolved
// without changing the theme or later HostStyle results.
//
// HostStyle returns an error if the theme is not loaded, the element is nil or
// unsupported, the element is not currently attached to this theme, or a
// Checkbox, Radio, or Switch is missing the state needed for its checked selector.
func (t *FileTheme) HostStyle(element ui.Element) (Style, error) {
	if t == nil || t.bindings == nil {
		return Style{}, errors.New("widget: file theme is not loaded")
	}
	meta, err := fileThemeMetadata(element)
	if err != nil {
		return Style{}, fmt.Errorf("widget: file theme host style: %w", err)
	}
	if meta.hostBinding == nil {
		return Style{}, fmt.Errorf("widget: file theme host %.32q is not attached", element.ID())
	}
	if meta.hostBinding.bindings != t.bindings {
		return Style{}, fmt.Errorf("widget: file theme host %.32q is attached to a different theme", element.ID())
	}
	var checked bool
	if choice, ok := element.(fileThemeChoice); ok {
		checked, err = choice.checkedForStyle()
		if err != nil {
			return Style{}, err
		}
	}
	return meta.resolveHostStyle(element, checked)
}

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
