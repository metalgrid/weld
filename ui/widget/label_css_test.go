package widget_test

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func TestLabelExplicitCSSAlignment(t *testing.T) {
	for _, tc := range []struct {
		justify string
		x       float32
	}{
		// Frozen Prism text placements for a singleton in this absolute cell.
		// The expected run, rect and clip do not call production fit or paint helpers.
		{"start", 7}, {"center", 8}, {"end", 9},
		{"space-between", 7}, {"space-around", 8}, {"space-evenly", 8},
	} {
		t.Run(tc.justify, func(t *testing.T) {
			label := widget.NewLabel("caption", "猫🙂abcdef", widget.DefaultStyle())
			files := newFileThemeScaleFiles(t)
			files.write(t, fmt.Sprintf(`label {
				justify-content: %s; width: 42px; height: 26px;
				padding: 2px 6px 4px 4px; margin: 1px 5px 3px 2px;
				font-size: 13px; color: #123;
			}`, tc.justify), "", "")
			theme := files.load(t, []ui.Element{label})
			if projected, err := theme.HostStyle(label); err != nil || projected.Padding != widget.DefaultStyle().Padding {
				t.Fatalf("HostStyle() = %+v, %v; want constructor scalar padding", projected, err)
			}
			probes := make(map[string]int)
			layout := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
				if font != "" || size != 13 {
					t.Fatalf("measured font %q at %g, want default at 13", font, size)
				}
				probes[text]++
				return labelMetrics(text, font, size)
			}}
			if got, err := label.Layout(layout, ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}); err != nil || got != (ui.Size{Width: 49, Height: 30}) {
				t.Fatalf("Layout() = %+v, %v; want preferred box plus margins", got, err)
			}
			if probes["猫🙂abcdef"] != 1 || probes["猫🙂abc…"] != 1 {
				t.Fatalf("full and drawn run must each be measured once: %v", probes)
			}
			for text, count := range probes {
				if count != 1 || !utf8.ValidString(text) {
					t.Fatalf("invalid or duplicate measurement: %q measured %d times", text, count)
				}
			}
			paint := ui.NewPaintContext(ui.Point{X: .625, Y: .75})
			label.Paint(paint)
			want := []ui.PaintCommand{{
				Type: ui.PaintText, Text: "猫🙂abc…", FontSize: 13,
				Color: ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255},
				Rect:  ui.Rect{X: tc.x, Y: 9, Width: 30, Height: 9},
				Clip:  new(ui.Rect{X: 6.625, Y: 3.75, Width: 32, Height: 20}),
			}}
			if got := paint.Commands(); !reflect.DeepEqual(got, want) {
				t.Fatalf("Paint() = %+v; want %+v", got, want)
			}
		})
	}
}

func TestLabelCSSWidthBudget(t *testing.T) {
	for _, tc := range []struct {
		name, text, font, wantText string
		width                      float32
	}{
		{name: "trimmed run reuses an earlier probe", text: "ab cxxxx", width: 20, wantText: "ab…"},
		{name: "only ellipsis fits", text: "猫🙂ab", width: 7, wantText: "…"},
		{name: "ellipsis does not fit", text: "猫🙂ab", width: 4.5},
		{name: "icon fits", text: string(icons.IconMinus), font: icons.FontIdentifier, width: 7, wantText: string(icons.IconMinus)},
		{name: "icon is not replaced by ellipsis", text: string(icons.IconMinus), font: icons.FontIdentifier, width: 4.5},
		{name: "empty", width: 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := widget.DefaultStyle()
			style.FontPath = tc.font
			label := widget.NewLabel("caption", tc.text, style)
			files := newFileThemeScaleFiles(t)
			files.write(t, `label { justify-content: flex-end; width: 100px; height: auto; padding: 1px 2px; }`, "", "")
			files.load(t, []ui.Element{label})

			constraints := ui.Constraints{Min: ui.Size{Height: 16}, Max: ui.Size{Width: tc.width + 4, Height: 20}}
			probes := make(map[string]bool)
			layout := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
				if tc.font != "" && (font != tc.font || text != tc.text) {
					t.Fatalf("icon was substituted: %q, %q", text, font)
				}
				if probes[text] {
					t.Fatalf("duplicate measurement of %q", text)
				}
				probes[text] = true
				return labelMetrics(text, font, size)
			}}
			if got, err := label.Layout(layout, constraints); err != nil || got != (ui.Size{Width: tc.width + 4, Height: 16}) {
				t.Fatalf("Layout() = %+v, %v; want parent-bounded preferences", got, err)
			}
			paint := ui.NewPaintContext(ui.Point{X: .25, Y: .25})
			paint.SetClip(ui.Rect{X: 2.5, Y: 2.5, Width: 4.5, Height: 10.25})
			label.Paint(paint)
			var want []ui.PaintCommand
			if tc.wantText != "" {
				x, width := float32(4), float32(5)
				if tc.wantText == "ab…" {
					x, width = 7, 15
				}
				want = []ui.PaintCommand{{
					Type: ui.PaintText, Text: tc.wantText, FontPath: tc.font, FontSize: 16, Color: style.TextColor,
					Rect: ui.Rect{X: x, Y: 4, Width: width, Height: 9},
					Clip: new(ui.Rect{X: 2.75, Y: 2.75, Width: 4.5, Height: 10.25}),
				}}
			}
			if got := paint.Commands(); !reflect.DeepEqual(got, want) {
				t.Fatalf("Paint() = %+v; want %+v", got, want)
			}
		})
	}
}

func TestLabelCSSNaturalWidthWithFractionalInsets(t *testing.T) {
	const defaultPadding = float32(1.7)
	const glyphPadding = float32(3.4)
	for _, tc := range []struct {
		name, text, font, width, height      string
		padding, margin, maxWidth, maxHeight float32
		measuredWidth                        float32
		want                                 string
	}{
		{name: "custom glyph at natural width", text: string(icons.IconMinus), font: icons.FontIdentifier, padding: glyphPadding, want: string(icons.IconMinus)},
		{name: "default text at auto width with margin", text: "A", width: "auto", margin: 2.1, want: "A"},
		{name: "one float below natural width omits custom glyph", text: string(icons.IconMinus), font: icons.FontIdentifier, padding: glyphPadding, maxWidth: math.Nextafter32(5+glyphPadding, 0)},
		{name: "one float below natural width shortens text with margin", text: "A", width: "auto", margin: 2.1, maxWidth: math.Nextafter32(float32(5+defaultPadding)+2.1, 0), want: "…"},
		{name: "explicit narrower width", text: "A", width: "6.5px", want: "…"},
		{name: "explicit zero width", text: "A", width: "0px"},
		{name: "explicit zero height", text: "A", height: "0px"},
		{name: "vertical padding consumes parent limit", text: "A", maxHeight: .75},
		{name: "positive vertical clip still draws full width", text: "A", maxHeight: 3, want: "A"},
		{name: "infinite natural width can still truncate to a finite parent", text: "A", measuredWidth: float32(math.Inf(1)), maxWidth: 6, want: "…"},
		{name: "infinite natural width cannot produce a clip", text: "A", measuredWidth: float32(math.Inf(1))},
		{name: "NaN parent width cannot produce a clip", text: "A", maxWidth: float32(math.NaN())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := widget.DefaultStyle()
			style.FontPath = tc.font
			label := widget.NewLabel("caption", tc.text, style)
			padding := tc.padding
			if padding == 0 {
				padding = defaultPadding
			}
			source := fmt.Sprintf(`label { justify-content: center; padding: .25px %gpx .5px 0; margin-right: %gpx;`, padding, tc.margin)
			if tc.width != "" {
				source += " width: " + tc.width + ";"
			}
			if tc.height != "" {
				source += " height: " + tc.height + ";"
			}
			files := newFileThemeScaleFiles(t)
			files.write(t, source+" }", "", "")
			files.load(t, []ui.Element{label})

			constraints := ui.Constraints{Max: ui.Size{Width: float32(math.Inf(1)), Height: float32(math.Inf(1))}}
			if tc.maxWidth != 0 {
				constraints.Max.Width = tc.maxWidth
			}
			if tc.maxHeight > 0 {
				constraints.Max.Height = tc.maxHeight
			}
			var fullCalls int
			layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
				if text == tc.text {
					fullCalls++
					if tc.measuredWidth != 0 {
						return ui.Size{Width: tc.measuredWidth, Height: 9}, nil
					}
				}
				if text == "…" {
					return ui.Size{Width: 2, Height: 9}, nil
				}
				return labelMetrics(text, "", 0)
			}}
			size, err := label.Layout(layout, constraints)
			if err != nil {
				t.Fatal(err)
			}
			if fullCalls != 1 || size.Width > constraints.Max.Width || size.Height > constraints.Max.Height {
				t.Fatalf("Layout() = %+v after %d full probes; constraints %+v", size, fullCalls, constraints)
			}
			paint := ui.NewPaintContext(ui.Point{})
			label.Paint(paint)
			commands := paint.Commands()
			if tc.want == "" {
				if len(commands) != 0 {
					t.Fatalf("Paint() = %+v; want no run", commands)
				}
				return
			}
			wantClip := ui.Rect{Y: .25, Width: size.Width - tc.margin - padding, Height: size.Height - .75}
			if len(commands) != 1 || commands[0].Text != tc.want || commands[0].Clip == nil || *commands[0].Clip != wantClip {
				t.Fatalf("Paint() = %+v; want %q with unchanged clip %+v", commands, tc.want, wantClip)
			}
		})
	}
}

func TestLabelCSSLayoutSnapshotsTextBeforeMeasuring(t *testing.T) {
	const original, replacement = "abcdef", "WXYZ"
	for _, tc := range []struct {
		name, declarations, firstText, nextText string
		firstProbes                             []string
	}{
		{
			name: "natural box", declarations: "justify-content: start;",
			firstText: original, nextText: replacement, firstProbes: []string{original},
		},
		{
			name: "constrained box", declarations: "justify-content: start; width: 12px;",
			firstText: "a…", nextText: "W…", firstProbes: []string{original, "abc…", "a…", "ab…"},
		},
		{
			name: "unaligned box still paints live text", declarations: "width: 12px;",
			firstText: replacement, nextText: replacement, firstProbes: []string{original},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			label := widget.NewLabel("caption", original, widget.DefaultStyle())
			files := newFileThemeScaleFiles(t)
			files.write(t, "label { padding: 0; "+tc.declarations+" }", "", "")
			files.load(t, []ui.Element{label})

			var probes []string
			layout := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
				if len(probes) == 0 {
					label.SetText(replacement)
				}
				probes = append(probes, text)
				return labelMetrics(text, font, size)
			}}
			constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
			layoutAndCheck := func(want string) {
				t.Helper()
				if _, err := label.Layout(layout, constraints); err != nil {
					t.Fatal(err)
				}
				paint := ui.NewPaintContext(ui.Point{})
				label.Paint(paint)
				if got := paint.Commands(); len(got) != 1 || got[0].Text != want {
					t.Errorf("Paint() = %+v after probing %q; want %q", got, probes, want)
				}
			}
			layoutAndCheck(tc.firstText)
			if !reflect.DeepEqual(probes, tc.firstProbes) {
				t.Errorf("first layout probed %q; want %q", probes, tc.firstProbes)
			}
			next := len(probes)
			layoutAndCheck(tc.nextText)
			if len(probes) == next || probes[next] != replacement {
				t.Errorf("next layout did not measure the pending text: %q", probes[next:])
			}
		})
	}
}

func TestLabelCSSLayoutRollbackAndReload(t *testing.T) {
	const aligned = `label { justify-content: center; width: 20px; height: 24px; padding: 1px; color: #123; font-size: 15px; }`
	label := widget.NewLabel("caption", "old", widget.DefaultStyle())
	files := newFileThemeScaleFiles(t)
	files.write(t, aligned, "", "")
	theme := files.load(t, []ui.Element{label})
	layout := &ui.LayoutContext{Measure: labelMetrics}
	constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
	paint := func() ui.PaintCommand {
		t.Helper()
		ctx := ui.NewPaintContext(ui.Point{})
		label.Paint(ctx)
		if len(ctx.Commands()) != 1 {
			t.Fatalf("expected one text command: %+v", ctx.Commands())
		}
		return ctx.Commands()[0]
	}
	if _, err := label.Layout(layout, constraints); err != nil {
		t.Fatal(err)
	}
	previous := paint()
	label.SetText("new longer text")
	label.SetFont("later.ttf", 23)
	if got := paint(); !reflect.DeepEqual(got, previous) {
		t.Fatalf("setters changed a fitted command before layout: %+v", got)
	}

	// A failed publication leaves both the previous binding and paint intact.
	files.write(t, `label { padding-left: 1px; }`, "", "")
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "nonuniform effective padding") {
		t.Fatalf("Reload() = %v; want unaligned unequal padding rejection", err)
	}
	cause := errors.New("measurement failed")
	failed := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
		if font != "" || size != 15 {
			t.Fatalf("failed reload or SetFont modified frozen CSS defaults: %q, %g", font, size)
		}
		if text != "new longer text" {
			return ui.Size{}, cause
		}
		return labelMetrics(text, font, size)
	}}
	if _, err := label.Layout(failed, constraints); !errors.Is(err, cause) || !strings.Contains(err.Error(), `fit label "caption"`) {
		t.Fatalf("Layout() = %v; want wrapped fit error", err)
	}
	if got := paint(); !reflect.DeepEqual(got, previous) {
		t.Fatalf("failed fit changed committed paint: %+v", got)
	}

	resolved := widget.DefaultStyle()
	resolved.FontPath, resolved.FontSize = "resolved.ttf", 20
	fullFailure := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) { return ui.Size{}, cause }}
	if _, err := label.LayoutResolved(fullFailure, constraints, resolved); !errors.Is(err, cause) || !strings.Contains(err.Error(), `measure label "caption"`) {
		t.Fatalf("LayoutResolved() = %v; want wrapped measurement error", err)
	}
	if got := paint(); !reflect.DeepEqual(got, previous) {
		t.Fatalf("failed resolved layout changed committed paint: %+v", got)
	}
	if _, err := label.LayoutResolved(layout, constraints, resolved); err != nil {
		t.Fatal(err)
	}
	if got := paint(); got.Text != "new longer text" || got.FontPath != "resolved.ttf" || got.Clip != nil {
		t.Fatalf("successful resolved layout did not bypass fitting: %+v", got)
	}
	if _, err := label.Layout(layout, constraints); err != nil {
		t.Fatal(err)
	}
	if got := paint(); got.Text != "ne…" || got.FontPath != "" || got.Clip == nil {
		t.Fatalf("ordinary layout did not use the retained attachment: %+v", got)
	}

	files.write(t, `label { width: 20px; height: 24px; padding: 1px; color: #456; }`, "", "")
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}
	if got, err := label.Layout(layout, constraints); err != nil || got != (ui.Size{Width: 77, Height: 11}) {
		t.Fatalf("unaligned Layout() = %+v, %v; want legacy natural box", got, err)
	}
	if got := paint(); got.Text != "new longer text" || got.FontPath != "" || got.Clip != nil {
		t.Fatalf("successful reload did not restore plain paint: %+v", got)
	}
	label.SetText("live")
	label.SetFont("live.ttf", 26)
	if got := paint(); got.Text != "live" || got.FontPath != "live.ttf" || got.FontSize != 26 {
		t.Fatalf("unaligned setters no longer update paint immediately: %+v", got)
	}
}

func labelMetrics(text, _ string, _ float32) (ui.Size, error) {
	return ui.Size{Width: 5 * float32(utf8.RuneCountInString(text)), Height: 9}, nil
}
