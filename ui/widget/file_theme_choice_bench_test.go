package widget_test

import (
	"testing"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func BenchmarkFileThemeChoiceLayout(b *testing.B) {
	const plain = `
		checkbox, radio { padding: 2px; gap: 4px; }
		checkbox:focus:checked, radio:focus:checked { indicator-size: 20px; color: #123; }
	`
	const decorations = `
		checkbox, radio { width: 22px; height: 18px; min-height: 28px; border-width: 1px; border-color: #123; }
		checkbox:checked::part(mark) { font-size: 10px; background-color: #fff; }
		radio:checked::part(mark) { indicator-size: 8px; background-color: #fff; }
	`
	for _, fixture := range []struct {
		name, rules string
		want        ui.Size
	}{
		{"plain", plain, ui.Size{Width: 44, Height: 24}},
		{"decorated", plain + decorations, ui.Size{Width: 46, Height: 28}},
	} {
		b.Run(fixture.name, func(b *testing.B) {
			files := newFileThemeScaleFiles(b)
			files.write(b, fixture.rules, "", "")
			context, constraints := newFileThemeScaleLayout()
			checked := widget.NewCheckboxState()
			checked.SetChecked(true)
			group := widget.NewRadioGroupState()
			group.Select("radio")
			checkbox := widget.NewCheckbox("checkbox", "On", checked, widget.DefaultStyle(), nil)
			radio := widget.NewRadio("radio", group, "On", widget.DefaultStyle(), nil)
			focus := ui.StateMetadata{Focus: true}
			checkbox.SetStateMetadata(focus)
			radio.SetStateMetadata(focus)
			files.load(b, []ui.Element{checkbox, radio})

			for _, choice := range []ui.Element{checkbox, radio} {
				b.Run(string(choice.ID()), func(b *testing.B) {
					// Check the fixture and warm any paint storage before timing steady layout.
					if got, err := choice.Layout(context, constraints); err != nil || got != fixture.want {
						b.Fatalf("Layout() = %+v, %v; want %+v", got, err, fixture.want)
					}
					b.ReportAllocs()
					for b.Loop() {
						if _, err := choice.Layout(context, constraints); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}
