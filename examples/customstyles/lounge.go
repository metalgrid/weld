package main

import (
	"embed"
	"fmt"
	"os"
	"time"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

//go:embed theme/base.css theme/light.css theme/dark.css
var themeFiles embed.FS

const (
	wallpaperKey  = "alpine-basin"
	panelKey      = "station-glass"
	portraitFlags = widget.StyleHover | widget.StyleFocus | widget.StyleActive | widget.StyleSelected
)

type lounge struct {
	theme *widget.FileTheme
	dark  bool

	clock, date, status, mode *widget.Label
	intro, heading, hint      *widget.Label
	enlarge                   *widget.Label
	palette                   *widget.Button
	portraits                 [3]*portrait

	children []placedElement
	bounds   ui.Rect
	art      []ui.PaintCommand
}

type placedElement struct {
	element ui.Element
	bounds  ui.Rect
}

func newLounge(dark bool, now time.Time) (*lounge, error) {
	v := &lounge{}
	style := widget.DefaultStyle()
	label := func(id ui.ID, text string) *widget.Label {
		l := widget.NewLabel(id, text, style)
		l.SetAccessibleName(text)
		return l
	}
	v.intro = label("station-kicker", "STILLWATER STATION  /  04")
	v.clock, v.date = label("clock", ""), label("date", "")
	v.clock.SetFont("go-mono", style.FontSize)
	v.setClock(now)
	v.mode = label("mode", "DEMO MODE")
	v.heading = label("heading", "Choose a portrait")
	v.hint = label("hint", "Preview a fictional explorer. No sign-in.")
	v.status = label("status", "")
	v.enlarge = label("enlarge", "Enlarge to open the station panel.")
	v.palette = widget.NewButton("palette", "", style, v.togglePalette)

	portraits := [...]struct{ id, name string }{{"mara", "Mara"}, {"sol", "Sol"}, {"ika", "Ika"}}
	themed := []ui.Element{v.intro, v.clock, v.date, v.mode, v.heading, v.hint, v.status, v.palette, v.enlarge}
	options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
		{Key: wallpaperKey, Type: "wallpaper", Parts: []string{
			"orb", "halo", "specks", "far-ridge", "snow", "near-ridge", "lake", "shore", "ripples", "trees", "veil", "masthead", "index", "legend",
		}},
		{Key: panelKey, Type: "glass-panel", Parts: []string{"divider", "mode-badge", "status-badge", "signal", "folio"}},
	}}
	for i, p := range portraits {
		v.portraits[i] = &portrait{key: p.id, name: p.name, index: i, lounge: v}
		options.Subjects = append(options.Subjects, widget.StyleSubject{
			Key: p.id, Type: "portrait", ID: p.id, Classes: []string{"crew"}, States: portraitFlags,
			Parts: []string{"well", "jacket", "skin", "hair", "detail", "ring", "tick"},
		})
	}
	v.selectPortrait(v.portraits[0])

	// Only visible retained widgets are theme elements. The custom drawing
	// subjects are registered independently and share the same palette switch.
	theme, err := options.LoadThemeFS(themeFiles, "theme/base.css", "theme/light.css", "theme/dark.css", themed...)
	if err != nil {
		return nil, fmt.Errorf("customstyles: load embedded CSS: %w", err)
	}
	v.theme = theme
	if err := v.setPalette(dark); err != nil {
		return nil, err
	}
	// Keep the routing order stable even if the window temporarily becomes too small.
	for _, child := range []ui.Element{v.intro, v.clock, v.date, v.mode, v.heading, v.hint,
		v.portraits[0], v.portraits[1], v.portraits[2], v.status, v.palette, v.enlarge} {
		v.children = append(v.children, placedElement{element: child})
	}
	return v, nil
}

func (v *lounge) selectPortrait(choice *portrait) {
	for _, p := range v.portraits {
		p.selected = p == choice
	}
	text := choice.name + " selected"
	v.status.SetText(text)
	v.status.SetAccessibleName(text)
}

func (v *lounge) setClock(now time.Time) {
	clock, date := now.Format("15:04"), now.Format("Mon, 02 Jan 2006")
	v.clock.SetText(clock)
	v.clock.SetAccessibleName("Local time: " + clock)
	v.date.SetText(date)
	v.date.SetAccessibleName(date)
}

func (v *lounge) setPalette(dark bool) error {
	if err := v.theme.SetDark(dark); err != nil {
		return fmt.Errorf("customstyles: select palette: %w", err)
	}
	v.dark = dark
	if dark {
		v.palette.SetText("Switch to Day")
	} else {
		v.palette.SetText("Switch to Night")
	}
	return nil
}

func (v *lounge) togglePalette() {
	if err := v.setPalette(!v.dark); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func (*lounge) ID() ui.ID { return "stillwater" }

func (v *lounge) InputChildren(yield func(ui.Element, bool) bool) {
	for _, child := range v.children {
		if !yield(child.element, child.bounds.Width > 0 && child.bounds.Height > 0) {
			return
		}
	}
}

func (v *lounge) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	size := c.Max
	v.bounds = ui.Rect{Width: size.Width, Height: size.Height}
	v.art = nil
	for i := range v.children {
		v.children[i].bounds = ui.Rect{}
	}
	if size.Width <= 0 || size.Height <= 0 {
		return size, nil
	}

	// Capture once for the frame. All custom layers and both stateful parts
	// and hosts read that snapshot, not the current palette or the CSS files.
	frame := v.theme.Styles()
	canvas := drawing{PaintContext: ui.NewPaintContext(ui.Point{})}
	canvas.SetClip(v.bounds)
	if err := canvas.wallpaper(frame, v.bounds); err != nil {
		return ui.Size{}, fmt.Errorf("customstyles: draw wallpaper: %w", err)
	}
	if err := v.layoutPanel(ctx, canvas, frame, size); err != nil {
		return ui.Size{}, fmt.Errorf("customstyles: lay out panel: %w", err)
	}
	v.art = canvas.Commands()
	return size, nil
}

func (v *lounge) layoutPanel(ctx *ui.LayoutContext, art drawing, frame widget.StyleFrame, size ui.Size) error {
	style, ok := frame.Lookup(panelKey, 0)
	if !ok {
		return fmt.Errorf("missing style %q", panelKey)
	}
	width, hasWidth := style.Width()
	height, hasHeight := style.Height()
	if !hasWidth || width.Auto || !hasHeight || height.Auto || width.PX <= 0 || height.PX <= 0 {
		return fmt.Errorf("%s requires a positive CSS width and height", panelKey)
	}
	if size.Width < width.PX+28 || size.Height < height.PX+28 {
		return v.place(ctx, v.enlarge, ui.Rect{X: 14, Y: 14, Width: size.Width - 28, Height: 26})
	}
	panel := ui.Rect{X: (size.Width - width.PX) / 2, Y: (size.Height - height.PX) / 2, Width: width.PX, Height: height.PX}
	if size.Width >= 950 {
		panel.X = size.Width - width.PX - 0.065*size.Width
		if err := art.masthead(ctx, frame, size); err != nil {
			return err
		}
	}
	if err := art.surface(panel, style); err != nil {
		return err
	}
	left, _ := style.PaddingLeft()
	right, _ := style.PaddingRight()
	top, _ := style.PaddingTop()
	body := ui.Rect{X: panel.X + left, Y: panel.Y + top, Width: panel.Width - left - right}
	at := func(x, y, w, h float32) ui.Rect {
		return ui.Rect{X: body.X + x, Y: body.Y + y, Width: w, Height: h}
	}
	badge := at(body.Width-108, 0, 108, 24)
	status := at(0, 345, 160, 28)
	for _, layer := range []struct {
		name string
		box  ui.Rect
	}{{"divider", at(0, 132, body.Width, 1)}, {"mode-badge", badge}, {"status-badge", status}, {"signal", at(11, 356, 6, 6)}} {
		part, _ := frame.Part(panelKey, layer.name, 0)
		if err := art.surface(layer.box, part); err != nil {
			return fmt.Errorf("%s: %w", layer.name, err)
		}
	}

	for _, item := range []struct {
		widget ui.Element
		box    ui.Rect
	}{
		{v.intro, at(0, 0, body.Width-122, 24)},
		{v.clock, at(0, 24, body.Width, 79)},
		{v.date, at(0, 103, body.Width, 20)},
		{v.mode, badge},
		{v.heading, at(0, 148, body.Width, 33)},
		{v.hint, at(0, 182, body.Width, 22)},
		{v.status, at(25, 345, status.Width-29, status.Height)},
		{v.palette, at(body.Width-160, 392, 160, 43)},
	} {
		if err := v.place(ctx, item.widget, item.box); err != nil {
			return err
		}
	}
	const gap = 12
	widthPerCard := (body.Width - 2*gap) / float32(len(v.portraits))
	for i, p := range v.portraits {
		box := at(float32(i)*(widthPerCard+gap), 216, widthPerCard, 112)
		if err := v.place(ctx, p, box); err != nil {
			return err
		}
		layer := drawing{PaintContext: art.Child(point(box.X, box.Y))}
		layer.SetClip(p.bounds)
		if err := p.draw(ctx, layer, frame); err != nil {
			return fmt.Errorf("draw portrait %q: %w", p.name, err)
		}
		art.Append(layer.Commands())
	}
	return art.text(ctx, frame, panelKey, "folio", "04  /  ALPINE BASIN", point(body.X, body.Y+406))
}

func (v *lounge) place(ctx *ui.LayoutContext, child ui.Element, bounds ui.Rect) error {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return nil
	}
	size := ui.Size{Width: bounds.Width, Height: bounds.Height}
	if _, err := child.Layout(ctx, ui.Constraints{Min: size, Max: size}); err != nil {
		return fmt.Errorf("layout %q: %w", child.ID(), err)
	}
	for i, slot := range v.children {
		if slot.element == child {
			v.children[i].bounds = bounds
			return nil
		}
	}
	return fmt.Errorf("unknown child %q", child.ID())
}

func (v *lounge) Paint(ctx *ui.PaintContext) {
	ctx.SetClip(v.bounds)
	ctx.Append(v.art)
	for _, child := range v.children {
		if child.bounds.Width <= 0 || child.bounds.Height <= 0 {
			continue
		}
		local := ctx.Child(ui.Point{X: child.bounds.X, Y: child.bounds.Y})
		local.SetClip(ui.Rect{Width: child.bounds.Width, Height: child.bounds.Height})
		child.element.Paint(local)
		ctx.Append(local.Commands())
	}
}

func (v *lounge) controlAt(p ui.Point) (placedElement, bool) {
	for _, child := range v.children {
		if target, ok := child.element.(ui.TabStop); ok && target.TabStop() && child.bounds.Width > 0 && child.bounds.Height > 0 && child.bounds.Contains(p) {
			return child, true
		}
	}
	return placedElement{}, false
}

func (v *lounge) CursorAt(p ui.Point) ui.Cursor {
	if _, ok := v.controlAt(p); ok {
		return ui.CursorPointer
	}
	return ui.CursorDefault
}

func (v *lounge) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	switch event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp:
		if child, ok := v.controlAt(event.Pointer); ok {
			event.Target = child.element.ID()
			event.Pointer.X -= child.bounds.X
			event.Pointer.Y -= child.bounds.Y
			return ctx.HandleEvent(child.element, event)
		}
	}
	return false
}
