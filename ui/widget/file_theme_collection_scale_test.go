package widget_test

import (
	"fmt"
	"strings"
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

func TestFileThemeCollectionSelectionPart(t *testing.T) {
	state := widget.NewListState()
	state.Select(0)
	list := widget.NewList("list", []string{"First", "Other"}, state, widget.DefaultStyle(), nil)
	files := newFileThemeScaleFiles(t)
	const base = `list { gradient: linear-gradient(to right, #f70, #f90); }
		list::part(row) { color: #234; background-color: #456; }
		list::part(selection) { color: #abc; }
		list:disabled::part(selection) { color: transparent; background-color: transparent; }`
	const dark = `list::part(selection) { background-color: #567; }`
	files.write(t, base, "", dark)
	theme := files.load(t, []ui.Element{list})
	layout, constraints := newFileThemeScaleLayout()
	frame := func() []ui.PaintCommand {
		t.Helper()
		if _, err := list.Layout(layout, constraints); err != nil {
			t.Fatal(err)
		}
		paint := ui.NewPaintContext(ui.Point{})
		list.Paint(paint)
		return paint.Commands()
	}
	check := func(label string, selectedFill, selectedInk ui.Color, showFill bool) {
		t.Helper()
		got := frame()
		want := []ui.PaintCommand{{Type: ui.PaintGradient}}
		for i, item := range []string{"First", "Other"} {
			fill, ink := collectionColor(0x445566), collectionColor(0x223344)
			if i == state.Selected() {
				fill, ink = selectedFill, selectedInk
			}
			if i != state.Selected() || showFill {
				want = append(want, ui.PaintCommand{Type: ui.PaintRect, Color: fill})
			}
			want = append(want, ui.PaintCommand{Type: ui.PaintText, Text: item, Color: ink})
		}
		if len(got) != len(want) {
			t.Fatalf("%s: Paint emitted %d commands, want %d: %+v", label, len(got), len(want), got)
		}
		for i, command := range want {
			if got[i].Type != command.Type || (i > 0 && (got[i].Text != command.Text || got[i].Color != command.Color)) {
				t.Fatalf("%s: command %d = %+v, want type %v color %v text %q", label, i, got[i], command.Type, command.Color, command.Text)
			}
		}
	}
	check("light inherits row fill", collectionColor(0x445566), collectionColor(0xaabbcc), true)
	if err := theme.SetDark(true); err != nil {
		t.Fatal(err)
	}
	check("dark overrides fill", collectionColor(0x556677), collectionColor(0xaabbcc), true)
	list.SetStateMetadata(ui.StateMetadata{Disabled: true})
	check("transparent disabled selection suppresses row fill", ui.Color{}, ui.Color{}, false)
	list.SetStateMetadata(ui.StateMetadata{})
	state.Select(1)
	files.write(t, base, `list::part(selection) { color: invalid; }`, `list::part(selection) { background-color: #765; }`)
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "light") {
		t.Fatalf("Reload() = %v; want an inactive light palette error", err)
	}
	check("rejected reload keeps the dark palette and current selection", collectionColor(0x556677), collectionColor(0xaabbcc), true)
	files.write(t, base, "", `list::part(selection) { background-color: #765; }`)
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}
	if state.Selected() != 1 {
		t.Fatalf("Reload changed the selection to %d", state.Selected())
	}
	check("successful reload keeps dark active", collectionColor(0x776655), collectionColor(0xaabbcc), true)
	files.write(t, `list::part(row) { color: #234; background-color: #456; } list { gradient: linear-gradient(to right, #f70, #f90); }`, "", "")
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}
	check("removing selection rules restores the old row paint", collectionColor(0x445566), collectionColor(0x223344), true)
}

func TestFileThemeCollectionLongHostIdentity(t *testing.T) {
	list := widget.NewList(ui.ID(strings.Repeat("x", 4092)), []string{"Item"}, widget.NewListState(), widget.DefaultStyle(), nil)
	files := newFileThemeScaleFiles(t)
	files.write(t, `list { color: #123; }`, "", "")
	theme := files.load(t, []ui.Element{list})

	// The same part name in nonmatching or empty rules must not charge the budget.
	files.write(t, `list { color: #123; } tree::part(row), list:checked::part(row) { color: #456; } list::part(row) {}`, "", "")
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}

	// Focus is currently off, but a rule targeting a reachable state must count.
	for _, part := range []string{"row", "selection"} {
		files.write(t, `list { color: #456; }`, "", `list:focus::part(`+part+`) { color: #789; }`)
		if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "part name size limit") {
			t.Fatalf("Reload() targeting %s = %v; want a part name size limit error", part, err)
		}
	}
	if got, err := theme.HostStyle(list); err != nil || got.TextColor != (ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
		t.Fatalf("HostStyle() after rejected reload = %+v, %v; want original light color", got, err)
	}
}

func TestFileThemeCollectionAggregateHostBudget(t *testing.T) {
	const count = 2048
	lists := make([]ui.Element, count)
	prefix := strings.Repeat("x", 2040)
	for i := range lists {
		// Each identity uses exactly 2048 bytes including the type name.
		id := ui.ID(fmt.Sprintf("%s%04d", prefix, i))
		lists[i] = widget.NewList(id, nil, widget.NewListState(), widget.DefaultStyle(), nil)
	}
	files := newFileThemeScaleFiles(t)
	files.write(t, `list { font-size: 24px; }`, "", "")
	theme := files.load(t, lists)
	files.write(t, `list { font-size: 28px; } list::part(row) { color: #123; }`, "", "")
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "aggregate host name size limit") {
		t.Fatalf("Reload() = %v; want an aggregate name size limit error", err)
	}
	if got, err := theme.HostStyle(lists[count-1]); err != nil || got.FontSize != 24 {
		t.Fatalf("HostStyle() after rejected reload = %+v, %v; want original font size", got, err)
	}
}

func TestFileThemeCollectionDenseFallback(t *testing.T) {
	// The empty rules exceed the sparse selector limit without using dense
	// matching work. An empty row rule must not activate any parts either.
	overflow := strings.Repeat(strings.Repeat("x,", 63)+"x{}\n", 257)
	const count = 32
	lists := make([]ui.Element, count)
	for i := range lists {
		lists[i] = widget.NewList(ui.ID(fmt.Sprintf("list-%d", i)), []string{"Item"}, widget.NewListState(), widget.DefaultStyle(), nil)
	}
	base := overflow + `list { color: #123; } list::part(row) {}`
	files := newFileThemeScaleFiles(t)
	files.write(t, base, "", `list { color: #456; }`)
	theme := files.load(t, lists)

	// One matching part fits. A bare part selector with trivia has the same
	// matching semantics here as it does on the sparse path.
	files.write(t, base, "", `list { color: #456; } #list-31:focus::part(/* name */ row) { color: #789; }`)
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}
	if err := theme.SetDark(true); err != nil {
		t.Fatal(err)
	}
	last := lists[count-1].(*widget.List)
	last.SetStateMetadata(ui.StateMetadata{Focus: true})
	context, constraints := newFileThemeScaleLayout()
	checkInk := func(want ui.Color) {
		t.Helper()
		if _, err := last.Layout(context, constraints); err != nil {
			t.Fatal(err)
		}
		paint := ui.NewPaintContext(ui.Point{})
		last.Paint(paint)
		for _, command := range paint.Commands() {
			if command.Type == ui.PaintText && command.Text == "Item" && command.Color == want {
				return
			}
		}
		t.Fatalf("Paint() = %+v; want a row with text color %v", paint.Commands(), want)
	}
	darkInk := ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}
	checkInk(darkInk)

	// With every row targeted, 32 hosts * 16 states * 2 targets plus root
	// exceeds the dense registry limit. Do not lose either working palette.
	files.write(t, overflow+`list { color: #abc; }`, `::part(row) { color: #def; }`, `list { color: #abc; }`)
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "sparse selector count limit") ||
		!strings.Contains(err.Error(), "dense fallback: presentation: registry subject limit") {
		t.Fatalf("Reload() = %v; want sparse selector and dense subject limit errors", err)
	}
	checkInk(darkInk)
	if err := theme.SetDark(false); err != nil {
		t.Fatal(err)
	}
	checkInk(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255})
}
