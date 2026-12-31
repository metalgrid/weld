package weld

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/tray"
	"github.com/metalgrid/weld/ui"
)

func TestTraySnapshot(t *testing.T) {
	raw := image.NewRGBA(image.Rect(0, 0, 3, 2))
	raw.SetRGBA(1, 1, color.RGBA{R: 2, G: 3, B: 4, A: 85})
	icon, err := ui.NewImage(raw)
	if err != nil {
		t.Fatal(err)
	}
	crop, err := icon.Region(image.Rect(1, 1, 2, 2))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	command := TrayItem{Label: "New", Execute: func() { n++ }}
	valid := TrayOptions{Title: "App", Icon: crop, Activate: func() {}, Menu: []TrayItem{command}}
	snapshot, err := valid.snapshot("org.weld.Test")
	if err != nil {
		t.Fatal(err)
	}
	valid.Menu[0] = TrayItem{}
	snapshot.Actions[1]()
	c := snapshot.Config
	if n != 1 || c.Width != 1 || c.Height != 1 || !bytes.Equal(c.ARGB, []byte{85, 6, 9, 12}) || len(c.Items) != 3 || c.Items[0].ID != tray.OpenID || c.Items[1].Label != "New" || c.Items[2].ID != tray.QuitID {
		t.Fatal("incorrect tray snapshot")
	}
	valid.Menu = nil
	if _, err := valid.snapshot(""); err == nil {
		t.Fatal("missing application ID")
	}
	for name, change := range map[string]func(*TrayOptions){
		"missing title":   func(o *TrayOptions) { o.Title = " " },
		"oversize":        func(o *TrayOptions) { o.Title = strings.Repeat("x", 257) },
		"missing icon":    func(o *TrayOptions) { o.Icon = ui.Image{} },
		"no activation":   func(o *TrayOptions) { o.Activate = nil },
		"malformed label": func(o *TrayOptions) { o.Menu = []TrayItem{{Label: "bad\x00", Execute: func() {}}} },
		"no action":       func(o *TrayOptions) { o.Menu = []TrayItem{{Label: "Save"}} },
		"reserved":        func(o *TrayOptions) { o.Menu = []TrayItem{{Label: "Quit", Execute: func() {}}} },
		"duplicate":       func(o *TrayOptions) { o.Menu = []TrayItem{command, command} },
		"separator":       func(o *TrayOptions) { o.Menu = []TrayItem{command, {Separator: true}} },
		"adjacent": func(o *TrayOptions) {
			o.Menu = []TrayItem{command, {Separator: true}, {Separator: true}, {Label: "Z", Execute: func() {}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := valid
			change(&o)
			if _, err := o.snapshot("org.weld.Test"); err == nil {
				t.Fatal("invalid setting accepted")
			}
		})
	}
}
