package widget_test

import (
	"fmt"
	"testing/fstest"

	"github.com/metalgrid/weld/ui/widget"
)

func ExampleNewCheckbox() {
	prefs := widget.NewCheckboxState()
	style := widget.DefaultStyle()
	settings := widget.NewCheckbox("settings-notifications", "Notifications", prefs, style, nil)
	quickToggle := widget.NewCheckbox("quick-notifications", "Notifications", prefs, style, nil)

	// A programmatic change is visible to both controls without simulating input.
	fmt.Println(settings.Accessibility().Checked, quickToggle.Accessibility().Checked)
	prefs.SetChecked(true)
	fmt.Println(settings.Accessibility().Checked, quickToggle.Accessibility().Checked)

	// Output:
	// false false
	// true true
}

func ExampleTextState_SetSelection() {
	var state widget.TextState
	const accent = "e\u0301" // One grapheme, three UTF-8 bytes.
	state.SetText(accent + "!")

	// Place the caret before the grapheme, leaving the anchor after it.
	if err := state.SetSelection(len(accent), 0); err != nil {
		panic(err)
	}
	fmt.Println(state.Selection())

	// Offset 1 is between the base letter and its combining mark.
	fmt.Println(state.SetSelection(1, 0) != nil)
	fmt.Println(state.Selection())

	// Output:
	// 3 0
	// true
	// 3 0
}

func ExampleThemeOptions_LoadThemeFS() {
	assets := fstest.MapFS{
		"base.css": {Data: []byte(`
			panel#overview::part(badge) { color: #777; }
			panel#overview:hover::part(badge) { color: var(--accent); }
		`)},
		"light.css": {Data: []byte(`:root { --accent: #246; }`)},
		"dark.css":  {Data: []byte(`:root { --accent: #ace; }`)},
	}
	options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
		{Key: "stats", Type: "panel", ID: "overview", Parts: []string{"badge"}, States: widget.StyleHover},
	}}
	theme, err := options.LoadThemeFS(assets, "base.css", "light.css", "dark.css")
	if err != nil {
		panic(err)
	}

	// Custom drawing supplies its own state and reads a named part's properties.
	frame := theme.Styles()
	for _, state := range []widget.StyleState{0, widget.StyleHover} {
		badge, ok := frame.Part("stats", "badge", state)
		if !ok {
			panic("badge style not registered")
		}
		ink, ok := badge.Foreground()
		if !ok {
			panic("badge has no color declaration")
		}
		fmt.Printf("#%02x%02x%02x\n", ink.R, ink.G, ink.B)
	}

	// Output:
	// #777777
	// #224466
}
