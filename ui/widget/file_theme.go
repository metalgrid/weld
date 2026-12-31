package widget

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strconv"
	"strings"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/cursorstyle"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// FileTheme holds two compiled palettes for a fixed set of elements. Use it
// on the UI thread between frames, and lay out again after a successful change.
// Create a FileTheme with LoadFileTheme or LoadThemeFS.
type FileTheme struct {
	bindings  *presentation.Bindings
	resources *themeResources
	files     *css.ThemeFiles // Keep FileTheme comparable for map-backed sources.
}

const (
	fileThemeCursorStateCount = 8
	fileThemeInteractionCount = 16
)

var fileThemeStates = func() [2*fileThemeInteractionCount - 1]presentation.State {
	var states [2*fileThemeInteractionCount - 1]presentation.State
	// Keep the cursor flags first, then add disabled and checked for widgets.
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

// LoadFileTheme reads three trusted local CSS files and compiles base followed
// by light and base followed by dark. After both palettes validate, it attaches
// the light palette to elements. It snapshots selector identities (type, ID,
// and classes) and widget style defaults. Only the listed elements are attached.
// Tab panels keep their own styles unless explicitly attached. Up to 4,096 elements can be
// registered, subject to the stylesheet compiler's resource limits. A Slider
// reserves 11 optional part names in the 32,768-part aggregate budget. Rules
// targeting those parts can also use more of the 1,024 representative slots,
// so themes with many Sliders can reach a limit before 4,096 elements. If
// loading fails, all previous attachments are left intact.
//
// Supported elements are Button, Label, Paragraph, TextArea, InputBox, PasswordBox, Checkbox, Radio,
// Switch, Slider, ProgressBar, List, Tree, DataTable, Table, VirtualView, Tabs,
// ScrollView, OverlayHost, Menu, Popover, Dropdown, FontPicker, FontSizePicker,
// and RadioGroup. A custom element that embeds CursorStyle
// and provides style metadata can attach for host cursor styling only.
// Use ordinary Layout with attached widgets.
// A Dropdown's owned search field and a RadioGroup's owned radio options use
// their host's resolved style without its margin. They are not separate
// selector targets.
func LoadFileTheme(base, light, dark string, elements ...ui.Element) (*FileTheme, error) {
	return ThemeOptions{}.LoadFileTheme(base, light, dark, elements...)
}

// LoadFileTheme loads custom subjects and widgets in the same file theme.
func (o ThemeOptions) LoadFileTheme(base, light, dark string, elements ...ui.Element) (*FileTheme, error) {
	return o.loadTheme(css.ThemeFiles{Base: base, Light: light, Dark: dark}, elements)
}

// LoadThemeFS works like [LoadFileTheme] but reads relative names from a trusted
// application file system, such as embed.FS. Use slash-separated file names
// without a colon, backslash, NUL, empty component, "." or "..".
// The theme retains assets for Reload. The caller owns the file system.
// Weld closes each file after reading it and never falls back to local paths.
func LoadThemeFS(assets fs.FS, base, light, dark string, elements ...ui.Element) (*FileTheme, error) {
	return ThemeOptions{}.LoadThemeFS(assets, base, light, dark, elements...)
}

// LoadThemeFS loads custom subjects and widgets from a trusted file system.
func (o ThemeOptions) LoadThemeFS(assets fs.FS, base, light, dark string, elements ...ui.Element) (*FileTheme, error) {
	value := reflect.ValueOf(assets)
	if assets == nil || (value.Kind() == reflect.Pointer && value.IsNil()) {
		return nil, fmt.Errorf("widget: missing theme file system: %w", fs.ErrInvalid)
	}
	return o.loadTheme(css.ThemeFiles{FS: assets, Base: base, Light: light, Dark: dark}, elements)
}

func (o ThemeOptions) loadTheme(files css.ThemeFiles, elements []ui.Element) (*FileTheme, error) {
	if (len(elements) == 0 && len(o.Subjects) == 0) || len(elements) > css.MaxSparseHosts {
		return nil, fmt.Errorf("widget: file theme requires 1 to %d elements, got %d", css.MaxSparseHosts, len(elements))
	}

	if len(o.Subjects) > css.MaxSparseHosts-len(elements) {
		return nil, fmt.Errorf("widget: file theme exceeds %d total subjects", css.MaxSparseHosts)
	}
	type attachment struct {
		metadata  *styleMetadata
		binding   *hostCSSBinding
		hostIndex int
		cursor    *cursorSlot
	}
	attachments := make([]attachment, len(elements))
	var builtinCount int
	subjects := make([]presentation.SubjectSpec, len(elements), len(elements)+len(o.Subjects))
	ids := make(map[ui.ID]int, len(elements))
	switchParts := []string{"track", "thumb"}
	rowParts := []string{"row", "selection"}
	tabParts := []string{"tab"}
	tableParts := []string{"header", "cell"}
	dropdownParts := []string{"option", "selection", "search"}
	radioGroupParts := []string{"option"}
	progressParts := []string{"track", "range"}
	buttonParts := []string{"label", "icon"}
	for i, element := range elements {
		if err := validateFileThemeElement(element); err != nil {
			return nil, fmt.Errorf("widget: file theme element %d: %w", i+1, err)
		}
		meta := fileThemeMetadata(element)
		var identity ui.StyleMetadata
		if meta != nil {
			builtinCount++
			identity = ui.StyleMetadata{Type: meta.typeName, Classes: meta.classes}
			attachments[i].metadata = meta
		} else {
			slot := cursorstyle.SlotFor[ui.Cursor](element)
			if slot == nil {
				return nil, fmt.Errorf("widget: file theme element %d: unsupported element type %T", i+1, element)
			}
			provider, ok := element.(ui.StyleMetadataProvider)
			if !ok {
				return nil, fmt.Errorf("widget: file theme element %d: %T is missing style metadata", i+1, element)
			}
			identity = provider.StyleMetadata()
			if strings.TrimSpace(identity.Type) == "" || strings.ContainsRune(identity.Type, 0) {
				return nil, fmt.Errorf("widget: file theme element %d: %T has an invalid style metadata type", i+1, element)
			}
			attachments[i].cursor = slot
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
		// Custom cursor hosts query hover, focus and active only. Disabled
		// controls use the default arrow without consulting the palette.
		states := fileThemeStates[:fileThemeCursorStateCount-1]
		if meta != nil {
			states = fileThemeStates[:fileThemeInteractionCount-1]
			if _, ok := element.(fileThemeChoice); ok {
				states = fileThemeStates[:]
			}
		}
		var parts, optionalParts []string
		var decorations bool
		switch widget := element.(type) {
		case *TextArea:
			optionalParts = []string{"selection"}
		case *Button:
			optionalParts, decorations = buttonParts, true
		case *InputBox, *PasswordBox, *Checkbox, *Radio:
			decorations = true
		case *Switch:
			parts, decorations = switchParts, true
		case *List, *Tree:
			optionalParts = rowParts
		case *Tabs:
			// The optional built-in fill styles the selected underline.
			optionalParts, decorations = tabParts, true
		case *DataTable:
			optionalParts = tableParts
		case *Table:
			optionalParts = []string{"header", "cell", "selection", "disabled", "track", "thumb", "editor", "error"}
		case *VirtualView:
			optionalParts = []string{"row", "selection", "track", "thumb"}
			if widget.typeName == "data-table" {
				optionalParts = []string{"header", "cell", "selection", "track", "thumb"}
			}
		case *Dropdown:
			optionalParts = dropdownParts[:2]
			if widget.Searchable() {
				optionalParts = dropdownParts
			}
		case *RadioGroup:
			optionalParts = radioGroupParts
		case *OverlayHost:
			optionalParts = []string{"backdrop"}
		case *ScrollView, *Popover:
			optionalParts = []string{"track", "thumb"}
		case *Menu:
			optionalParts = []string{"selection", "disabled", "separator"}
		case *Slider:
			optionalParts = presentation.SliderParts[:]
		case *ProgressBar:
			optionalParts, decorations = progressParts, true
		}
		subjects[i] = presentation.SubjectSpec{
			Key: "\x00" + strconv.Itoa(i), Type: identity.Type, ID: string(id), Classes: identity.Classes,
			States: states, Parts: parts, OptionalParts: optionalParts, OmitDecorations: true, OptionalDecorations: decorations,
		}
	}

	hosts := make(compiledHosts, 0, builtinCount)
	for i, subject := range subjects {
		attachment := &attachments[i]
		if attachment.metadata == nil {
			continue
		}
		defaults := attachment.metadata.defaultStyle.clone()
		// A short path may retain a much larger caller string.
		defaults.FontPath = strings.Clone(defaults.FontPath)
		if defaults.Background != nil {
			defaults.Background.Path = strings.Clone(defaults.Background.Path)
		}
		// The validator needs only the key, type, and an owned style, not the identity or states.
		attachment.hostIndex = len(hosts)
		hosts = append(hosts, compiledHostSpec{
			subject:  presentation.SubjectSpec{Key: subject.Key, Type: subject.Type},
			defaults: defaults,
		})
	}
	for i, s := range o.Subjects {
		spec, err := s.spec()
		if err != nil {
			return nil, fmt.Errorf("widget: custom subject %d: %w", i+1, err)
		}
		subjects = append(subjects, spec)
	}
	resources, err := o.snapshotResources()
	if err != nil {
		return nil, err
	}
	validate := func(frame presentation.Frame) error {
		if err := resources.validate(frame, hosts); err != nil {
			return err
		}
		return hosts.validateRepresentatives(frame)
	}
	bindings, err := presentation.NewSparseSubjectsWithValidator(subjects, css.ThemeLight, validate)
	if err != nil {
		return nil, fmt.Errorf("widget: file theme registration: %w", err)
	}
	theme := &FileTheme{bindings: bindings, files: &files, resources: resources}
	if err := theme.reload(); err != nil {
		return nil, fmt.Errorf("widget: load file theme: %w", err)
	}
	for i := range attachments {
		attachment := &attachments[i]
		if attachment.metadata == nil {
			continue
		}
		host := &hosts[attachment.hostIndex]
		binding, err := newHostCSSBinding(bindings, host.subject.Key, host.subject.Type)
		if err != nil {
			return nil, fmt.Errorf("widget: file theme attach element %d: %w", i+1, err)
		}
		binding.defaults = &host.defaults
		binding.resources = resources
		attachment.binding = binding
	}
	for i, attachment := range attachments {
		if attachment.cursor != nil {
			binding := cursorStyleBinding{bindings: bindings, key: subjects[i].Key}
			cursorstyle.Bind(attachment.cursor, binding.lookup)
		} else {
			attachment.metadata.hostBinding = attachment.binding
		}
	}
	theme.files.Base = strings.Clone(files.Base)
	theme.files.Light = strings.Clone(files.Light)
	theme.files.Dark = strings.Clone(files.Dark)
	return theme, nil
}

type fileThemeChoice interface {
	checkedForStyle() (bool, error)
}

func validateFileThemeElement(element ui.Element) error {
	value := reflect.ValueOf(element)
	switch value.Kind() {
	case reflect.Invalid:
		return errors.New("nil element")
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return fmt.Errorf("nil element (%T)", element)
		}
	}
	return nil
}

func fileThemeMetadata(element ui.Element) *styleMetadata {
	switch element.(type) {
	case *Button, *Label, *Paragraph, *TextArea, *InputBox, *PasswordBox, *Checkbox, *Radio, *Switch, *Slider, *ProgressBar, *List, *Tree,
		*DataTable, *Table, *VirtualView, *Tabs, *ScrollView, *OverlayHost, *Menu, *Popover, *Dropdown, *FontPicker, *FontSizePicker, *RadioGroup:
		// The supported concrete types all embed styleMetadata.
		return element.(interface{ fileThemeMetadata() *styleMetadata }).fileThemeMetadata()
	default:
		return nil
	}
}

func (m *styleMetadata) fileThemeMetadata() *styleMetadata { return m }

// HostStyle returns an owned snapshot of the element's compiled host style for
// the active palette and current selector state. It uses the ID, classes, and
// defaults frozen by LoadFileTheme. Custom CursorStyle hosts are not supported.
// The snapshot excludes named parts and host properties not represented by
// Style, such as width, height, alignment, and border width/color. For Button,
// InputBox, PasswordBox, Paragraph, TextArea, and Label with explicit justify-content,
// unequal effective padding projects to the constructor's scalar padding;
// ordinary Layout uses the resolved CSS edges.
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
	if err := validateFileThemeElement(element); err != nil {
		return Style{}, fmt.Errorf("widget: file theme host style: %w", err)
	}
	meta := fileThemeMetadata(element)
	if meta == nil {
		return Style{}, fmt.Errorf("widget: file theme host style: unsupported element type %T", element)
	}
	if meta.hostBinding == nil {
		return Style{}, fmt.Errorf("widget: file theme host %.32q is not attached", element.ID())
	}
	if meta.hostBinding.bindings != t.bindings {
		return Style{}, fmt.Errorf("widget: file theme host %.32q is attached to a different theme", element.ID())
	}
	var checked bool
	if choice, ok := element.(fileThemeChoice); ok {
		var err error
		checked, err = choice.checkedForStyle()
		if err != nil {
			return Style{}, err
		}
	}
	return meta.resolveHostStyle(element, checked)
}

// Reload rereads all three stylesheets from the original source and validates
// both palettes. It reuses the captured selector identities, defaults, and
// resource registrations. It preserves the active variant and leaves the
// previous palettes in place on failure.
func (t *FileTheme) Reload() error {
	if t == nil || t.bindings == nil {
		return errors.New("widget: file theme is not loaded")
	}
	if err := t.reload(); err != nil {
		return fmt.Errorf("widget: reload file theme: %w", err)
	}
	return nil
}

func (t *FileTheme) reload() error {
	if t.files.FS == nil {
		return t.bindings.ReloadFiles(t.files.Base, t.files.Light, t.files.Dark)
	}
	// Application file systems can call back into the theme. Finish all reads
	// before Reload takes the palette writer lock.
	sources, err := t.files.Read()
	if err != nil {
		return err
	}
	return t.bindings.Reload(sources[:1], sources[1:2], sources[2:])
}

// SetDark selects the dark palette if dark is true, or the light palette
// otherwise. It does not reread files or lay out widgets.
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
