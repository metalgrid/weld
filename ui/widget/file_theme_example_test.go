package widget_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func ExampleLoadFileTheme() {
	dir, err := os.MkdirTemp("", "weld-theme-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	base := filepath.Join(dir, "base.css")
	light := filepath.Join(dir, "light.css")
	dark := filepath.Join(dir, "dark.css")
	for path, source := range map[string]string{
		base:  `button#save.primary { padding: 6px; background-color: var(--surface); }`,
		light: `:root { --surface: #eee; }`,
		dark:  `:root { --surface: #222; }`,
	} {
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			panic(err)
		}
	}

	save := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
	save.SetStyleClasses("primary")
	theme, err := widget.LoadFileTheme(base, light, dark, save)
	if err != nil {
		panic(err)
	}
	frame := func() {
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		if _, err := save.Layout(nil, constraints); err != nil {
			panic(err)
		}
		paint := ui.NewPaintContext(ui.Point{})
		save.Paint(paint)
		fill := paint.Commands()[0].Color
		fmt.Printf("#%02x%02x%02x\n", fill.R, fill.G, fill.B)
	}
	frame()
	if err := theme.SetDark(true); err != nil {
		panic(err)
	}
	frame()
	if err := os.WriteFile(dark, []byte(`:root { --surface: #333; }`), 0o600); err != nil {
		panic(err)
	}
	if err := theme.Reload(); err != nil {
		panic(err)
	}
	frame()

	// Output:
	// #eeeeee
	// #222222
	// #333333
}
