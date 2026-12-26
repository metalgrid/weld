// Command splitbill demonstrates a live restaurant bill split in a retained UI.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	themeDir := flag.String("theme-dir", "examples/splitbill/theme", "directory with base.css, light.css, and dark.css")
	flag.Parse()

	err := weld.Run(weld.Options{
		Title: "Split the bill", Width: 510, Height: 440,
		Backend: weld.Backend(*backend), Background: ui.Color{R: 23, G: 31, B: 53, A: 255},
		AccessibilityName: "Split the bill",
	}, func(*weld.Window) (ui.Element, error) {
		return newSplitter(*themeDir)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type splitter struct {
	amount, people, rate                 *widget.TextState
	validation, share, remainder, totals *widget.Label
	status                               *widget.Label
	palette                              *widget.Button
	theme                                *widget.FileTheme
	dark                                 bool
}

func newSplitter(themeDir string) (ui.Element, error) {
	s := &splitter{amount: widget.NewTextState(), people: widget.NewTextState(), rate: widget.NewTextState()}
	style := widget.DefaultStyle()
	var themed []ui.Element
	label := func(id ui.ID, text string, classes ...string) *widget.Label {
		l := widget.NewLabel(id, text, style)
		l.SetStyleClasses(classes...)
		themed = append(themed, l)
		return l
	}
	field := func(id ui.ID, caption, name string, state *widget.TextState) ui.Element {
		editor := widget.NewInputBox(id, state, style, func(string) { s.update() })
		editor.SetAccessibleName(name)
		themed = append(themed, editor)
		return ui.NewColumn(id+"-field", label(id+"-label", caption, "field-label"), editor)
	}
	button := func(id ui.ID, caption string, action func()) *widget.Button {
		b := widget.NewButton(id, caption, style, action)
		themed = append(themed, b)
		return b
	}

	s.validation = label("validation", "")
	s.share = label("share", "")
	s.remainder = label("remainder", "")
	s.totals = label("totals", "")
	s.status = label("theme-status", "")
	s.setThemeStatus("Light theme · CSS ready")
	s.palette = button("palette", "Use dark theme", s.switchTheme)

	root := ui.NewColumn("splitbill",
		label("masthead", "TABLE TOTALS  /  BILL SPLITTER", "eyebrow"),
		label("title", "Split the bill"),
		label("intro", "Share a restaurant check, down to the last cent."),
		ui.NewRow("fields",
			field("amount", "Bill amount ($)", "Bill amount in dollars", s.amount),
			field("people", "People", "Number of people", s.people),
			field("tip", "Tip (%)", "Tip percentage", s.rate)),
		s.validation,
		label("share-heading", "PER DINER", "eyebrow"), s.share, s.remainder, s.totals,
		ui.NewRow("actions", button("reset", "Reset", s.reset), s.palette, button("reload", "Reload CSS", s.reloadTheme)),
		s.status,
	)
	var err error
	s.theme, err = widget.LoadFileTheme(
		filepath.Join(themeDir, "base.css"), filepath.Join(themeDir, "light.css"), filepath.Join(themeDir, "dark.css"), themed...,
	)
	if err != nil {
		return nil, err
	}
	s.reset()
	return ui.NewSpaced(root, ui.Edges{Top: 23, Right: 28, Bottom: 23, Left: 28}, ui.Edges{}), nil
}

func (s *splitter) reset() {
	s.amount.SetText("84.50")
	s.people.SetText("3")
	s.rate.SetText("18")
	s.update()
}

func (s *splitter) update() {
	result, err := calculate(s.amount.Text(), s.people.Text(), s.rate.Text())
	if err != nil {
		message := err.Error()
		setLabel(s.validation, message, message)
		setLabel(s.share, "—", "")
		setLabel(s.remainder, "Fix the entry above to see the split.", "")
		setLabel(s.totals, "Total —   /   Tip —", "")
		return
	}
	setLabel(s.validation, "", "")
	share, total, tip := dollars(result.share), dollars(result.total), dollars(result.tip)
	setLabel(s.share, share, "Per diner: "+share)
	setLabel(s.totals, "Total "+total+"   /   Tip "+tip, "Total: "+total+"; Tip: "+tip)
	var remainder string
	switch result.extra {
	case 0:
		remainder = "Everyone pays the same amount."
	case 1:
		remainder = fmt.Sprintf("1 diner pays 1¢ more: %s.", dollars(result.share+1))
	default:
		remainder = fmt.Sprintf("%d diners pay 1¢ more: %s.", result.extra, dollars(result.share+1))
	}
	setLabel(s.remainder, remainder, "Remainder: "+remainder)
}

func setLabel(label *widget.Label, text, name string) {
	label.SetText(text)
	label.SetAccessibleName(name)
}

func dollars(cents int64) string { return fmt.Sprintf("$%d.%02d", cents/100, cents%100) }

func (s *splitter) setThemeStatus(text string) {
	setLabel(s.status, text, "Theme status: "+text)
}

func (s *splitter) switchTheme() {
	if err := s.theme.SetDark(!s.dark); err != nil {
		s.setThemeStatus("Theme switch failed; previous palette kept.")
		fmt.Fprintln(os.Stderr, err)
		return
	}
	s.dark = !s.dark
	if s.dark {
		s.palette.SetText("Use light theme")
		s.setThemeStatus("Dark theme · CSS ready")
	} else {
		s.palette.SetText("Use dark theme")
		s.setThemeStatus("Light theme · CSS ready")
	}
}

func (s *splitter) reloadTheme() {
	if err := s.theme.Reload(); err != nil {
		s.setThemeStatus("CSS reload failed; previous palettes kept.")
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if s.dark {
		s.setThemeStatus("Dark theme · CSS reloaded")
	} else {
		s.setThemeStatus("Light theme · CSS reloaded")
	}
}
