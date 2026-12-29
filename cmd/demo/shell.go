package main

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	shellPadding       = 16
	shellGap           = 8
	shellTitleHeight   = 40
	shellToolbarHeight = 40
	shellStatusHeight  = 32
	shellSidebarWidth  = 160
	shellCompactWidth  = 96

	shellCompactPadding       = 8
	shellCompactGap           = 4
	shellCompactTitleHeight   = 32
	shellCompactToolbarHeight = 32
	shellCompactStatusHeight  = 32
	shellMinimumWidth         = 320
	shellMinimumHeight        = 288
)

// demoShell lays out the demo chrome without adding a new toolkit widget.
// Existing chrome elements retain their stable IDs for the demo router.
type demoShell struct {
	id           ui.ID
	title        ui.Element
	controls     []ui.Element
	toolbar      []ui.Element
	sidebar      []ui.Element
	tabs         ui.Element
	status       []ui.Element
	rects        map[ui.ID]ui.Rect
	sidebarWidth float32
	compact      bool
	paddingX     float32
	metrics      shellMetrics
}

// shellMetrics groups the vertical chrome measurements selected for a layout.
type shellMetrics struct {
	paddingY      float32
	gap           float32
	titleHeight   float32
	toolbarHeight float32
	statusHeight  float32
}

var (
	shellWideMetrics = shellMetrics{
		paddingY: shellPadding, gap: shellGap, titleHeight: shellTitleHeight,
		toolbarHeight: shellToolbarHeight, statusHeight: shellStatusHeight,
	}
	shellCompactMetrics = shellMetrics{
		paddingY: shellCompactPadding, gap: shellCompactGap, titleHeight: shellCompactTitleHeight,
		toolbarHeight: shellCompactToolbarHeight, statusHeight: shellCompactStatusHeight,
	}
)

func newDemoShell(id ui.ID, tabs ui.Element, title ui.Element, controls, toolbar, sidebar, status []ui.Element) *demoShell {
	return &demoShell{
		id: id, title: title, controls: controls, toolbar: toolbar,
		sidebar: sidebar, tabs: tabs, status: status, rects: make(map[ui.ID]ui.Rect),
		paddingX: shellPadding, metrics: shellWideMetrics,
	}
}

func (s *demoShell) ID() ui.ID {
	return s.id
}

func (s *demoShell) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if s == nil || s.tabs == nil {
		return ui.Size{}, errors.New("demo: shell tabs are required")
	}
	if len(s.controls) == 0 || s.title == nil {
		return ui.Size{}, errors.New("demo: shell title and window controls are required")
	}
	size := constraints.Max.Constrain(constraints)
	if size.Width <= 0 || size.Height <= 0 {
		return ui.Size{}, errors.New("demo: shell viewport must be positive")
	}
	// Keep a usable logical viewport when the platform reports a tiny resize.
	size.Width = max(size.Width, shellMinimumWidth)
	size.Height = max(size.Height, shellMinimumHeight)

	s.compact = size.Width < 800
	s.metrics = shellWideMetrics
	if s.compact {
		s.metrics = shellCompactMetrics
	}

	// Compact navigation reserves less horizontal space on narrow windows.
	s.sidebarWidth = min(shellSidebarWidth, (size.Width-2*s.paddingX)/3)
	if s.compact {
		s.sidebarWidth = min(shellCompactWidth, s.sidebarWidth)
	}
	innerWidth := size.Width - 2*s.paddingX
	innerHeight := size.Height - 2*s.metrics.paddingY
	contentHeight := innerHeight - s.metrics.titleHeight - s.metrics.toolbarHeight - s.metrics.statusHeight - 3*s.metrics.gap
	if innerWidth <= 0 || contentHeight <= 0 {
		return ui.Size{}, fmt.Errorf("demo: shell viewport is too small: %v", size)
	}
	s.rects = make(map[ui.ID]ui.Rect)
	if err := s.layoutTitle(context, size); err != nil {
		return ui.Size{}, err
	}
	toolbarRect := ui.Rect{X: s.paddingX, Y: s.metrics.paddingY + s.metrics.titleHeight + s.metrics.gap, Width: innerWidth, Height: s.metrics.toolbarHeight}
	if err := s.layoutRow(context, s.toolbar, toolbarRect); err != nil {
		return ui.Size{}, err
	}
	bodyY := toolbarRect.Y + s.metrics.toolbarHeight + s.metrics.gap
	sidebarRect := ui.Rect{X: s.paddingX, Y: bodyY, Width: s.sidebarWidth, Height: contentHeight}
	if err := s.layoutColumn(context, s.sidebar, sidebarRect); err != nil {
		return ui.Size{}, err
	}
	tabsRect := ui.Rect{
		X: sidebarRect.X + sidebarRect.Width + s.metrics.gap, Y: bodyY,
		Width: max(0, innerWidth-s.sidebarWidth-s.metrics.gap), Height: contentHeight,
	}
	if err := s.layoutFixedElement(context, s.tabs, tabsRect); err != nil {
		return ui.Size{}, err
	}
	statusRect := ui.Rect{X: s.paddingX, Y: size.Height - s.metrics.paddingY - s.metrics.statusHeight, Width: innerWidth, Height: s.metrics.statusHeight}
	if err := s.layoutStatus(context, statusRect); err != nil {
		return ui.Size{}, err
	}
	return size, nil
}

// sidebarLabel keeps one routing identity while selecting between two fixed CSS hosts.
type sidebarLabel struct {
	*widget.Label
	compactHost *widget.Label
	demo        *demo
}

func (d *demo) newSidebarLabel(id ui.ID, text string, style widget.Style) *sidebarLabel {
	label := widget.NewLabel(id, text, style)
	compactHost := widget.NewLabel(id+"-compact", "", style)
	compactHost.SetStyleClasses("compact-sidebar")
	sidebar := &sidebarLabel{Label: label, compactHost: compactHost, demo: d}
	d.elements = append(d.elements, sidebar)
	d.themedElements = append(d.themedElements, label, compactHost)
	return sidebar
}

func (l *sidebarLabel) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if !l.demo.shell.compact {
		return l.Label.Layout(context, constraints)
	}
	l.compactHost.SetStateMetadata(l.StateMetadata())
	style, err := l.demo.fileTheme.HostStyle(l.compactHost)
	if err != nil {
		return ui.Size{}, err
	}
	return l.LayoutResolved(context, constraints, style)
}

func (s *demoShell) layoutTitle(context *ui.LayoutContext, size ui.Size) error {
	controlsWidth := float32(0)
	controlSizes := make([]ui.Size, len(s.controls))
	for i, control := range s.controls {
		controlSize, err := control.Layout(context, ui.Constraints{Max: ui.Size{Width: size.Width, Height: s.metrics.titleHeight}})
		if err != nil {
			return fmt.Errorf("demo: layout shell control %q: %w", control.ID(), err)
		}
		controlSizes[i] = controlSize
		controlsWidth += controlSize.Width
	}
	if controlsWidth > size.Width-2*s.paddingX {
		return fmt.Errorf("demo: shell viewport is too narrow for window controls")
	}
	controlsX := size.Width - s.paddingX - controlsWidth
	for i, control := range s.controls {
		rect := ui.Rect{X: controlsX, Y: s.metrics.paddingY, Width: controlSizes[i].Width, Height: s.metrics.titleHeight}
		if err := s.layoutFixedElement(context, control, rect); err != nil {
			return err
		}
		controlsX += controlSizes[i].Width
	}
	firstControl := s.rects[s.controls[0].ID()]
	titleWidth := max(0, firstControl.X-s.paddingX-s.metrics.gap)
	return s.layoutFixedElement(context, s.title, ui.Rect{X: s.paddingX, Y: s.metrics.paddingY, Width: titleWidth, Height: s.metrics.titleHeight})
}

// layoutRow places items at their intrinsic sizes from the left edge.
func (s *demoShell) layoutRow(context *ui.LayoutContext, elements []ui.Element, bounds ui.Rect) error {
	x := bounds.X
	for _, element := range elements {
		if x >= bounds.X+bounds.Width {
			return nil
		}
		remaining := bounds
		remaining.X = x
		remaining.Width = bounds.X + bounds.Width - x
		if err := s.layoutElement(context, element, remaining); err != nil {
			return err
		}
		rect := s.rects[element.ID()]
		x = rect.X + rect.Width + s.metrics.gap
	}
	return nil
}

// layoutColumn keeps navigation rows compact instead of stretching them to
// fill the body height.
func (s *demoShell) layoutColumn(context *ui.LayoutContext, elements []ui.Element, bounds ui.Rect) error {
	y := bounds.Y
	for _, element := range elements {
		if y >= bounds.Y+bounds.Height {
			return nil
		}
		remaining := bounds
		remaining.Y = y
		remaining.Height = bounds.Y + bounds.Height - y
		if err := s.layoutElement(context, element, remaining); err != nil {
			return err
		}
		rect := s.rects[element.ID()]
		y = rect.Y + rect.Height + s.metrics.gap
	}
	return nil
}

// layoutStatus keeps the status message left-aligned and the final item at
// the right edge, as in the reference chrome.
func (s *demoShell) layoutStatus(context *ui.LayoutContext, bounds ui.Rect) error {
	if len(s.status) == 0 {
		return nil
	}
	last := s.status[len(s.status)-1]
	lastSize, err := last.Layout(context, ui.Constraints{Max: ui.Size{Width: bounds.Width, Height: bounds.Height}})
	if err != nil {
		return fmt.Errorf("demo: layout shell status %q: %w", last.ID(), err)
	}
	lastRect := ui.Rect{
		X: bounds.X + bounds.Width - min(bounds.Width, lastSize.Width), Y: bounds.Y,
		Width: min(bounds.Width, lastSize.Width), Height: min(bounds.Height, lastSize.Height),
	}
	if err := s.layoutFixedElement(context, last, lastRect); err != nil {
		return err
	}
	if len(s.status) == 1 {
		return nil
	}
	leading := bounds
	leading.Width = max(0, lastRect.X-s.metrics.gap-bounds.X)
	return s.layoutRow(context, s.status[:len(s.status)-1], leading)
}

func (s *demoShell) layoutElement(context *ui.LayoutContext, element ui.Element, bounds ui.Rect) error {
	if element == nil {
		return errors.New("demo: shell contains a nil element")
	}
	constraints := ui.Constraints{Max: ui.Size{Width: bounds.Width, Height: bounds.Height}}
	size, err := element.Layout(context, constraints)
	if err != nil {
		return fmt.Errorf("demo: layout shell element %q: %w", element.ID(), err)
	}
	size = size.Constrain(constraints)
	rect := bounds
	rect.Width = min(rect.Width, size.Width)
	rect.Height = min(rect.Height, size.Height)
	s.rects[element.ID()] = rect
	return nil
}

// layoutFixedElement gives explicitly positioned children their complete
// rectangle, including the tab widget's resizable content area.
func (s *demoShell) layoutFixedElement(context *ui.LayoutContext, element ui.Element, bounds ui.Rect) error {
	if element == nil {
		return errors.New("demo: shell contains a nil element")
	}
	size := ui.Size{Width: bounds.Width, Height: bounds.Height}
	if _, err := element.Layout(context, ui.Constraints{Min: size, Max: size}); err != nil {
		return fmt.Errorf("demo: layout shell element %q: %w", element.ID(), err)
	}
	s.rects[element.ID()] = bounds
	return nil
}

func (s *demoShell) Paint(context *ui.PaintContext) {
	s.paintElement(context, s.title)
	for _, group := range [][]ui.Element{s.controls, s.toolbar, s.sidebar, {s.tabs}, s.status} {
		for _, element := range group {
			s.paintElement(context, element)
		}
	}
}

func (s *demoShell) paintElement(context *ui.PaintContext, element ui.Element) {
	if element == nil {
		return
	}
	rect := s.rects[element.ID()]
	child := context.Child(ui.Point{X: rect.X, Y: rect.Y})
	child.SetClip(ui.Rect{Width: rect.Width, Height: rect.Height})
	element.Paint(child)
	context.Append(child.Commands())
}

func (s *demoShell) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != s.id {
		for _, element := range s.elements() {
			if element != nil && element.ID() == event.Target {
				return context.HandleEvent(element, event)
			}
		}
		return false
	}
	if event.Type != ui.EventPointerMove && event.Type != ui.EventPointerDown && event.Type != ui.EventPointerUp && event.Type != ui.EventMouseWheel {
		return false
	}
	element, local := s.hitAt(event.Pointer)
	if element == nil {
		return false
	}
	event.Pointer = local
	event.Target = element.ID()
	return context.HandleEvent(element, event)
}

func (s *demoShell) hitAt(point ui.Point) (ui.Element, ui.Point) {
	for _, element := range s.elements() {
		if element == nil {
			continue
		}
		rect := s.rects[element.ID()]
		local := ui.Point{X: point.X - rect.X, Y: point.Y - rect.Y}
		if (ui.Rect{Width: rect.Width, Height: rect.Height}).Contains(local) {
			return element, local
		}
	}
	return nil, ui.Point{}
}

func (s *demoShell) CursorAt(point ui.Point) ui.Cursor {
	element, local := s.hitAt(point)
	if provider, ok := element.(ui.CursorProvider); ok {
		return provider.CursorAt(local)
	}
	return ui.CursorAuto
}

func (s *demoShell) elements() []ui.Element {
	elements := []ui.Element{s.title, s.tabs}
	for _, group := range [][]ui.Element{s.controls, s.toolbar, s.sidebar, s.status} {
		elements = append(elements, group...)
	}
	return elements
}
