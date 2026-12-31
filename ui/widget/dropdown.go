package widget

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// DropdownState stores selection, open, highlight, and search state outside a
// dropdown element. Use [NewDropdownState] to start closed with no selection
// or highlight; the zero value holds index zero for both.
type DropdownState struct {
	selected     int
	active       int
	open         bool
	search       TextState
	menuRevision uint64 // Distinguishes close/reopen even between widget updates.
}

// NewDropdownState creates a dropdown state with no selection or highlight.
func NewDropdownState() *DropdownState {
	return &DropdownState{selected: -1, active: -1}
}

// Selected returns the selected option index.
func (s *DropdownState) Selected() int {
	if s == nil {
		return -1
	}
	return s.selected
}

// Select stores a zero-based index into the original options, not the filtered
// menu, or -1 to clear selection. It does not validate the index, close the
// menu, or invoke a selection callback.
func (s *DropdownState) Select(index int) {
	if s != nil {
		s.selected = index
	}
}

// Open reports whether the dropdown menu is open.
func (s *DropdownState) Open() bool {
	return s != nil && s.open
}

// SetOpen changes whether the dropdown menu is open.
func (s *DropdownState) SetOpen(open bool) {
	if s != nil && s.open != open {
		s.open = open
		s.menuRevision++
		// A reopened search starts visible even if no paint saw it close.
		s.search.revision++
	}
}

// SearchText returns the current search query.
func (s *DropdownState) SearchText() string {
	if s == nil {
		return ""
	}
	return s.search.Text()
}

// SetSearchText replaces the current search query.
func (s *DropdownState) SetSearchText(text string) {
	if s != nil {
		s.search.SetText(text)
	}
}

func (s *DropdownState) activeIndex() int {
	if s == nil {
		return -1
	}
	return s.active
}

func (s *DropdownState) setActive(index int) {
	if s != nil {
		s.active = index
	}
}

// Dropdown is an element that selects from external state and optionally
// filters options through a search input.
type Dropdown struct {
	localViewport
	styleMetadata
	id             ui.ID
	options        []string
	state          *DropdownState
	style          Style
	optionColors   partColors
	selectedColors partColors
	searchColors   partColors
	onSelect       func(int)
	searchable     bool
	input          *dropdownInput
	width          float32
	height         float32
	headerRect     ui.Rect
	inputRect      ui.Rect
	menuRect       ui.Rect
	rowRects       []ui.Rect
	visible        []int
	filtered       []int
	textSizes      []ui.Size
	headerTextSize ui.Size

	plainHeader       bool
	rowMenuRevision   uint64
	rowSearchRevision uint64
	hoverPoint        ui.Point
	beforeHover       int
	recheckHover      bool
}

// NewDropdown creates a dropdown with persistent external state.
// The callback receives the selected option index.
// Search is disabled unless any optional searchable flag is true.
func NewDropdown(id ui.ID, options []string, state *DropdownState, style Style, onSelect func(int), searchable ...bool) *Dropdown {
	d := &Dropdown{
		typeName:     "dropdown",
		defaultStyle: style,
		id:           id,
		options:      slices.Clone(options),
		state:        state,
		style:        style,
		onSelect:     onSelect,
		searchable:   slices.Contains(searchable, true),
	}
	if d.searchable && state != nil {
		inputStyle := style
		inputStyle.Margin = ui.Edges{}
		d.input = &dropdownInput{
			InputBox: NewInputBox(ui.ID(string(id)+"-search"), &state.search, inputStyle, d.searchChanged),
			dropdown: d,
		}
	}
	viewport.Bind(&d.localViewport, d.revealChild, nil)
	return d
}

// dropdownInput keeps directly routed search events connected to the dropdown.
type dropdownInput struct {
	*InputBox
	dropdown        *Dropdown
	preeditRevision uint64
	pressTarget     ui.ID
	pressRevision   uint64
}

func (i *dropdownInput) SetStateMetadata(state ui.StateMetadata) {
	i.styleMetadata.SetStateMetadata(state)
	i.dropdown.syncSearchFocus()
}

func (i *dropdownInput) currentPreedit() preedit {
	if i.preeditRevision != i.dropdown.state.menuRevision || !i.dropdown.searchFocused() {
		return preedit{}
	}
	return i.preedit
}

func (i *dropdownInput) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return i.layout(context, constraints, i.currentPreedit(), i.dropdown.searchFocused())
}

// LayoutResolved uses the dropdown's shared focus and composition state.
func (i *dropdownInput) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return i.layoutWithStyle(context, constraints, i.currentPreedit(), i.dropdown.searchFocused(), &style, nil)
}

func (i *dropdownInput) Paint(context *ui.PaintContext) {
	var owner ui.ID
	if i.dropdown.searchFocused() {
		owner = i.dropdown.id
	}
	i.paint(context, i.currentPreedit(), owner, i.dropdown.searchColors)
}

func (i *dropdownInput) TextInputIntent(context *ui.EventContext) ui.TextInputIntent {
	return i.dropdown.TextInputIntent(context)
}

func (i *dropdownInput) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != i.ID() {
		return false
	}
	return i.dropdown.HandleEvent(context, event)
}

// ID provides the stable routing key used for event targets and focus.
func (d *Dropdown) ID() ui.ID {
	return d.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Dropdown) TabStop() bool { return true }

// Searchable reports the search configuration fixed at construction.
func (d *Dropdown) Searchable() bool {
	return d != nil && d.searchable
}

// InputChildren visits the owned search field, visible only while the menu is open.
func (d *Dropdown) InputChildren(yield func(ui.Element, bool) bool) {
	if d.input != nil {
		yield(d.input, d.state.Open())
	}
}

// SearchInput returns the optional nested search field for explicit router registration.
func (d *Dropdown) SearchInput() ui.Element {
	if d.input == nil {
		return nil
	}
	return d.input
}

// TextInputIntent gives the dropdown and its nested search one native owner.
func (d *Dropdown) TextInputIntent(context *ui.EventContext) ui.TextInputIntent {
	if !d.canSearch(context) {
		return ui.TextInputIntent{}
	}
	return ui.TextInputIntent{Owner: d.id, Mode: ui.TextInputText}
}

func (d *Dropdown) canSearch(context *ui.EventContext) bool {
	return d.input != nil && d.state.Open() && !context.IsDisabled(d) && !context.IsDisabled(d.input)
}

// SetStateMetadata preserves the search composition only while the dropdown
// or its search field still owns focus and both accept text input.
func (d *Dropdown) SetStateMetadata(state ui.StateMetadata) {
	d.styleMetadata.SetStateMetadata(state)
	if !state.Hover || state.Disabled {
		d.recheckHover = false
	}
	d.syncSearchFocus()
}

func (d *Dropdown) syncSearchFocus() {
	if d.input != nil {
		focused := d.searchFocused()
		d.input.setCaretFocus(focused)
		if !focused {
			d.input.selecting = false
		}
		d.clearInactivePreedit()
	}
}

func (d *Dropdown) searchFocused() bool {
	return d.canSearch(nil) && (d.StateMetadata().Focus || d.input.StateMetadata().Focus)
}

func (d *Dropdown) clearInactivePreedit() {
	if d.input != nil && d.input.currentPreedit().text == "" {
		d.input.clearPreedit()
	}
}

func (d *Dropdown) searchChanged(string) {
	d.filterOptions(true)
}

func (d *Dropdown) childContext(parent *ui.LayoutContext) *ui.LayoutContext {
	if parent == nil {
		parent = &ui.LayoutContext{}
	}
	children := make([]ui.Element, 0, 1)
	if d.input != nil {
		children = append(children, d.input)
	}
	child := *parent
	child.Children = children
	return &child
}

// filterOptions updates the matching option indexes and keeps a valid highlight.
func (d *Dropdown) filterOptions(reset bool) {
	d.filtered = d.filtered[:0]
	query := strings.ToLower(d.state.SearchText())
	for i, option := range d.options {
		if strings.Contains(strings.ToLower(option), query) {
			d.filtered = append(d.filtered, i)
		}
	}
	if len(d.filtered) == 0 {
		d.state.setActive(-1)
		return
	}
	if reset || !slices.Contains(d.filtered, d.state.activeIndex()) {
		d.state.setActive(d.filtered[0])
	}
}

// openMenu opens the menu and places the highlight on the current selection.
func (d *Dropdown) openMenu(key ui.Key) {
	d.state.SetOpen(true)
	d.filterOptions(false)
	if len(d.filtered) == 0 {
		return
	}
	selected := d.state.Selected()
	if slices.Contains(d.filtered, selected) {
		d.state.setActive(selected)
		return
	}
	if key == "ArrowUp" {
		d.state.setActive(d.filtered[len(d.filtered)-1])
		return
	}
	d.state.setActive(d.filtered[0])
}

func (d *Dropdown) closeMenu() {
	d.state.SetOpen(false)
	d.syncSearchFocus()
}

// moveActive moves the highlight through the filtered options.
func (d *Dropdown) moveActive(direction int) {
	if len(d.filtered) == 0 {
		d.state.setActive(-1)
		return
	}
	current := slices.Index(d.filtered, d.state.activeIndex())
	if current < 0 {
		if direction < 0 {
			current = len(d.filtered) - 1
		} else {
			current = 0
		}
	} else {
		current = (current + direction + len(d.filtered)) % len(d.filtered)
	}
	d.state.setActive(d.filtered[current])
}

func (d *Dropdown) selectOption(index int) {
	if index < 0 || index >= len(d.options) {
		return
	}
	d.state.Select(index)
	d.state.setActive(index)
	d.closeMenu()
	if d.onSelect != nil {
		d.onSelect(index)
	}
}

// Layout requires dropdown state and caches only the header, search field,
// and menu rows that fit the current constraints.
func (d *Dropdown) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return d.layout(context, constraints, nil)
}

// LayoutResolved lays out the dropdown with a complete style for this call.
// It bypasses the file theme for both the dropdown and its search field,
// without changing their defaults. The margin applies only to the dropdown.
func (d *Dropdown) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return d.layout(context, constraints, &style)
}

func (d *Dropdown) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if d.state == nil {
		return ui.Size{}, errors.New("widget: dropdown state is required")
	}
	d.clearInactivePreedit()
	var optionColors, selectedColors, searchColors partColors
	if resolved == nil {
		binding, err := d.resolveStyleWithParts(context, d, &d.style)
		if err != nil {
			return ui.Size{}, err
		}
		if err := d.style.validate(); err != nil {
			return ui.Size{}, err
		}
		optionColors = newPartColors(binding, "option")
		selectedColors = newPartColors(binding, "selection")
		searchColors = newPartColors(binding, "search")
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		d.style = style
	}

	d.textSizes = make([]ui.Size, len(d.options))
	var maxText ui.Size
	for i, option := range d.options {
		textSize, err := context.MeasureText(option, d.style.FontPath, d.style.FontSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: measure dropdown %q: %w", d.id, err)
		}
		d.textSizes[i] = textSize
		maxText.Width = max(maxText.Width, textSize.Width)
		maxText.Height = max(maxText.Height, textSize.Height)
	}
	if len(d.options) == 0 {
		textSize, err := context.MeasureText(" ", d.style.FontPath, d.style.FontSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: measure dropdown %q: %w", d.id, err)
		}
		maxText = textSize
	}
	d.headerTextSize = maxText
	d.filterOptions(false)

	padding := d.style.Padding
	headerSize := ui.Size{
		Width:  max(120, maxText.Width+2*padding+8+d.style.ItemGap),
		Height: maxText.Height + 2*padding,
	}
	menuWidth := headerSize.Width
	var menuHeight float32
	var inputSize ui.Size
	if d.searchable {
		display := makeInputWindow(d.state.SearchText(), preedit{}, false).text
		if display == "" {
			display = " "
		}
		inputTextSize, err := context.MeasureText(display, d.style.FontPath, d.style.FontSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: measure dropdown search %q: %w", d.id, err)
		}
		inputSize = ui.Size{
			Width:  max(120, inputTextSize.Width+2*padding),
			Height: inputTextSize.Height + 2*padding,
		}
		menuWidth = max(menuWidth, inputSize.Width)
		menuHeight = inputSize.Height + d.style.ItemGap
	}
	for _, index := range d.filtered {
		textSize := d.textSizes[index]
		menuWidth = max(menuWidth, textSize.Width+2*padding)
		menuHeight += textSize.Height + 2*padding
	}

	contentWidth := max(headerSize.Width, menuWidth) + 2*padding
	contentHeight := headerSize.Height + 2*padding
	if d.state.Open() {
		contentHeight += d.style.ItemGap + menuHeight
	}
	contentConstraints := d.style.contentConstraints(constraints)
	contentSize := ui.Size{Width: contentWidth, Height: contentHeight}.Constrain(contentConstraints)
	size := d.style.outerSize(contentSize).Constrain(constraints)
	insets := d.style.layoutInsets()
	d.width = max(0, size.Width-insets.Horizontal())
	d.height = max(0, size.Height-insets.Vertical())

	availableWidth := max(0, d.width-2*padding)
	availableHeight := max(0, d.height-2*padding)
	d.headerRect = ui.Rect{
		X:      padding,
		Y:      padding,
		Width:  availableWidth,
		Height: min(headerSize.Height, availableHeight),
	}
	d.inputRect = ui.Rect{}
	d.menuRect = ui.Rect{}
	d.rowRects = d.rowRects[:0]
	d.visible = d.visible[:0]
	d.plainHeader = resolved == nil && d.hostBinding == nil && !d.state.Open()
	if !d.state.Open() {
		d.optionColors, d.selectedColors, d.searchColors = optionColors, selectedColors, searchColors
		return size, nil
	}

	menuY := d.headerRect.Y + d.headerRect.Height + d.style.ItemGap
	menuHeight = max(0, d.height-padding-menuY)
	d.menuRect = ui.Rect{X: padding, Y: menuY, Width: availableWidth, Height: menuHeight}
	rowY := menuY
	if d.searchable {
		inputHeight := min(inputSize.Height, menuHeight)
		d.inputRect = ui.Rect{X: padding, Y: menuY, Width: availableWidth, Height: inputHeight}
		rowY += inputHeight + d.style.ItemGap
		inputConstraints := ui.Constraints{
			Min: ui.Size{Width: d.inputRect.Width, Height: d.inputRect.Height},
			Max: ui.Size{Width: d.inputRect.Width, Height: d.inputRect.Height},
		}
		inputContext := d.childContext(context)
		var err error
		if resolved == nil && d.hostBinding == nil {
			_, err = d.input.Layout(inputContext, inputConstraints)
		} else {
			// Use the same style that sized the search field.
			inputStyle := d.style
			inputStyle.Margin = ui.Edges{}
			_, err = d.input.LayoutResolved(inputContext, inputConstraints, inputStyle)
		}
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout dropdown search %q: %w", d.id, err)
		}
	}

	// A hover rule can move rows during the layout after a motion event.
	recheck := d.recheckHover && d.rowsCurrent()
	d.recheckHover = false
	d.rowMenuRevision = d.state.menuRevision
	d.rowSearchRevision = d.state.search.valueRevision
	menuBottom := d.height - padding
	for _, index := range d.filtered {
		if rowY >= menuBottom {
			break
		}
		rowHeight := d.textSizes[index].Height + 2*padding
		visibleHeight := min(rowHeight, menuBottom-rowY)
		if visibleHeight <= 0 {
			break
		}
		d.rowRects = append(d.rowRects, ui.Rect{
			X:      padding,
			Y:      rowY,
			Width:  availableWidth,
			Height: visibleHeight,
		})
		d.visible = append(d.visible, index)
		rowY += rowHeight
	}
	if recheck && !d.highlightAt(d.hoverPoint) {
		d.state.setActive(d.beforeHover)
	}
	d.optionColors, d.selectedColors, d.searchColors = optionColors, selectedColors, searchColors
	return size, nil
}

func (d *Dropdown) paintHeader(contentContext *ui.PaintContext) {
	rect := d.headerRect
	if rect.Height <= 0 {
		return
	}
	headerContext := contentContext.Child(ui.Point{X: rect.X, Y: rect.Y})
	if index := d.state.Selected(); index >= 0 && index < len(d.textSizes) {
		textSize := d.textSizes[index]
		textContext := headerContext.Child(ui.Point{
			X: d.style.Padding,
			Y: (rect.Height - textSize.Height) / 2,
		})
		textContext.Add(ui.PaintCommand{
			Type:     ui.PaintText,
			Rect:     ui.Rect{Width: textSize.Width, Height: textSize.Height},
			Color:    d.style.TextColor,
			Text:     d.options[index],
			FontPath: d.style.FontPath,
			FontSize: d.style.FontSize,
		})
		headerContext.Append(textContext.Commands())
	}
	chevron := "v"
	if d.state.Open() {
		chevron = "^"
	}
	chevronContext := headerContext.Child(ui.Point{
		X: max(0, rect.Width-d.style.Padding-8),
		Y: (rect.Height - d.headerTextSize.Height) / 2,
	})
	chevronContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: 8, Height: d.headerTextSize.Height},
		Color:    d.style.TextColor,
		Text:     chevron,
		FontPath: d.style.FontPath,
		FontSize: d.style.FontSize,
	})
	headerContext.Append(chevronContext.Commands())
	contentContext.Append(headerContext.Commands())
}

func (d *Dropdown) paintMenu(contentContext *ui.PaintContext) {
	if d.menuRect.Height <= 0 {
		return
	}
	if d.searchable && d.inputRect.Height > 0 {
		inputContext := contentContext.Child(ui.Point{X: d.inputRect.X, Y: d.inputRect.Y})
		d.input.Paint(inputContext)
		contentContext.Append(inputContext.Commands())
	}
	for i, rect := range d.rowRects {
		index := d.visible[i]
		rowContext := contentContext.Child(ui.Point{X: rect.X, Y: rect.Y})
		rowBounds := ui.Rect{Width: rect.Width, Height: rect.Height}
		active := d.state.activeIndex() == index
		colors := d.optionColors
		if active {
			colors = colors.withOverrides(d.selectedColors)
		}
		colors.paintSelectableFill(rowContext, rowBounds, d.style, active)
		// Clip the label after painting the background so its shadow can extend beyond the row.
		rowContext.SetClip(rowBounds)
		textSize := d.textSizes[index]
		textContext := rowContext.Child(ui.Point{
			X: d.style.Padding,
			Y: (rect.Height - textSize.Height) / 2,
		})
		textContext.Add(ui.PaintCommand{
			Type:     ui.PaintText,
			Rect:     ui.Rect{Width: textSize.Width, Height: textSize.Height},
			Color:    colors.textColor(d.style.TextColor),
			Text:     d.options[index],
			FontPath: d.style.FontPath,
			FontSize: d.style.FontSize,
		})
		rowContext.Append(textContext.Commands())
		contentContext.Append(rowContext.Commands())
	}
}

// Paint emits the header and, while open, the search field and visible menu
// rows within the content clip.
func (d *Dropdown) Paint(context *ui.PaintContext) {
	contentContext := context.Child(d.style.contentOrigin())
	box := ui.Rect{Width: d.width, Height: d.height}
	contentContext.SetClip(box)
	d.style.paintBackground(contentContext, box)
	state := d.StateMetadata()
	if d.plainHeader && !d.state.Open() && state.Hover && !state.Disabled {
		// Tint the existing fill without repeating its shadow or gradient.
		tint := d.style.SelectionColor
		tint.A /= 3
		if tint.A > 0 {
			Style{BorderRadius: d.style.BorderRadius}.paintRect(contentContext, box, tint)
		}
	}
	d.paintHeader(contentContext)
	if d.state.Open() {
		d.paintMenu(contentContext)
	}
	context.Append(contentContext.Commands())
}

// The application can replace a filter or reopen the menu before layout.
func (d *Dropdown) rowsCurrent() bool {
	return d.rowMenuRevision == d.state.menuRevision && d.rowSearchRevision == d.state.search.valueRevision
}

func (d *Dropdown) highlightAt(point ui.Point) bool {
	if option := d.optionAt(d.style.contentPoint(point)); option >= 0 {
		d.state.setActive(option)
		return true
	}
	return false
}

func (d *Dropdown) optionAt(point ui.Point) int {
	if !d.rowsCurrent() {
		return -1
	}
	for i, rect := range d.rowRects {
		if rect.Contains(point) {
			return d.visible[i]
		}
	}
	return -1
}

func (d *Dropdown) handlePointer(event ui.Event) bool {
	pointer := d.style.contentPoint(event.Pointer)
	if d.headerRect.Contains(pointer) {
		if d.state.Open() {
			d.closeMenu()
		} else {
			d.openMenu("")
		}
		return true
	}
	if !d.state.Open() {
		return false
	}
	if d.searchable && d.inputRect.Contains(pointer) {
		return true
	}
	if option := d.optionAt(pointer); option >= 0 {
		d.selectOption(option)
		return true
	}
	if d.menuRect.Contains(pointer) {
		return true
	}
	d.closeMenu()
	return true
}

func (d *Dropdown) handleKey(context *ui.EventContext, event ui.Event) bool {
	if !d.state.Open() {
		switch event.Key {
		case "Enter", " ", "Space", "ArrowDown", "ArrowUp":
			d.openMenu(event.Key)
			return true
		}
		return false
	}
	search := d.canSearch(context)
	if search {
		d.clearInactivePreedit()
		if d.input.preedit.text != "" {
			// These menu keys may edit or accept IME candidates. Escape
			// still closes the menu.
			switch event.Key {
			case "Enter", " ", "Space", "ArrowDown", "ArrowUp":
				return true
			}
		}
		if event.Key != "Escape" && d.input.handleEditKey(context, event.Key, d.id) {
			return true
		}
	}
	if (event.Key == "Space" || event.Key == " ") && search && d.searchFocused() {
		// Only committed text adds spaces to the query; key-down must not
		// select an option while the search owns text input.
		return true
	}
	if !d.rowsCurrent() {
		d.filterOptions(false)
	}
	switch event.Key {
	case "ArrowDown":
		d.moveActive(1)
		return true
	case "ArrowUp":
		d.moveActive(-1)
		return true
	case "Escape", "Enter", " ", "Space":
		if event.Key == "Escape" {
			d.closeMenu()
		} else if index := d.state.activeIndex(); index >= 0 {
			d.selectOption(index)
		}
		if context != nil && !d.state.Open() && d.input != nil && d.input.StateMetadata().Focus && !context.IsDisabled(d) {
			_ = context.Focus(d.id)
		}
		return true
	}
	return false
}

// searchPointer translates only parent-targeted events. An event routed
// directly to the search input is already relative to that element.
func (d *Dropdown) searchPointer(event ui.Event, fromInput bool) ui.Point {
	if fromInput {
		return event.Pointer
	}
	origin := d.style.contentOrigin()
	return ui.Point{X: event.Pointer.X - origin.X - d.inputRect.X, Y: event.Pointer.Y - origin.Y - d.inputRect.Y}
}

// HandleEvent accepts events for the dropdown or its search input and ignores
// text input when search is disabled or the menu is closed.
func (d *Dropdown) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if d.state == nil {
		return false
	}
	input := d.input
	fromInput := input != nil && event.Target == input.ID()
	if event.Target != d.id && !fromInput {
		return false
	}
	d.recheckHover = false
	if event.Type == ui.EventKeyDown {
		keys := editor.Keys(context)
		if keys.ClipboardShortcut(string(event.Key)) && d.canSearch(context) {
			menu, revision := d.state, d.state.menuRevision
			focus := ui.StateMetadataProvider(d)
			if fromInput {
				focus = input
			}
			input.editClipboard(event.Key, keys, d.id, func() bool {
				return d.state == menu && menu.menuRevision == revision && d.input == input &&
					d.canSearch(context) && focus.StateMetadata().Focus && input.currentPreedit().text == ""
			})
			return true
		}
	}
	if input != nil && input.pressTarget != "" {
		switch event.Type {
		case ui.EventPointerCancel, ui.EventPointerDown:
			input.pressTarget, input.selecting = "", false
			if event.Type == ui.EventPointerCancel {
				return true
			}
		case ui.EventPointerMove, ui.EventPointerUp:
			if input.pressRevision != d.state.menuRevision || !d.canSearch(context) || !d.searchFocused() {
				input.selecting = false
			} else if event.Target == input.pressTarget {
				input.movePointerSelection(d.searchPointer(event, fromInput).X)
			}
			if event.Type == ui.EventPointerUp {
				input.pressTarget, input.selecting = "", false
			}
			// A search gesture cannot activate the header or a row, even
			// if the selection ended before the button was released.
			return true
		}
	}
	search := d.canSearch(context)
	if context.IsDisabled(d) || (fromInput && !search) {
		return false
	}
	switch event.Type {
	case ui.EventPointerMove:
		if !fromInput && d.state.Open() {
			d.beforeHover = d.state.activeIndex()
			d.hoverPoint = event.Pointer
			d.recheckHover = d.StateMetadata().Hover
			return d.highlightAt(event.Pointer)
		}
	case ui.EventPointerDown:
		if search {
			pointer := d.searchPointer(event, fromInput)
			searchBounds := ui.Rect{Width: d.inputRect.Width, Height: d.inputRect.Height}
			if fromInput || searchBounds.Contains(pointer) {
				var extend bool
				if context != nil {
					if context.Focus(input.ID()) != nil {
						// The dropdown may be registered without its child.
						_ = context.Focus(d.id)
					}
					extend = editor.Keys(context).Shift
				}
				if !d.canSearch(context) || !d.searchFocused() {
					return false
				}
				d.clearInactivePreedit()
				input.pressTarget, input.pressRevision = event.Target, d.state.menuRevision
				input.beginPointerSelection(pointer.X, extend)
				if capture := editor.Capture(context); capture != nil {
					menu, revision := d.state, input.pressRevision
					capture.Current = func() bool {
						return d.state == menu && menu.menuRevision == revision && d.input == input &&
							input.pressTarget != "" && d.searchFocused()
					}
				}
				return true
			}
		}
		if context != nil && context.Focus(d.id) == nil {
			return true
		}
		return d.StateMetadata().Focus
	case ui.EventPointerUp:
		return !fromInput && context.CanActivatePointerRelease(d.id) && d.handlePointer(event)
	case ui.EventTextEditing:
		focused := d.StateMetadata().Focus
		if fromInput {
			focused = input.StateMetadata().Focus
		}
		if !search || !focused {
			return false
		}
		input.preeditRevision = d.state.menuRevision
		input.updatePreedit(event)
		return true
	case ui.EventTextInput:
		if !search {
			return false
		}
		input.commitText(event.Text)
		return true
	case ui.EventKeyDown:
		return d.handleKey(context, event)
	}
	return false
}
