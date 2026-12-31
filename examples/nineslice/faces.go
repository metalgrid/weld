package main

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"testing/fstest"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

var faceLabels = []string{"Theme default", "Go Regular", "Go Mono", "Go Bold", "Go Italic"}
var faceNames = []string{"", "caption", "icon", "bold", "italic"}

type facePicker struct {
	part    string
	menu    *widget.Dropdown
	state   *widget.DropdownState
	applied int
}

// Keep the last accepted files in memory. Preview changes must not read
// partially edited files or overwrite the user's CSS.
type themeFiles = fstest.MapFS

func readTheme(source fs.FS) (themeFiles, error) {
	files := themeFiles{}
	for _, name := range []string{"studio.css", "fixed.css"} {
		info, err := fs.Stat(source, name)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", name)
		}
		f, err := source.Open(name)
		if err != nil {
			return nil, err
		}
		const limit = 256 << 10
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if len(data) > limit {
			return nil, fmt.Errorf("%s exceeds 256 KiB", name)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	return files, nil
}

func (s *studio) reload() error {
	files, err := readTheme(s.source)
	if err != nil {
		return err
	}
	// Check the edited defaults without letting preview rules hide errors.
	previous := maps.Clone(s.css)
	maps.Copy(s.css, files)
	if err := s.theme.Reload(); err != nil {
		maps.Copy(s.css, previous)
		return err
	}
	for i := range s.faces {
		s.faces[i].state.SetOpen(false)
		s.faces[i].state.Select(0)
		s.faces[i].applied = 0
	}
	return nil
}

func (s *studio) selectFace(p *facePicker, index int) error {
	var rules string
	for _, face := range s.faces {
		if name := faceNames[face.state.Selected()]; name != "" {
			rules += fmt.Sprintf("\nbutton#test-finish::part(%s) { font-family: %q; }\n", face.part, name)
		}
	}
	// The loader retains the map. Add preview rules only during compilation.
	fixed := s.css["fixed.css"]
	s.css["fixed.css"] = &fstest.MapFile{Data: []byte(string(fixed.Data) + rules)}
	defer func() { s.css["fixed.css"] = fixed }()
	if err := s.theme.Reload(); err != nil {
		p.state.Select(p.applied)
		return err
	}
	p.applied = index
	return nil
}

func (s *studio) placeFaces(ctx *ui.LayoutContext, x, y, width float32) error {
	w := (width - 12) / 2
	for i, p := range s.faces {
		left := x + float32(i)*(w+12)
		if !p.menu.StateMetadata().Focus {
			p.state.SetOpen(false)
		}
		if err := s.place(ctx, []ui.ID{"caption-title", "icon-title"}[i], ui.Rect{X: left, Y: y, Width: w, Height: 16}); err != nil {
			return err
		}
		slot := &s.children[s.index[p.menu.ID()]]
		size, err := p.menu.Layout(ctx, ui.Constraints{Min: ui.Size{Width: w}, Max: ui.Size{Width: w, Height: s.bounds.Height - y - 18}})
		if err != nil {
			return err
		}
		slot.box = ui.Rect{X: left, Y: y + 18, Width: w, Height: size.Height}
	}
	return nil
}

func (s *studio) faceAt(at ui.Point) *placement {
	for _, p := range s.faces {
		slot := &s.children[s.index[p.menu.ID()]]
		if slot.box.Width > 0 && slot.box.Contains(at) {
			return slot
		}
	}
	return nil
}
