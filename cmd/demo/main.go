package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	windowWidth   = 1024
	windowHeight  = 720
	maxDimension  = 1920
	maxEventBatch = 256
	frameDelay    = 16 * time.Millisecond
	frameTimeout  = 5 * time.Second
)

// demoPlatform is the window-thread API used by both interactive and one-shot frames.
type demoPlatform interface {
	PollEventResult() (sdl3.EventResult, bool)
	WaitEvent() (sdl3.EventResult, error)
	WaitEventTimeout(time.Duration) (sdl3.EventResult, bool, error)
	FrameSize() (ui.Size, error)
	MeasureText(string, string, float32) (ui.Size, error)
	ShapeText(string, string, float32) (ui.TextGeometry, error)
	DrawFrame(ui.Color, []ui.PaintCommand, bool) (sdl3.FrameResult, error)
	SetTextInput(ui.TextInputIntent) error
	SyncTextInputArea(*ui.PaintContext) error
}

type demo struct {
	platform                demoPlatform
	onWake                  func() error // Optional UI-thread work, before invalidation and text input sync.
	dirty                   bool
	hitLayoutDirty          bool
	router                  ui.Router
	tabs                    *widget.Tabs
	content                 ui.Element
	shell                   *demoShell
	tabState                *widget.TabState
	elements                []ui.Element
	listState               *widget.ListState
	treeState               *widget.TreeState
	inputState              *widget.TextState
	passwordState           *widget.TextState
	themeState              *widget.ThemeState
	themeErr                error
	fileTheme               *widget.FileTheme
	themedElements          []ui.Element
	plainDropdownState      *widget.DropdownState
	searchableDropdownState *widget.DropdownState
	gallerySliderState      *widget.SliderState
	gallerySwitchState      *widget.SwitchState
	galleryProgress         *widget.ProgressBar
	galleryTable            *widget.DataTable
	viewport                ui.Size
	count                   *widget.Label
	clicks                  int
	paintCommands           []ui.PaintCommand
}

func init() {
	// SDL needs the startup thread from video initialization through shutdown.
	runtime.LockOSThread()
}

func main() {
	defer runtime.UnlockOSThread()
	backend := flag.String("backend", string(sdl3.BackendRenderer), "rendering backend: renderer, gpu, or auto")
	smoke := flag.Bool("smoke-test", false, "run the integration smoke test")
	themeName := flag.String("theme", "light", "initial theme: light or dark")
	var themeDir string
	flag.Func("theme-dir", "Demo CSS directory (default: themes/demo from the repository root)", func(dir string) error {
		if dir == "" {
			return errors.New("theme directory must not be empty")
		}
		themeDir = dir
		return nil
	})
	screenshotPath := flag.String("screenshot", "", "write a PNG screenshot to this path")
	tabName := flag.String("tab", "", "initial tab identifier")
	width := flag.Int("width", windowWidth, "window width in pixels")
	height := flag.Int("height", windowHeight, "window height in pixels")
	flag.Parse()
	d := &demo{}
	if err := d.run(sdl3.Backend(*backend), *smoke, *themeName, themeDir, *screenshotPath, *tabName, *width, *height); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (d *demo) run(backend sdl3.Backend, smoke bool, themeName, themeDir, screenshotPath, tabName string, width, height int) (runErr error) {
	if err := d.validateDimensions(width, height); err != nil {
		return err
	}
	if err := d.prepare(themeName, themeDir, tabName); err != nil {
		return err
	}
	platform, err := sdl3.NewPlatformWithBackend("Go SDL UI Kit", int32(width), int32(height), backend)
	if err != nil {
		return fmt.Errorf("demo: create platform: %w", err)
	}
	defer func() {
		runErr = errors.Join(runErr, platform.Close())
	}()
	if reason := platform.FallbackReason(); reason != nil {
		fmt.Fprintf(os.Stderr, "demo: auto backend fell back to %s: %v\n", platform.Backend(), reason)
	}
	d.platform = platform
	if screenshotPath != "" {
		frame, err := d.waitForFrame(true, frameTimeout)
		if err != nil {
			return err
		}
		if err := frame.WriteScreenshot(screenshotPath); err != nil {
			return fmt.Errorf("demo: screenshot: %w", err)
		}
		return nil
	}
	if smoke {
		if err := d.frame(); err != nil {
			return err
		}
		return d.smoke()
	}
	return d.runEventLoop()
}

func (d *demo) prepare(themeName, themeDir, tabName string) error {
	if themeName != "light" && themeName != "dark" {
		return fmt.Errorf("demo: unknown theme %q", themeName)
	}
	d.tabState = widget.NewTabState()
	style := widget.DefaultStyle()

	buttons := d.buttonsPanel(style)
	collections := d.collectionsPanel(style)
	inputs := d.inputsPanel(style)
	typography := d.typographyPanel(style)
	dropdowns := d.dropdownsPanel(style)
	gallery := d.galleryPanel(style)
	d.tabs = widget.NewTabs(ui.ID("tabs"), []widget.TabItem{
		{ID: ui.ID("buttons"), Label: "Buttons", Content: buttons},
		{ID: ui.ID("collections"), Label: "Collections", Content: collections},
		{ID: ui.ID("inputs"), Label: "Inputs", Content: inputs},
		{ID: ui.ID("typography"), Label: "Typography", Content: typography},
		{ID: ui.ID("dropdowns"), Label: "Dropdowns", Content: dropdowns},
		{ID: ui.ID("gallery"), Label: "Gallery", Content: gallery},
	}, d.tabState, style, nil)
	if tabName != "" {
		d.tabState.Select(ui.ID(tabName))
	}
	d.content = d.chromePanel(d.tabs, style)
	d.elements = append(d.elements, d.content)
	d.addThemedElements(d.tabs)
	if err := d.loadFileTheme(themeDir, d.themedElements); err != nil {
		return err
	}
	if err := d.setTheme(themeName == "dark"); err != nil {
		return err
	}
	for _, element := range d.elements {
		if err := d.router.Register(element); err != nil {
			return fmt.Errorf("demo: register element: %w", err)
		}
	}
	return nil
}

// addThemedElements registers controls for routing and the shared file theme.
// Containers and composite children that are routed separately do not use it.
func (d *demo) addThemedElements(controls ...ui.Element) {
	d.elements = append(d.elements, controls...)
	d.themedElements = append(d.themedElements, controls...)
}

func (d *demo) buttonsPanel(style widget.Style) ui.Element {
	d.count = widget.NewLabel(ui.ID("count"), "Clicks: 0", style)
	button := widget.NewButton(ui.ID("increment"), "Increment", style, func() {
		d.clicks++
		d.count.SetText(fmt.Sprintf("Clicks: %d", d.clicks))
	})
	button.SetStyleClasses("primary")
	radio := widget.NewRadioGroup(ui.ID("radios"), []widget.RadioOption{
		{ID: ui.ID("one"), Label: "One"},
		{ID: ui.ID("two"), Label: "Two"},
	}, widget.NewRadioGroupState(), style, nil)
	checkbox := widget.NewCheckbox(ui.ID("check"), "Enabled", widget.NewCheckboxState(), style, nil)
	panel := ui.NewColumn(ui.ID("buttons-panel"), d.count, button, radio, checkbox)
	d.addThemedElements(d.count, button, radio, checkbox)
	d.elements = append(d.elements, panel)
	return panel
}

func (d *demo) collectionsPanel(style widget.Style) ui.Element {
	items := make([]string, 30)
	for i := range items {
		items[i] = fmt.Sprintf("Item %d", i+1)
	}
	d.listState = widget.NewListState()
	list := widget.NewList(ui.ID("list"), items, d.listState, style, nil)
	listHeading := widget.NewLabel(ui.ID("list-heading"), "List: wheel / PageUp / PageDown", style)
	listPanel := ui.NewColumn(ui.ID("list-panel"), listHeading, list)

	children := make([]*widget.TreeNode, 20)
	for i := range children {
		children[i] = &widget.TreeNode{
			ID:    ui.ID(fmt.Sprintf("child-%d", i)),
			Label: fmt.Sprintf("Child %d", i+1),
		}
	}
	d.treeState = widget.NewTreeState()
	d.treeState.SetExpanded(ui.ID("root"), true)
	tree := widget.NewTree(ui.ID("tree"), &widget.TreeNode{
		ID:       ui.ID("root"),
		Label:    "Root",
		Children: children,
	}, d.treeState, style, nil)
	treeHeading := widget.NewLabel(ui.ID("tree-heading"), "Tree: disclosure and arrows", style)
	treePanel := ui.NewColumn(ui.ID("tree-panel"), treeHeading, tree)
	grid := ui.NewGrid(ui.ID("collections-grid"), 2, 1,
		ui.GridCell{Element: listPanel, Row: 0, Column: 0},
		ui.GridCell{Element: treePanel, Row: 1, Column: 0},
	)
	d.addThemedElements(listHeading, list)
	d.elements = append(d.elements, listPanel)
	d.addThemedElements(treeHeading, tree)
	d.elements = append(d.elements, treePanel, grid)
	return grid
}

func (d *demo) inputsPanel(style widget.Style) ui.Element {
	d.inputState = widget.NewTextState()
	d.passwordState = widget.NewTextState()
	inputStyle := style
	instruction := widget.NewLabel(ui.ID("input-instruction"), "Click a field, then type; Backspace edits.", style)
	inputLabel := widget.NewLabel(ui.ID("input-label"), "Text input", style)
	input := widget.NewInputBox(ui.ID("input"), d.inputState, inputStyle, nil)
	input.SetPlaceholder("Type here")
	passwordLabel := widget.NewLabel(ui.ID("password-label"), "Password", style)
	password := widget.NewPasswordBox(ui.ID("password"), d.passwordState, inputStyle, nil)
	password.SetPlaceholder("Password")
	panel := ui.NewColumn(ui.ID("inputs-panel"), instruction, inputLabel, input, passwordLabel, password)
	d.addThemedElements(instruction, inputLabel, input, passwordLabel, password)
	d.elements = append(d.elements, panel)
	return panel
}

func (d *demo) dropdownsPanel(style widget.Style) ui.Element {
	d.plainDropdownState = widget.NewDropdownState()
	d.searchableDropdownState = widget.NewDropdownState()
	themeSwitch := widget.NewButton(ui.ID("theme-switch"), "Switch theme", style, func() {
		d.reportThemeError(d.setTheme(d.themeState.Theme() != widget.PrismDark))
	})
	plainLabel := widget.NewLabel(ui.ID("plain-dropdown-label"), "Dropdown without search", style)
	plain := widget.NewDropdown(ui.ID("plain-dropdown"), []string{"Alpha", "Beta"}, d.plainDropdownState, style, nil)
	searchLabel := widget.NewLabel(ui.ID("searchable-dropdown-label"), "Dropdown with search", style)
	searchable := widget.NewDropdown(ui.ID("searchable-dropdown"), []string{"Alpha", "Beta", "Alpine"}, d.searchableDropdownState, style, nil, true)
	panel := ui.NewColumn(ui.ID("dropdowns-panel"), themeSwitch, plainLabel, plain, searchLabel, searchable)
	d.addThemedElements(themeSwitch, plainLabel, plain, searchLabel, searchable)
	d.elements = append(d.elements, searchable.SearchInput(), panel)
	return panel
}

func (d *demo) galleryPanel(style widget.Style) ui.Element {
	d.gallerySliderState = widget.NewSliderState()
	d.gallerySliderState.SetValue(25)
	slider := widget.NewSlider(ui.ID("gallery-slider"), d.gallerySliderState, 0, 100, 1, style, nil)
	d.gallerySwitchState = widget.NewSwitchState()
	switchControl := widget.NewSwitch(ui.ID("gallery-switch"), "Enabled", d.gallerySwitchState, style, nil)
	d.galleryProgress = widget.NewProgressBar(ui.ID("gallery-progress"), 0.65, style)
	d.galleryTable = widget.NewDataTable(ui.ID("gallery-table"), []string{"Name", "Status"}, [][]string{{"Alpha", "Active"}, {"Beta", "Idle"}}, style)
	label := widget.NewLabel(ui.ID("gallery-label"), "Reference controls", style)
	controls := []ui.Element{label, slider, switchControl, d.galleryProgress, d.galleryTable}
	panel := ui.NewColumn(ui.ID("gallery-panel"), controls...)
	d.addThemedElements(controls...)
	d.elements = append(d.elements, panel)
	return panel
}

func (d *demo) chromeLabel(id ui.ID, text string, style widget.Style, icon bool) *widget.Label {
	if icon {
		style.FontPath = icons.FontIdentifier
	}
	label := widget.NewLabel(id, text, style)
	d.elements = append(d.elements, label)
	return label
}

func (d *demo) chromePanel(tabs *widget.Tabs, style widget.Style) ui.Element {
	title := d.chromeLabel(ui.ID("chrome-title"), "Prism — Widget gallery", style, false)
	controls := []ui.Element{
		d.chromeLabel(ui.ID("chrome-minimize"), string(icons.IconMinimize), style, true),
		d.chromeLabel(ui.ID("chrome-maximize"), string(icons.IconMaximize), style, true),
		d.chromeLabel(ui.ID("chrome-close"), string(icons.IconClose), style, true),
	}
	toolbar := []ui.Element{
		d.chromeLabel(ui.ID("chrome-search"), string(icons.IconSearch), style, true),
		d.chromeLabel(ui.ID("chrome-menu"), string(icons.IconMenu), style, true),
		d.chromeLabel(ui.ID("chrome-settings"), string(icons.IconSettings), style, true),
	}
	sidebar := []ui.Element{
		d.chromeLabel(ui.ID("chrome-gallery"), "Gallery", style, false),
		d.chromeLabel(ui.ID("chrome-layouts"), "Layouts", style, false),
		d.chromeLabel(ui.ID("chrome-data"), "Data", style, false),
		d.chromeLabel(ui.ID("chrome-components"), "Components", style, false),
		d.chromeLabel(ui.ID("chrome-resources"), "Resources", style, false),
		d.chromeLabel(ui.ID("chrome-examples"), "Examples", style, false),
	}
	status := []ui.Element{
		d.chromeLabel(ui.ID("chrome-status"), "Ready", style, false),
		d.chromeLabel(ui.ID("chrome-count"), "6 items", style, false),
	}
	d.shell = newDemoShell(ui.ID("chrome"), tabs, title, controls, toolbar, sidebar, status)
	return d.shell
}

func (d *demo) typographyPanel(style widget.Style) ui.Element {
	previewStyle := style
	previewStyle.FontPath = sdl3.GoRegularFontIdentifier
	previewStyle.FontSize = 16
	preview := widget.NewLabel(ui.ID("preview"), "Live preview", previewStyle)
	fontState := widget.NewSelectionState()
	fontState.Select(0)
	fontPicker := widget.NewFontPickerWithOptions(ui.ID("font"), []widget.FontOption{
		{Label: "Go Regular", Path: sdl3.GoRegularFontIdentifier},
		{Label: "Go Mono", Path: sdl3.GoMonoFontIdentifier},
	}, fontState, style, func(path string) {
		previewStyle.FontPath = path
		preview.SetFont(previewStyle.FontPath, previewStyle.FontSize)
	})
	sizeState := widget.NewSelectionState()
	sizeState.Select(1)
	sizePicker := widget.NewFontSizePickerWithOptions(ui.ID("size"), []widget.FontSizeOption{
		{Label: "12 pt", Value: 12},
		{Label: "16 pt", Value: 16},
		{Label: "24 pt", Value: 24},
	}, sizeState, style, func(size float32) {
		previewStyle.FontSize = size
		preview.SetFont(previewStyle.FontPath, previewStyle.FontSize)
	})
	instruction := widget.NewLabel(ui.ID("typography-instruction"), "Click or use Up/Down and Enter.", style)
	fontLabel := widget.NewLabel(ui.ID("font-label"), "Font family", style)
	sizeLabel := widget.NewLabel(ui.ID("size-label"), "Font size", style)
	panel := ui.NewColumn(ui.ID("typography-panel"), instruction, fontLabel, fontPicker, sizeLabel, sizePicker, preview)
	d.addThemedElements(instruction, fontLabel, fontPicker, sizeLabel, sizePicker)
	d.elements = append(d.elements, preview, panel)
	return panel
}

// validateDimensions rejects dimensions that cannot safely create a demo window.
func (d *demo) validateDimensions(width, height int) error {
	var errs []error
	for _, dimension := range []struct {
		name  string
		value int
	}{
		{name: "width", value: width},
		{name: "height", value: height},
	} {
		if dimension.value <= 0 {
			errs = append(errs, fmt.Errorf("demo: %s must be positive, got %d", dimension.name, dimension.value))
		} else if dimension.value > maxDimension {
			errs = append(errs, fmt.Errorf("demo: %s must not exceed %d, got %d", dimension.name, maxDimension, dimension.value))
		}
	}
	return errors.Join(errs...)
}

func (d *demo) runEventLoop() error {
	d.dirty, d.hitLayoutDirty = true, true
	var first *sdl3.EventResult
	var retryAt time.Time
	for {
		full, quit, err := d.pumpEvents(first)
		if quit || err != nil {
			return err
		}
		first = nil
		if d.dirty {
			size, err := d.frameSize()
			if err != nil {
				return err
			}
			// Check visibility even during a retry so a hidden or empty
			// drawable switches back to an untimed wait immediately.
			if size == (ui.Size{}) || !time.Now().Before(retryAt) {
				frame, err := d.drawFrameAt(size, false)
				if err != nil {
					return err
				}
				d.dirty = size != (ui.Size{}) && !frame.Presented
				retryAt = time.Time{}
				if d.dirty {
					retryAt = time.Now().Add(frameDelay)
				}
			}
		}
		if full {
			continue
		}
		if retryAt.IsZero() {
			result, err := d.platform.WaitEvent()
			if err != nil {
				return fmt.Errorf("demo: wait for event: %w", err)
			}
			first = &result
		} else if remaining := time.Until(retryAt); remaining > 0 {
			result, ok, err := d.platform.WaitEventTimeout(remaining)
			if err != nil {
				return fmt.Errorf("demo: wait to retry frame: %w", err)
			}
			if ok {
				first = &result
			} else {
				retryAt = time.Time{}
			}
		}
	}
}

func (d *demo) pumpEvents(first *sdl3.EventResult) (full, quit bool, err error) {
	// Count the event consumed by the wait against the same fairness limit.
	for range maxEventBatch {
		var result sdl3.EventResult
		if first != nil {
			result, first = *first, nil
		} else {
			var ok bool
			result, ok = d.platform.PollEventResult()
			if !ok {
				return false, false, nil
			}
		}
		if result.Event.Type == ui.EventQuit {
			return false, true, nil
		}
		if err := d.routeNative(result); err != nil {
			return false, false, err
		}
	}
	return true, false, nil
}

func (d *demo) routeNative(result sdl3.EventResult) error {
	event := result.Event
	cancelPointer := result.FocusLost || result.CancelPointer
	if event.Type == ui.EventNone && !result.Redraw && !result.GeometryChanged && !cancelPointer && !result.Wake {
		return nil
	}
	if result.Wake && d.onWake != nil {
		if err := d.onWake(); err != nil {
			return fmt.Errorf("demo: service UI wake: %w", err)
		}
	}
	if cancelPointer {
		d.router.CancelPointer()
	}
	if result.GeometryChanged || cancelPointer || result.Wake {
		d.hitLayoutDirty = true
	}
	d.dirty = true
	switch event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
		if d.hitLayoutDirty || d.viewport == (ui.Size{}) {
			size, err := d.frameSize()
			if err != nil {
				return err
			}
			if size == (ui.Size{}) {
				return nil // No visible surface to hit-test.
			}
			if err := d.layout(size); err != nil {
				return err
			}
		}
	}
	// These inputs may change selection, open a popup, scroll, or change
	// layout through a callback. Refresh before the next positional event.
	switch event.Type {
	case ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel, ui.EventKeyDown, ui.EventTextInput, ui.EventTextEditing:
		d.hitLayoutDirty = true
	}
	// SDL delivers IME cancellation in Event. Route it before sync stops
	// the native session; neither kind of cancellation blurs logical focus.
	return d.route(event)
}

// frame requires a presentation before smoke advances to its next action.
func (d *demo) frame() error {
	_, err := d.waitForFrame(false, frameTimeout)
	return err
}

func (d *demo) waitForFrame(capture bool, timeout time.Duration) (sdl3.FrameResult, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_, quit, err := d.pumpEvents(nil)
		if err != nil {
			return sdl3.FrameResult{}, err
		}
		if quit {
			return sdl3.FrameResult{}, errors.New("demo: window closed while waiting for a frame")
		}
		if !time.Now().Before(deadline) {
			break
		}
		frame, err := d.drawFrame(capture)
		if err != nil {
			return sdl3.FrameResult{}, err
		}
		if frame.Presented {
			return frame, nil
		}
		time.Sleep(min(frameDelay, time.Until(deadline)))
	}
	return sdl3.FrameResult{}, fmt.Errorf("demo: no frame presented within %s", timeout)
}

func (d *demo) frameSize() (ui.Size, error) {
	size, err := d.platform.FrameSize()
	if err != nil {
		return ui.Size{}, errors.Join(fmt.Errorf("demo: frame size: %w", err), d.syncTextInputArea(nil))
	}
	if size == (ui.Size{}) {
		// Positional input can observe a missing drawable before any frame does.
		d.router.CancelPointer()
		d.viewport, d.hitLayoutDirty = ui.Size{}, true
	}
	return size, nil
}

func (d *demo) drawFrame(capture bool) (sdl3.FrameResult, error) {
	size, err := d.frameSize()
	if err != nil {
		return sdl3.FrameResult{}, err
	}
	return d.drawFrameAt(size, capture)
}

func (d *demo) layout(size ui.Size) error {
	layoutContext := d.themeState.LayoutContext(&ui.LayoutContext{Measure: d.platform.MeasureText, Shape: d.platform.ShapeText})
	if _, err := d.content.Layout(layoutContext, ui.Constraints{Min: size, Max: size}); err != nil {
		return fmt.Errorf("demo: layout: %w", err)
	}
	d.viewport, d.hitLayoutDirty = size, false
	return nil
}

func (d *demo) drawFrameAt(size ui.Size, capture bool) (_ sdl3.FrameResult, frameErr error) {
	var presented *ui.PaintContext
	defer func() {
		// Synchronize the owner before publishing geometry. A skipped or
		// failed frame must clear the previous native area.
		if frameErr == nil {
			if err := d.syncTextInput(); err != nil {
				frameErr = err
				presented = nil
			}
		}
		frameErr = errors.Join(frameErr, d.syncTextInputArea(presented))
	}()
	if size == (ui.Size{}) {
		return sdl3.FrameResult{}, nil
	}
	if err := d.layout(size); err != nil {
		return sdl3.FrameResult{}, err
	}
	clearColor := ui.Color{R: 24, G: 28, B: 36, A: 255}
	if d.themeState.Theme() != nil {
		clearColor = d.themeState.Theme().Palette.BackgroundColor
	}
	paintContext := ui.NewPaintContext(ui.Point{})
	paintContext.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
	d.content.Paint(paintContext)
	d.paintCommands = paintContext.Commands()
	result, err := d.platform.DrawFrame(clearColor, d.paintCommands, capture)
	if err != nil {
		return sdl3.FrameResult{}, fmt.Errorf("demo: draw frame: %w", err)
	}
	if result.Presented {
		presented = paintContext
	}
	return result, nil
}

func (d *demo) syncTextInputArea(frame *ui.PaintContext) error {
	if err := d.platform.SyncTextInputArea(frame); err != nil {
		return fmt.Errorf("demo: sync text input area: %w", err)
	}
	return nil
}

func (d *demo) route(event ui.Event) error {
	if event.Type == ui.EventNone {
		// SDL can update native keyboard focus without a logical input event.
		return d.syncTextInput()
	}
	if event.Type == ui.EventKeyDown && event.Key == "F5" && d.fileTheme != nil {
		d.reportThemeError(d.reloadFileTheme())
		return d.syncTextInput()
	}
	selected := d.tabState.Selected()
	if event.Target == "" {
		switch event.Type {
		case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
			event.Target = d.content.ID()
		}
	}
	handled, err := d.router.Route(event)
	if err != nil {
		return fmt.Errorf("demo: route event: %w", err)
	}
	missedClick := event.Type == ui.EventPointerDown && !handled
	tabChanged := selected != d.tabState.Selected()
	if tabChanged {
		// A keyboard tab change can leave a press in the old panel.
		d.router.CancelPointer()
	}
	if missedClick || (tabChanged && d.router.TextInput().Owner != "") {
		d.router.Blur()
	}
	return d.syncTextInput()
}

func (d *demo) syncTextInput() error {
	if d.platform != nil {
		if err := d.platform.SetTextInput(d.router.TextInput()); err != nil {
			return fmt.Errorf("demo: sync text input: %w", err)
		}
	}
	return nil
}

func (d *demo) click(target ui.ID, pointer ui.Point) error {
	for _, eventType := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
		if err := d.route(ui.Event{Type: eventType, Target: target, Pointer: pointer}); err != nil {
			return err
		}
	}
	return nil
}

// smokeEditorPaint verifies the routed fixture reaches a presented frame on
// the selected backend. These fixtures are app events, not native typing.
func (d *demo) smokeEditorPaint(want, forbidden string) error {
	if err := d.frame(); err != nil {
		return err
	}
	var visible bool
	for _, command := range d.paintCommands {
		if command.Type != ui.PaintText {
			continue
		}
		if forbidden != "" && strings.Contains(command.Text, forbidden) {
			return errors.New("demo: private fixture text reached paint")
		}
		if command.Text == want && command.Clip != nil && command.Clip.Width > 0 && command.Clip.Height > 0 &&
			command.Rect.X < command.Clip.X+command.Clip.Width && command.Clip.X < command.Rect.X+command.Rect.Width &&
			command.Rect.Y < command.Clip.Y+command.Clip.Height && command.Clip.Y < command.Rect.Y+command.Rect.Height {
			visible = true
		}
	}
	if !visible {
		return errors.New("demo: editor display window was not visible in the presented frame")
	}
	return nil
}

func (d *demo) smoke() error {
	if err := d.setTheme(false); err != nil {
		return fmt.Errorf("demo: initialize smoke theme: %w", err)
	}
	cssSheet, err := ui.ParseStyleSheet(`button { padding: 10; }`)
	if err != nil {
		return fmt.Errorf("demo: parse smoke stylesheet: %w", err)
	}
	plainButton := widget.NewButton(ui.ID("css-plain"), "Increment", widget.DefaultStyle(), nil)
	styledButton := widget.NewButton(ui.ID("css-styled"), "Increment", widget.DefaultStyle(), nil)
	constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}
	plainSize, err := plainButton.Layout(nil, constraints)
	if err != nil {
		return fmt.Errorf("demo: plain button layout: %w", err)
	}
	styledSize, err := styledButton.Layout(&ui.LayoutContext{StyleSheet: cssSheet}, constraints)
	if err != nil {
		return fmt.Errorf("demo: styled button layout: %w", err)
	}
	if styledSize.Width <= plainSize.Width {
		return fmt.Errorf("demo: stylesheet did not affect layout")
	}
	inlineButton := widget.NewButton(ui.ID("css-inline"), "Increment", widget.DefaultStyle(), nil)
	inlineButton.SetInlineStyle("padding: 20")
	inlineSize, err := inlineButton.Layout(&ui.LayoutContext{StyleSheet: cssSheet}, constraints)
	if err != nil {
		return fmt.Errorf("demo: inline button layout: %w", err)
	}
	if inlineSize.Width <= styledSize.Width {
		return fmt.Errorf("demo: inline style did not take precedence")
	}
	for _, target := range []ui.ID{"increment", "check", "radios"} {
		if err := d.click(target, ui.Point{X: 10, Y: 10}); err != nil {
			return err
		}
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: d.tabs.ID(), Key: ui.Key("ArrowRight")}); err != nil {
		return err
	}
	if d.tabState.Selected() != ui.ID("collections") {
		return fmt.Errorf("demo: collections tab not selected")
	}
	if err := d.frame(); err != nil {
		return err
	}
	if err := d.click("list", ui.Point{X: 10, Y: 10}); err != nil {
		return err
	}
	if err := d.route(ui.Event{Type: ui.EventMouseWheel, Target: ui.ID("list"), Wheel: ui.Point{Y: -1}}); err != nil {
		return err
	}
	if d.listState.Offset() <= 0 {
		return fmt.Errorf("demo: list did not scroll")
	}
	if err := d.route(ui.Event{Type: ui.EventPointerDown, Target: ui.ID("tree"), Pointer: ui.Point{X: 10, Y: 10}}); err != nil {
		return err
	}
	if err := d.route(ui.Event{Type: ui.EventMouseWheel, Target: ui.ID("tree"), Wheel: ui.Point{Y: -1}}); err != nil {
		return err
	}
	if d.treeState.Offset() <= 0 {
		return fmt.Errorf("demo: tree did not scroll")
	}
	d.treeState.SetOffset(0)
	if err := d.frame(); err != nil {
		return err
	}
	d.treeState.Select(ui.ID("root"))
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: ui.ID("tree"), Key: ui.Key("Enter")}); err != nil {
		return err
	}
	if d.treeState.Expanded(ui.ID("root")) {
		return fmt.Errorf("demo: tree did not collapse")
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: d.tabs.ID(), Key: ui.Key("ArrowRight")}); err != nil {
		return err
	}
	if d.tabState.Selected() != ui.ID("inputs") {
		return fmt.Errorf("demo: inputs tab not selected")
	}
	if err := d.frame(); err != nil {
		return err
	}
	if err := d.click("input", ui.Point{X: 10, Y: 10}); err != nil {
		return err
	}
	for _, event := range []ui.Event{
		{Type: ui.EventTextInput, Text: "abc"},
		{Type: ui.EventKeyDown, Key: ui.Key("Backspace")},
	} {
		if err := d.route(event); err != nil {
			return err
		}
	}
	if d.inputState.Text() != "ab" {
		return fmt.Errorf("demo: input text mismatch")
	}
	longInput := strings.Repeat("w", 600) + "INPUT"
	if err := d.route(ui.Event{Type: ui.EventTextInput, Text: longInput}); err != nil {
		return err
	}
	if err := d.smokeEditorPaint(strings.Repeat("w", 251)+"INPUT", ""); err != nil {
		return fmt.Errorf("demo: long input: %w", err)
	}
	if err := d.route(ui.Event{Type: ui.EventTextEditing, Text: strings.Repeat("p", 400), EditStart: 4, EditLength: 3}); err != nil {
		return err
	}
	if err := d.smokeEditorPaint(strings.Repeat("w", 246)+"INPUTppppp", ""); err != nil {
		return fmt.Errorf("demo: long preedit: %w", err)
	}
	if d.inputState.Text() != "ab"+longInput {
		return errors.New("demo: long input did not preserve the committed value during preedit")
	}
	d.inputState.SetText("ab")
	if err := d.click("password", ui.Point{X: 10, Y: 10}); err != nil {
		return err
	}
	if err := d.route(ui.Event{Type: ui.EventTextInput, Text: "secret"}); err != nil {
		return err
	}
	if d.passwordState.Text() != "secret" {
		return fmt.Errorf("demo: password text mismatch")
	}
	const privateFixture = "PRIVATE-WINDOW"
	longPassword := strings.Repeat(privateFixture, 60)
	if err := d.route(ui.Event{Type: ui.EventTextInput, Text: longPassword}); err != nil {
		return err
	}
	if err := d.smokeEditorPaint(strings.Repeat("•", 85), privateFixture); err != nil {
		return fmt.Errorf("demo: long password: %w", err)
	}
	if d.passwordState.Text() != "secret"+longPassword {
		return errors.New("demo: long password did not preserve the value")
	}
	d.passwordState.SetText("secret")
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: d.tabs.ID(), Key: ui.Key("ArrowRight")}); err != nil {
		return err
	}
	if d.tabState.Selected() != ui.ID("typography") {
		return fmt.Errorf("demo: typography tab not selected")
	}
	if err := d.frame(); err != nil {
		return err
	}
	for _, target := range []ui.ID{"font", "size"} {
		if err := d.click(target, ui.Point{}); err != nil {
			return err
		}
	}
	if err := d.frame(); err != nil {
		return err
	}
	if !slices.ContainsFunc(d.paintCommands, func(command ui.PaintCommand) bool {
		return command.Type == ui.PaintText && command.Text == "Live preview" &&
			command.FontPath == sdl3.GoMonoFontIdentifier && command.FontSize == 24
	}) {
		return errors.New("demo: typography did not paint the resized Go Mono preview")
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: d.tabs.ID(), Key: ui.Key("ArrowRight")}); err != nil {
		return err
	}
	if d.tabState.Selected() != ui.ID("dropdowns") {
		return fmt.Errorf("demo: dropdowns tab not selected")
	}
	if err := d.frame(); err != nil {
		return err
	}
	if err := d.router.Focus(ui.ID("plain-dropdown")); err != nil {
		return err
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: ui.ID("plain-dropdown"), Key: ui.Key("Enter")}); err != nil {
		return err
	}
	if !d.plainDropdownState.Open() {
		return fmt.Errorf("demo: plain dropdown did not open")
	}
	if err := d.route(ui.Event{Type: ui.EventTextInput, Text: "Alpha"}); err != nil {
		return err
	}
	if d.plainDropdownState.SearchText() != "" {
		return fmt.Errorf("demo: non-searchable dropdown accepted text")
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: ui.ID("plain-dropdown"), Key: ui.Key("Escape")}); err != nil {
		return err
	}
	if err := d.router.Focus(ui.ID("searchable-dropdown")); err != nil {
		return err
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: ui.ID("searchable-dropdown"), Key: ui.Key("Enter")}); err != nil {
		return err
	}
	if !d.searchableDropdownState.Open() {
		return fmt.Errorf("demo: searchable dropdown did not open")
	}
	for _, event := range []ui.Event{
		{Type: ui.EventTextInput, Text: "Alp"},
		{Type: ui.EventKeyDown, Key: ui.Key("Backspace")},
	} {
		if err := d.route(event); err != nil {
			return err
		}
	}
	if d.searchableDropdownState.SearchText() != "Al" {
		return fmt.Errorf("demo: searchable dropdown text mismatch")
	}
	if err := d.router.Focus("searchable-dropdown-search"); err != nil {
		return err
	}
	longQuery := strings.Repeat("q", 600) + "QUERY"
	if err := d.route(ui.Event{Type: ui.EventTextInput, Text: longQuery}); err != nil {
		return err
	}
	if err := d.smokeEditorPaint(strings.Repeat("q", 251)+"QUERY", ""); err != nil {
		return fmt.Errorf("demo: long nested search: %w", err)
	}
	if d.searchableDropdownState.SearchText() != "Al"+longQuery {
		return errors.New("demo: long nested search did not preserve the query")
	}
	d.searchableDropdownState.SetSearchText("Al")
	d.listState.Select(1)
	clicks := d.clicks
	for _, expected := range []string{"prism-dark", "prism-light"} {
		if err := d.click(ui.ID("theme-switch"), ui.Point{X: 10, Y: 10}); err != nil {
			return err
		}
		if d.themeErr != nil {
			return fmt.Errorf("demo: theme switch: %w", d.themeErr)
		}
		if d.themeState.Theme() == nil || d.themeState.Theme().Name != expected {
			return fmt.Errorf("demo: theme did not switch to %s", expected)
		}
		if err := d.frame(); err != nil {
			return err
		}
	}
	if d.tabState.Selected() != ui.ID("dropdowns") {
		return fmt.Errorf("demo: tab state was not preserved")
	}
	if d.listState.Selected() != 1 {
		return fmt.Errorf("demo: list state was not preserved")
	}
	if d.inputState.Text() != "ab" {
		return fmt.Errorf("demo: input state was not preserved")
	}
	if d.passwordState.Text() != "secret" {
		return fmt.Errorf("demo: password state was not preserved")
	}
	if d.searchableDropdownState.SearchText() != "Al" {
		return fmt.Errorf("demo: dropdown state was not preserved")
	}
	if d.clicks != clicks {
		return fmt.Errorf("demo: widget state was not preserved")
	}
	seen := map[ui.PaintCommandType]bool{}
	for _, command := range d.paintCommands {
		seen[command.Type] = true
	}
	for _, commandType := range []ui.PaintCommandType{ui.PaintRoundedRect, ui.PaintGradient, ui.PaintShadow} {
		if !seen[commandType] {
			return fmt.Errorf("demo: missing paint command %d", commandType)
		}
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: d.tabs.ID(), Key: ui.Key("ArrowRight")}); err != nil {
		return err
	}
	if d.tabState.Selected() != ui.ID("gallery") {
		return fmt.Errorf("demo: gallery tab not selected")
	}
	if err := d.frame(); err != nil {
		return err
	}
	if err := d.router.Focus(ui.ID("gallery-slider")); err != nil {
		return err
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: ui.ID("gallery-slider"), Key: ui.Key("End")}); err != nil {
		return err
	}
	if d.gallerySliderState.Value() != 100 {
		return fmt.Errorf("demo: slider did not reach maximum")
	}
	if err := d.router.Focus(ui.ID("gallery-switch")); err != nil {
		return err
	}
	if err := d.route(ui.Event{Type: ui.EventKeyDown, Target: ui.ID("gallery-switch"), Key: ui.Key(" ")}); err != nil {
		return err
	}
	if !d.gallerySwitchState.Checked() {
		return fmt.Errorf("demo: switch did not toggle")
	}
	if d.galleryProgress.Value() != 0.65 {
		return fmt.Errorf("demo: progress value mismatch")
	}
	if len(d.galleryTable.Rows()) != 2 {
		return fmt.Errorf("demo: table data mismatch")
	}
	iconFound := false
	for _, command := range d.paintCommands {
		if command.Text == string(icons.IconSearch) {
			iconFound = true
			break
		}
	}
	if !iconFound {
		return fmt.Errorf("demo: icon glyph not painted")
	}
	return d.frame()
}
