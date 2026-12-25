package widget_test

import (
	"fmt"
	"testing"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func TestFileThemeCollectionScale(t *testing.T) {
	const count = 80
	defaults := widget.DefaultStyle()
	lists := make([]ui.Element, count)
	for i := range lists {
		state := widget.NewListState()
		state.Select(0)
		list := widget.NewList(ui.ID(fmt.Sprintf("list-%d", i)), []string{"Selected", "Other"}, state, defaults, nil)
		list.SetStateMetadata(ui.StateMetadata{Focus: true})
		lists[i] = list
	}

	const hostCSS = `list { color: var(--host-ink); }`
	const lightCSS = `:root { --host-ink: #123; --row-ink: #345; --row-fill: #678; }`
	const darkCSS = `:root { --host-ink: #abc; --row-ink: #bcd; --row-fill: #def; }`
	files := newFileThemeScaleFiles(t)
	files.write(t, hostCSS, lightCSS, darkCSS)
	theme := files.load(t, lists)
	context, constraints := newFileThemeScaleLayout()
	palettes := [...]struct {
		name                     string
		hostInk, rowInk, rowFill ui.Color
	}{
		{"light", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}, ui.Color{R: 0x33, G: 0x44, B: 0x55, A: 255}, ui.Color{R: 0x66, G: 0x77, B: 0x88, A: 255}},
		{"dark", ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}, ui.Color{R: 0xbb, G: 0xcc, B: 0xdd, A: 255}, ui.Color{R: 0xdd, G: 0xee, B: 0xff, A: 255}},
	}
	check := func(stage string, palette int, withPartRule bool) {
		t.Helper()
		p := palettes[palette]
		for i, list := range lists {
			label := fmt.Sprintf("%s %s %s", stage, p.name, list.ID())
			wantHost := defaults
			wantHost.TextColor = p.hostInk
			if got, err := theme.HostStyle(list); err != nil || got != wantHost {
				t.Fatalf("%s: HostStyle = %+v, %v; want %+v", label, got, err, wantHost)
			}
			if _, err := list.Layout(context, constraints); err != nil {
				t.Fatalf("%s: Layout: %v", label, err)
			}
			ink, selectedFill := p.hostInk, defaults.SelectionColor
			styled := withPartRule && i == count-1
			if styled {
				ink, selectedFill = p.rowInk, p.rowFill
			}
			want := []ui.PaintCommand{
				{Type: ui.PaintRect, Color: defaults.BackgroundColor},
				{Type: ui.PaintRect, Color: selectedFill},
				{Type: ui.PaintText, Color: ink, Text: "Selected"},
			}
			if styled {
				want = append(want, ui.PaintCommand{Type: ui.PaintRect, Color: p.rowFill})
			}
			want = append(want, ui.PaintCommand{Type: ui.PaintText, Color: ink, Text: "Other"})
			paint := ui.NewPaintContext(ui.Point{})
			list.Paint(paint)
			got := paint.Commands()
			if len(got) != len(want) {
				t.Fatalf("%s: Paint emitted %d commands; want %d", label, len(got), len(want))
			}
			for j, command := range got {
				if command.Type != want[j].Type || command.Color != want[j].Color || command.Text != want[j].Text {
					t.Fatalf("%s: Paint command %d: type %v color %v text %q; want %v %v %q", label, j,
						command.Type, command.Color, command.Text, want[j].Type, want[j].Color, want[j].Text)
				}
			}
		}
	}

	// Check the active palette before switching to verify that Reload preserves it.
	active := 0
	checkBoth := func(stage string, withPartRule bool) {
		t.Helper()
		check(stage, active, withPartRule)
		active = 1 - active
		if err := theme.SetDark(active == 1); err != nil {
			t.Fatal(err)
		}
		check(stage, active, withPartRule)
	}
	checkBoth("initial", false)

	rowCSS := fmt.Sprintf(`
		list#%s:focus::part(row) { color: var(--row-ink); background-color: var(--row-fill); }
	`, lists[count-1].ID())
	files.write(t, hostCSS+rowCSS, lightCSS, darkCSS)
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}
	checkBoth("added row rule", true)

	files.write(t, hostCSS, lightCSS, darkCSS)
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}
	checkBoth("removed row rule", false)
}
