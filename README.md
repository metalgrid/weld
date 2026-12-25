# Weld

Weld is an experimental desktop UI toolkit for Go. This Linux demo uses an
internal SDL3 backend. There is no stable public runtime yet.

The demo keeps application state outside elements. It creates and registers the
element tree once in `demo.run`, then lays out and paints the retained tree in
`demo.frame` for each frame.

The internal retained window can discover input targets from just a root.
Each discovered node needs a stable, unique, nonempty ID. A custom composite
can implement `ui.InputChildrenProvider` to visit its direct input children
synchronously in fixed order, including hidden children with `visible=false`,
and stop when the callback returns false. The window rejects nil children,
reused IDs, cycles, and excessive nesting. Visibility and disabled state carry
through ancestors; hiding or disabling a target clears its focus and cancels
its active gesture without restoring either when it becomes eligible again.
Composites still own hit testing and pointer forwarding. This is not a public
window runtime or a change to CSS registration.

Future goals include a more general UI toolkit and a broader set of platforms
and rendering backends. Those goals are not implemented by this demo.

## Requirements

- Go 1.27.5 or newer.
- SDL3, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

The `purego-sdl3` binding uses dynamic loading and does not require cgo.
The SDL runtime libraries are still required.

## Run the experimental demo

```sh
go run ./cmd/demo
```

The default window is 1024x720 pixels. Use `-width` and `-height` for other
dimensions; for example, a compact demo can use:

```sh
go run ./cmd/demo -width=640 -height=480
```

Use `-theme=light` or `-theme=dark` to choose the initial theme for visual review.
Use `-screenshot=<path>` to render once and write a PNG directly from the
renderer, then exit. For example:

```sh
SDL_VIDEODRIVER=dummy go run ./cmd/demo -screenshot=/tmp/weld-demo.png
```

In the SDL renderer, fully transparent rectangle fills leave what's underneath
visible, and translucent fills blend with it instead of replacing it. As a
result, Prism's light and dark screenshots no longer show an opaque black strip
where transparent fills covered the background. Opaque fills are unchanged.

The demo has six tabs:

- **Buttons**: Button, RadioGroup, and Checkbox controls.
- **Collections**: scrollable List and collapsible Tree controls.
- **Inputs**: InputBox and PasswordBox controls.
- **Typography**: FontPicker, FontSizePicker, and a live preview.
- **Dropdowns**: Dropdowns with and without search, plus a runtime theme switch.
- **Gallery**: Slider, Switch, ProgressBar, DataTable, and icon usage.

Use the mouse wheel, PageUp, or PageDown to scroll collections.
Use the arrow keys to change tabs and picker selections.
The demo also includes reference-style chrome with a title bar, toolbar, sidebar, and status bar.

Run a headless smoke test with:

```sh
SDL_VIDEODRIVER=dummy go run ./cmd/demo --smoke-test
```

## Packages

- `ui` defines elements, geometry, spacing, grid layout, scroll state, paint commands, input routing, interaction state, and bounded stylesheets.
- `ui/widget` provides buttons, collections, tabs, input boxes, password boxes, typography controls, dropdowns, sliders, switches, progress bars, data tables, reference chrome, and a bounded style resolver.
- `internal/icons` embeds the icon font, license, and named glyph catalog.
- `internal/sdl3` isolates SDL3 window, event, renderer, image, and font calls.

## Reference gallery

The demo includes a title bar, toolbar, sidebar, tab strip, status bar, and gallery content.
`prism-icons` is the internal name for the bundled Font Awesome Free 6.7.2 Solid
font, not a separate font. The font provides toolbar and window-control glyphs. Its
[license and attribution](internal/icons/LICENSE.txt) are retained.
Slider, Switch, ProgressBar, and DataTable controls are included in the widget set.

## Bounded CSS

Pass a parsed stylesheet through `ui.LayoutContext.StyleSheet`.
The resolver supports ID, class, type, and interaction-state selectors.
It supports only the existing `widget.Style` properties.
Full browser CSS is not supported.

```go
sheet, err := ui.ParseStyleSheet(`button { padding: 10; }`)
if err != nil {
	// Handle the error.
}
context := &ui.LayoutContext{StyleSheet: sheet}
```

In Weld's typed CSS compiler, `indicator-size` follows the same length rules as
`gap`: a single finite, nonnegative number, either unitless (pixels) or with a
`px` suffix. The compiler validates the value after resolving `var()`.
The canonical length slot is `indicator-size`; an explicit zero is distinct
from an absent declaration. Changing, adding, or removing the compiled value
invalidates measurement, paint, and semantic bounds.

## File themes for widgets

Call `widget.LoadFileTheme(base, light, dark, elements...)` with three trusted
local CSS file paths and the widget instances to attach. It starts in light
mode. Call `theme.SetDark(true)` to switch to the already compiled dark palette,
or `theme.Reload()` to reread all three files and keep the active mode. A failed
load leaves previous attachments intact; a failed reload keeps both palettes,
even if only the inactive one is invalid. Call these methods on the UI thread
between frames and run ordinary `Layout` again after a successful change.

Registration snapshots widget IDs (which must be nonempty and unique), classes,
and style defaults. It does not discover children or track subsequent class or
fallback changes (including `Label.SetFont`). A new load replaces attachments
only on the widgets it lists; there is no detach operation. A file theme can
attach up to 4,096 widgets. Widgets matched by the same selectors can share
compiled CSS, but each widget's own defaults still apply and are validated for
both palettes.

The 4,096-widget limit is a ceiling, not a guarantee. CSS that distinguishes
many IDs, states, or named parts can exhaust the 1,023 compiled entries
available after reserving one for `:root`. Optional parts are shared by all
items in the widget, so the number of rows, cells, tabs, or options does not
affect the budget. An optional part counts toward the name and registry budgets
only if an applicable rule with declarations targets it in either palette. Switch
parts still count toward the name and dense-registry limits even when unused.
The sparse planner also bounds selector count (16,384 across the three
files) and matching work. Registration allows at most 64 classes per widget,
4 KiB of type, ID, class and part names per subject, and 4 MiB of those names
across the theme. Each CSS file is limited to 256 KiB; the CSS compiler also
enforces parsing and cascade work limits. When only a sparse planning limit
is exceeded, a dense retry is possible if all host/state/part entries fit the
same registry budget.

All supported widgets use `margin` and uniform effective `padding` (including
side longhands). The table lists the other CSS fields each control uses; lengths
are pixels. `text-color` aliases `color`, and `item-gap` aliases `gap`.

| Widget (type selector) | Other fields used |
| --- | --- |
| Button (`button`), DataTable (`data-table`) | `color`, `font-size`, `background-color`, `border-radius`; DataTable also uses `indicator-size` for minimum column width. |
| Label (`label`) | `color`, `font-size` |
| InputBox (`input`), PasswordBox (`password`) | `color`, `font-size`, `background-color`, `border-radius`, `selection-color` (outer well and IME selection where applicable) |
| Checkbox (`checkbox`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius` |
| Standalone Radio (`radio`) | `color`, `font-size`, `indicator-size`, `gap`, `selection-color` |
| RadioGroup (`radio-group`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius` |
| Switch (`switch`) | `color`, `font-size`, `indicator-size`, `gap`; only `background-color` on `::part(track)` and `::part(thumb)` changes their fills. |
| Slider (`slider`), ProgressBar (`progress-bar`) | `indicator-size`, `background-color`, `selection-color`, `border-radius` |
| List (`list`), Tree (`tree`), Tabs (`tabs`) | `color`, `font-size`, `background-color`, `selection-color`, `border-radius`; Tabs styles its chrome, not the panel. |
| Dropdown (`dropdown`) | `color`, `font-size`, `gap`, `background-color`, `selection-color`, `border-radius` |
| FontPicker (`font-picker`), FontSizePicker (`font-size-picker`) | `color`, `font-size`, `background-color`, `border-radius`; styling the display does not change option values. |

Use type, `#id`, `.class`, `:hover`, `:focus`, `:active`, and `:disabled`
selectors. Checkbox, Radio, and Switch also support `:checked` in combination
with these states. There are no selectors for individual rows, cells, tabs, or
options, child or descendant selectors, or automatic reflow. Custom properties can be defined at `:root` and
used with `var()`. Fields the compiler accepts but the widget does not consume
have no effect. For widgets that paint these effects, CSS supports
[gradients and shadows](docs/css-effects.md) on the host. CSS does not set font
paths or images; those still come from constructor styles. Layout can still
fail, for example if text measurement makes a Switch track too tall.

List and Tree expose `::part(row)`, Tabs exposes `::part(tab)`, and DataTable
exposes `::part(header)` for column headings and `::part(cell)` for body cells.
Dropdown and RadioGroup expose `::part(option)` for menu rows and radio options,
respectively. Searchable Dropdowns also expose `::part(search)`.
For example, `list#results:focus::part(row) { color: #123; }` changes the
text of every visible row when the List has focus. Put interaction states on
the host, before `::part(...)`. Parts share the host's hover, focus, active,
and disabled states; there is no per-item state or `:selected` selector.

These parts use only `color` for text and `background-color` for fill. An
omitted property leaves existing paint unchanged, including selection fills.
A declared fill applies to selected and unselected items alike and replaces
any gradient or image on the item fill. `background-color: transparent`
reveals the host background rather than restoring the usual selection fill.
It does not remove an existing shadow. Tree disclosure marks, radio marks,
and Tabs panel styles are unchanged. Table fills cover existing cells,
including empty ones, but not missing cells in ragged rows. Dropdown option
colors do not affect the header. Search colors affect the editor text and
inner fill, not its outer well, caret, IME underline, or IME selection.
Focusing the nested search field keeps editing active without matching
`dropdown:focus` unless the dropdown host itself has focus. Part colors are
committed by successful ordinary layout and cleared by successful
`LayoutResolved`. They do not change geometry, hit testing, or text clipping.

Slider exposes `::part(track)`, `::part(range)`, and `::part(thumb)`.
ProgressBar exposes `::part(track)` and `::part(range)`. Use `range` for the
filled portion; `fill` is reserved for presentation effects. For example,
`slider:focus::part(thumb) { background-color: #abc; }` changes the thumb fill
when the slider has focus. These parts consume only `background-color`.
Omitting it keeps the existing fill, including any gradient or image.
Declaring it replaces that part's fill; `transparent` skips the fill without
removing its shadow. ProgressBar's track uses the existing full background
rectangle, and its range stays inside the padding. These colors follow the
same layout and state rules as the other parts and don't change slider input
or the widths painted at the minimum and maximum values.

Attached widgets bypass `LayoutContext.StyleSheet` and `SetInlineStyle` during
ordinary layout. A Dropdown's owned search field uses the dropdown's resolved
style without its margin. The field is not registered separately with the file
theme and does not match `input` selectors; router registration is unchanged.
A RadioGroup's owned options use the group's resolved style without its margin.
They are not separate selector targets and do not match `radio` or `:checked`;
the selected option still uses the group's `selection-color` for its mark.
Tabs lays out its selected panel normally: it can use its own legacy
style declarations or have a file theme attached explicitly.
`LayoutResolved`, where available, bypasses the file theme for that call.
Use `theme.HostStyle(element)` on the UI thread to read an attached widget's
current compiled host style without layout. It returns an owned snapshot, so
you can read a CSS color or override its font before calling `LayoutResolved`.
It uses live selector state and excludes named parts such as the Switch thumb.
Other containers and custom elements are not attachable. For runnable
examples using only public packages:

```sh
go test ./ui/widget -run '^Example(LoadFileTheme|FileTheme_HostStyle)$' -v
```

## Prism themes

Use `widget.PrismLight` or `widget.PrismDark` with `widget.ThemeState`.
Call `ThemeState.SetTheme` to replace the active theme at runtime.
Call `ThemeState.LayoutContext` for each layout so reused elements receive the new stylesheet.

The themes support rounded corners, two-stop linear gradients, and outward soft shadows.
Full browser CSS and other renderer effects are not supported.

The default font is embedded Go Regular.
Set `widget.Style.FontPath` to use a custom TrueType font.
Set `widget.Style.Background` to use a nine-slice background image.

## Verify

```sh
go test ./...
go vet ./...
go build ./cmd/demo
```

The tests use Ginkgo and Gomega.
The SDL tests use the dummy video driver.
