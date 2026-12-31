package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

//go:embed theme/*.css
var styles embed.FS

var surfaceNames = [...]string{"canvas", "panel", "well", "rule", "accent"}

type placement struct {
	child ui.Element
	box   ui.Rect
}

type studio struct {
	samples [finishCount]specimen
	button  *widget.Button
	state   *widget.Label
	tally   *widget.Label
	theme   *widget.FileTheme
	clicks  int
	faces   [2]facePicker
	source  fs.FS
	css     themeFiles

	children []placement
	index    map[ui.ID]int
	bounds   ui.Rect
	art      []ui.PaintCommand
}

const stampGlyph = '◊'

func newStudio(fonts map[string]ui.Font, themeDir string) (*studio, error) {
	samples, err := newSpecimens()
	if err != nil {
		return nil, err
	}
	s := &studio{samples: samples, index: make(map[ui.ID]int)}
	style := widget.DefaultStyle()
	s.button = widget.NewButton("test-finish", "Test finish", style, s.activate)
	s.button.SetIcon("", stampGlyph)
	var elements []ui.Element
	add := func(child ui.Element) {
		s.index[child.ID()] = len(s.children)
		s.children = append(s.children, placement{child: child})
		elements = append(elements, child)
	}
	label := func(id ui.ID, text, class string) *widget.Label {
		l := widget.NewLabel(id, text, style)
		l.SetAccessibleName(text)
		l.SetStyleClasses(class)
		add(l)
		return l
	}

	label("folio", "SURFACE NOTES   /   01", "index")
	label("title", "Enamel", "title")
	label("intro", "One image. Nine regions. Corners that hold their shape.", "muted")
	label("live", "01   /   LIVE CONTROL", "index")
	label("prompt", "Hover, press, or Tab + Enter.", "muted")
	add(s.button)
	s.state = label("state", "", "emphasis")
	s.tally = label("tally", "", "muted")
	label("atlas", "02   /   SOURCE ROWS", "index")
	for i, sample := range samples {
		label(ui.ID(fmt.Sprintf("row-%d", i)), sample.name, "spec")
	}
	label("source-size", "211 × 177 px  /  2×", "spec")
	label("bench", "03   /   RESIZE BENCH", "index")
	label("stretch", "STRETCH", "spec")
	label("standard", "STANDARD", "spec")
	label("crop", "CROP", "spec")
	label("note", "Outer edges stay fixed; undersize crops inward.", "muted")
	label("legend", "44 / 29 / 44 / 29 px insets     ·     22 × 14.5 logical corner", "spec")

	for i, part := range []string{"label", "icon"} {
		id := []string{"caption", "icon"}[i]
		label(ui.ID(id+"-title"), []string{"CAPTION", "ICON"}[i], "index")
		p := &s.faces[i]
		p.part = part
		p.state = widget.NewDropdownState()
		p.state.Select(0)
		p.menu = widget.NewDropdown(ui.ID(id+"-face"), faceLabels, p.state, style, func(index int) {
			if err := s.selectFace(p, index); err != nil {
				fmt.Fprintln(os.Stderr, "nineslice:", err)
			}
		})
		add(p.menu)
	}
	opts := widget.ThemeOptions{
		Fonts: fonts,
		Skins: map[string]ui.NineSlice{
			"rest":    samples[rest].skin,
			"hover":   samples[hover].skin,
			"pressed": samples[pressed].skin,
		},
	}
	for _, key := range surfaceNames {
		opts.Subjects = append(opts.Subjects, widget.StyleSubject{Key: key, Type: key})
	}
	s.source, err = fs.Sub(styles, "theme")
	if err != nil {
		return nil, err
	}
	if themeDir != "" {
		s.source = os.DirFS(themeDir)
	}
	files, err := readTheme(s.source)
	if err != nil {
		return nil, err
	}
	s.css = files
	s.theme, err = opts.LoadThemeFS(s.css, "studio.css", "fixed.css", "fixed.css", elements...)
	if err != nil {
		return nil, fmt.Errorf("nineslice: load theme: %w", err)
	}
	return s, nil
}

func (s *studio) activate() { s.clicks++ }

func (*studio) ID() ui.ID { return "enamel" }

func (s *studio) InputChildren(yield func(ui.Element, bool) bool) {
	for _, slot := range s.children {
		if !yield(slot.child, slot.box.Width > 0) {
			return
		}
	}
}

func (s *studio) Layout(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
	size := bounds.Max
	s.bounds = ui.Rect{Width: size.Width, Height: size.Height}
	s.art = nil
	for i := range s.children {
		s.children[i].box = ui.Rect{}
	}
	if size.Width <= 0 || size.Height <= 0 {
		return size, nil
	}

	// Report interaction state without choosing the button's appearance in Go.
	state := s.button.StateMetadata()
	name := s.samples[rest].name
	switch {
	case state.Disabled:
		name = "Disabled"
	case state.Active:
		name = s.samples[pressed].name
	case state.Hover:
		name = s.samples[hover].name
	}
	s.state.SetText(name)
	s.state.SetAccessibleName(name)
	tally := fmt.Sprintf("%d activations", s.clicks)
	if s.clicks == 1 {
		tally = "1 activation"
	}
	s.tally.SetText(tally)
	s.tally.SetAccessibleName(tally)

	art := ui.NewPaintContext(ui.Point{})
	art.SetClip(s.bounds)
	if err := s.compose(ctx, art, size); err != nil {
		for i := range s.children {
			s.children[i].box = ui.Rect{}
		}
		return ui.Size{}, fmt.Errorf("nineslice: lay out studio: %w", err)
	}
	s.art = art.Commands()
	return size, nil
}

func (s *studio) compose(ctx *ui.LayoutContext, art *ui.PaintContext, size ui.Size) error {
	// Window managers can tile below the requested minimum. The full
	// board needs 517 units, including the legend, but not its usual margins.
	if size.Width < minWidth || size.Height < 520 {
		if err := s.compact(ctx, art, size); err != nil {
			return err
		}
		if size.Height >= 270 && size.Width >= 280 {
			width := min(size.Width-24, 300)
			return s.placeFaces(ctx, (size.Width-width)/2, 8, width)
		}
		for _, p := range s.faces {
			p.state.SetOpen(false)
		}
		return nil
	}
	width := min(size.Width-56, 900)
	x, y := (size.Width-width)/2, (size.Height-514)/2
	atlasWidth := min(float32(236), 208+(width-434)*0.12)
	liveWidth := width - atlasWidth - 16
	ax := x + liveWidth + 16

	frame := s.theme.Styles()
	for _, layer := range []struct {
		key string
		box ui.Rect
	}{
		{"canvas", s.bounds},
		{"accent", ui.Rect{X: x, Y: y + 9, Width: 12, Height: 2}},
		{"rule", ui.Rect{X: x, Y: y + 92, Width: width, Height: 1}},
		{"panel", ui.Rect{X: x, Y: y + 108, Width: liveWidth, Height: 211}},
		{"panel", ui.Rect{X: ax, Y: y + 108, Width: atlasWidth, Height: 211}},
		{"well", ui.Rect{X: ax + 12, Y: y + 149, Width: atlasWidth - 24, Height: 130}},
		{"panel", ui.Rect{X: x, Y: y + 335, Width: width, Height: 150}},
		{"rule", ui.Rect{X: x, Y: y + 494, Width: width, Height: 1}},
	} {
		if err := paintSurface(art, frame, layer.key, layer.box); err != nil {
			return err
		}
	}

	lx, rx := x+18, ax+18
	for i, sample := range s.samples {
		// These are direct views into the original atlas, displayed at 2× density.
		top := y + 157 + float32(i)*40
		box := ui.Rect{X: rx, Y: top, Width: cellWidth / float32(assetScale), Height: cellHeight / float32(assetScale)}
		if err := art.DrawImage(sample.image, box); err != nil {
			return fmt.Errorf("draw source row %s: %w", sample.name, err)
		}
		if err := s.place(ctx, ui.ID(fmt.Sprintf("row-%d", i)), ui.Rect{X: rx + 117, Y: top, Width: atlasWidth - 151, Height: box.Height}); err != nil {
			return err
		}
	}

	// The same rest skin is drawn in all three wells. Only the first well
	// grows with the window. The last is below both combined border widths.
	wide := width - 244
	for _, proof := range []struct {
		name ui.ID
		box  ui.Rect
	}{
		{"stretch", ui.Rect{X: lx, Y: y + 391, Width: wide, Height: 48}},
		{"standard", ui.Rect{X: lx + wide + 32, Y: y + 397, Width: 96, Height: 36}},
		{"crop", ui.Rect{X: lx + wide + 160, Y: y + 404, Width: 34, Height: 22}},
	} {
		if err := art.DrawNineSlice(s.samples[rest].skin, proof.box); err != nil {
			return fmt.Errorf("draw %s sample: %w", proof.name, err)
		}
		if err := s.place(ctx, proof.name, ui.Rect{X: proof.box.X, Y: y + 369, Width: max(64, proof.box.Width), Height: 16}); err != nil {
			return err
		}
	}

	for _, item := range []struct {
		id  ui.ID
		box ui.Rect
	}{
		{"folio", ui.Rect{X: x + 20, Y: y, Width: width - 20, Height: 20}},
		{"title", ui.Rect{X: x, Y: y + 19, Width: width - 284, Height: 48}},
		{"intro", ui.Rect{X: x, Y: y + 67, Width: width, Height: 19}},
		{"live", ui.Rect{X: lx, Y: y + 121, Width: liveWidth - 36, Height: 20}},
		{"prompt", ui.Rect{X: lx, Y: y + 149, Width: liveWidth - 36, Height: 20}},
		{s.button.ID(), ui.Rect{X: lx, Y: y + 180, Width: liveWidth - 36, Height: 62}},
		{"state", ui.Rect{X: lx, Y: y + 255, Width: liveWidth - 36, Height: 21}},
		{"tally", ui.Rect{X: lx, Y: y + 279, Width: liveWidth - 36, Height: 20}},
		{"atlas", ui.Rect{X: rx, Y: y + 121, Width: atlasWidth - 36, Height: 20}},
		{"source-size", ui.Rect{X: rx, Y: y + 284, Width: atlasWidth - 36, Height: 20}},
		{"bench", ui.Rect{X: lx, Y: y + 346, Width: width - 36, Height: 19}},
		{"note", ui.Rect{X: lx, Y: y + 451, Width: width - 36, Height: 20}},
		{"legend", ui.Rect{X: x, Y: y + 498, Width: width, Height: 19}},
	} {
		if err := s.place(ctx, item.id, item.box); err != nil {
			return err
		}
	}
	return s.placeFaces(ctx, x+width-276, y+6, 276)
}

func (s *studio) compact(ctx *ui.LayoutContext, art *ui.PaintContext, size ui.Size) error {
	if err := paintSurface(art, s.theme.Styles(), "canvas", s.bounds); err != nil {
		return err
	}
	width := min(float32(540), size.Width-2*min(float32(24), size.Width/10))
	height := min(float32(62), size.Height)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	if err := s.place(ctx, s.button.ID(), ui.Rect{X: x, Y: y, Width: width, Height: height}); err != nil {
		return err
	}
	if size.Height < 200 || width < 160 {
		return nil
	}
	if size.Height >= 270 && size.Height < 320 && size.Width >= 280 {
		return nil
	}
	if err := s.place(ctx, "title", ui.Rect{X: x, Y: y - 60, Width: width, Height: 48}); err != nil {
		return err
	}
	if err := s.place(ctx, "state", ui.Rect{X: x, Y: y + height + 10, Width: width, Height: 21}); err != nil {
		return err
	}
	return s.place(ctx, "tally", ui.Rect{X: x, Y: y + height + 34, Width: width, Height: 20})
}

func (s *studio) place(ctx *ui.LayoutContext, id ui.ID, box ui.Rect) error {
	i, ok := s.index[id]
	if !ok {
		return fmt.Errorf("unknown child %q", id)
	}
	slot := &s.children[i]
	size := ui.Size{Width: box.Width, Height: box.Height}
	if _, err := slot.child.Layout(ctx, ui.Constraints{Min: size, Max: size}); err != nil {
		return fmt.Errorf("place %q: %w", id, err)
	}
	slot.box = box
	return nil
}

func paintSurface(ctx *ui.PaintContext, styles widget.StyleFrame, key string, box ui.Rect) error {
	style, ok := styles.Lookup(key, 0)
	if !ok {
		return fmt.Errorf("missing CSS surface %q", key)
	}
	radius, _ := style.Radius()
	cmd := ui.PaintCommand{Rect: box, RoundedRect: ui.RoundedRect{Radius: radius}}
	if fill, ok := style.Gradient(); ok {
		cmd.Type, cmd.Gradient = ui.PaintGradient, *fill
	} else if fill, ok := style.Fill(); ok {
		cmd.Type, cmd.Color = ui.PaintRoundedRect, fill
		if radius == 0 {
			cmd.Type = ui.PaintRect
		}
	} else {
		return fmt.Errorf("missing fill for CSS surface %q", key)
	}
	ctx.Add(cmd)
	return nil
}

func (s *studio) Paint(ctx *ui.PaintContext) {
	ctx.SetClip(s.bounds)
	ctx.Append(s.art)
	for _, slot := range s.children {
		if slot.box.Width <= 0 {
			continue
		}
		child := ctx.Child(ui.Point{X: slot.box.X, Y: slot.box.Y})
		child.SetClip(ui.Rect{Width: slot.box.Width, Height: slot.box.Height})
		slot.child.Paint(child)
		ctx.Append(child.Commands())
	}
}

func (s *studio) buttonBox() ui.Rect { return s.children[s.index[s.button.ID()]].box }

func (s *studio) CursorAt(at ui.Point) ui.Cursor {
	if s.faceAt(at) != nil {
		return ui.CursorPointer
	}
	if s.buttonBox().Contains(at) && !s.button.StateMetadata().Disabled {
		return ui.CursorPointer
	}
	return ui.CursorDefault
}

func (s *studio) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	switch event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp:
		slot := s.faceAt(event.Pointer)
		if event.Type == ui.EventPointerDown {
			for _, p := range s.faces {
				if slot == nil || slot.child != p.menu {
					p.state.SetOpen(false)
				}
			}
		}
		if slot != nil {
			event.Target = slot.child.ID()
			event.Pointer.X -= slot.box.X
			event.Pointer.Y -= slot.box.Y
			return ctx.HandleEvent(slot.child, event)
		}
		box := s.buttonBox()
		if box.Width > 0 && box.Contains(event.Pointer) {
			event.Target = s.button.ID()
			event.Pointer.X -= box.X
			event.Pointer.Y -= box.Y
			return ctx.HandleEvent(s.button, event)
		}
	}
	return false
}
