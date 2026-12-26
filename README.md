# Weld

Weld is an experimental desktop UI toolkit for Go. The root package runs one
retained element tree in an SDL3 window. The existing Demo and Prism galleries
are separate applications with their own runtime and defaults.

- [SplitBill sample](examples/splitbill/README.md): a one-window app with editable
  CSS and AT-SPI support.
- [Private Linux packaging](docs/linux-packaging.md): build and smoke-test the
  relocatable bundle.
- [Runtime measurements](docs/runtime-measurement.md): measure idle behavior
  and redraws on Linux.

## Requirements

- Go 1.27.5 or newer.
- SDL3, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

The `purego-sdl3` binding uses dynamic loading and does not require cgo. The
pinned binding loads the shared libraries and locks the startup goroutine during
package initialization; a missing or incompatible library can prevent the
program from reaching `main`. Weld adds no package initialization of its own.

## Run a public one-window app

```sh
go run ./examples/onewindow
```

The [example](examples/onewindow/main.go) uses only `weld`, `ui`, and `ui/widget`.
Click **Count a click** to update a label, **Switch palette** to change between
the compiled light and dark palettes, or **Reload CSS** after editing the files
in [`examples/onewindow/theme`](examples/onewindow/theme). A bad edit preserves
the previous palettes. The **Close** button requests a graceful exit.

In your application, call `runtime.LockOSThread()` in a `package main` `init`
and call `weld.Run(options, build)` directly from `main`. This keeps `main` on
the process startup thread without relying on the binding's implementation.
`Run` pins the calling goroutine for the duration of the window and releases
only its own lock; it cannot move a goroutine back to the startup thread. Do
not start `Run` in a new goroutine or initialize SDL separately. `Run` rejects
concurrent and reentrant calls; sequential calls are allowed after teardown.

Set `Options.Width` and `Height` to positive logical-pixel sizes that fit in
`int32`. The zero `Options.Background` is opaque black; any explicit clear
color must have `A: 255`. The default `BackendAuto` tries GPU first, then falls
back to the SDL renderer **only on startup failure**, with a diagnostic on
stderr. `BackendGPU` requires hardware Vulkan on Linux/amd64 with Wayland and
SDL 3.4+ and does not fall back. `BackendRenderer` skips the GPU probe. Use
`Window.Backend()` and `Window.FallbackReason()` to read the cached startup
result, including after shutdown.

The build callback runs once on the window thread after backend selection and
returns the root. The runtime discovers input targets automatically. The tree
and its IDs stay fixed during a run; IDs must be unique and nonempty. Custom
composites can implement `ui.InputChildrenProvider` to visit direct input
children in a fixed order (including hidden children with `visible=false`)
and stop when the visitor returns false. Composites still own hit testing
and pointer forwarding. File theme registration is separate: list the widgets
you want to style. Dynamic tree rebuilds and a public semantics API are not
part of this runtime.

Change widgets in build, widget callbacks, or callbacks passed to `Window.Post`.
`Post` queues work on the window thread and invalidates layout and paint after
a successful callback. A callback error stops the loop and reaches `Run`.
`Post` and `Close` can be called from other goroutines, including during build.
`Close` requests exit without waiting and cancels callbacks that have not yet
started. The queue holds up to 256 callbacks that have not yet started. Use
`errors.Is(err, weld.ErrQueueFull)` to detect a full queue and
`errors.Is(err, weld.ErrWindowClosed)` when the window no longer accepts posts
(including the zero `Window`). A failed `Post` does not accept the callback;
it can also fail for a nil callback or a native wake error. Check `Close`
errors too; once the window shuts down, `Close` is a no-op.

To build the example as a consumer outside this module, run the following from
this repository (use `-theme-dir ./theme` when launching the resulting app):

```sh
repo="$PWD"
example=$(mktemp -d)
cp "$repo/examples/onewindow/main.go" "$example/"
cp -R "$repo/examples/onewindow/theme" "$example/"
(
  cd "$example"
  export GOWORK=off
  go mod init example.com/weld-app
  go mod edit -require=github.com/metalgrid/weld@v0.0.0 -replace="github.com/metalgrid/weld=$repo"
  go build -mod=mod .
)
```

## Opt in to Linux accessibility

Use keyed `weld.Options` literals; adding `AccessibilityName` changes the
number of fields in an unkeyed literal. To expose a window to local assistive
technology, set a nonempty application name:

```go
options := weld.Options{
    Title:             "Preferences",
    Width:             640,
    Height:            480,
    AccessibilityName: "Example Settings",
}
```

An empty name leaves accessibility off: no bus connection, action handoff,
bounds collection, or snapshot publication. The name must be valid UTF-8
without NUL and at most 4096 bytes; invalid names fail before SDL starts.
After build and successful tree attachment, Weld tries to register with AT-SPI
on Linux (excluding Android). If registration is unavailable or the platform
is unsupported, Weld reports it on stderr and continues without accessibility.
It does not retry registration. Once enabled, snapshot, input, and teardown
errors are returned by `Run`; application panics still propagate after cleanup.

The bridge exposes a queryable window with visible, painted buttons, checkboxes,
switches, text fields, password fields, and explicitly named labels. Bounds
are clipped, window-relative logical pixels from presented frames only.
Focus and activation requests go to
the window thread after posted callbacks, and are checked against the current
visibility, enablement, permissions, and frame. Activation follows the normal
keyboard handler (Enter for buttons and Space for checkboxes and switches); it
does not synthesize a click or move focus. This is not a full screen-reader
integration: there are no accessibility events, text/value interfaces, screen
coordinates, hit testing, or scrolling, and other controls are not exposed.

Opting in shares the application name, window title, accessible labels,
control identities, bounds, and state with clients on the local accessibility
bus. Do not put secrets in titles, labels, or IDs. Built-in editors use only
names explicitly assigned with `SetAccessibleName`; text and password values,
placeholder text, preedit, and masked display text are not shared.

Labels are omitted by default. Call `label.SetAccessibleName("Result: 42")`
to expose a visible, painted label as a noninteractive leaf. Weld does not
use the displayed text as a fallback, and `SetText` does not update the
accessible name. Update the name explicitly when the result changes, or set
it to an empty string to omit the label again. Clients can query the updated
name after publication; Weld does not send change notifications or announce
updates as a live region. Labels cannot receive accessibility focus or actions
and do not have a checked state.

Custom controls can implement `ui.AccessibilityProvider` to report live metadata
for a supported role without mutating UI state. Use `ui.InputChildrenProvider` on composites to
register those controls and report their current visibility, and call
`PaintContext.ReportAccessibilityBounds` with the control's local rectangle
while painting it through the current clip. Keep IDs stable, unique, nonempty,
and at most 256 bytes. Accessible names (including the window title) are at
most 4096 bytes. IDs and names must be valid UTF-8 without NUL. The tree is
limited to 4096 nodes including the window. Providers should report only the
permissions the element supports, expose disabled state through the normal
UI state metadata, and handle targeted Enter or Space if they advertise
activation. Custom editors and labels must use an explicit, non-sensitive
name, never one derived from their contents or ID. Custom `ui.RoleLabel`
metadata must have a nonempty name and must not advertise focus, activation,
or checked state. Return zero metadata to omit a custom label.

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
visible, and translucent fills blend with it instead of replacing it. Opaque
fills are unchanged. In a historical Prism screenshot comparison, this fix
removed an opaque black strip where transparent fills had covered the background.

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

- `weld` owns the public one-window runtime and callback lifecycle.
- `ui` defines elements, selector metadata, geometry, spacing, grid layout, scroll state, paint commands, and input routing.
- `ui/widget` provides reusable controls, typed styles, and bounded CSS file themes.
- `internal/icons` embeds the icon font, license, and named glyph catalog.
- `internal/sdl3` isolates SDL3 window, event, renderer, image, and font calls.

## Reference gallery

The demo includes a title bar, toolbar, sidebar, tab strip, status bar, and gallery content.
`prism-icons` is the internal name for the bundled Font Awesome Free 6.7.2 Solid
font, not a separate font. The font provides toolbar and window-control glyphs. Its
[license and attribution](internal/icons/LICENSE.txt) are retained.
Slider, Switch, ProgressBar, and DataTable controls are included in the widget set.

## Style widgets

Use `widget.LoadFileTheme` for external CSS, or pass typed `widget.Style`
defaults to widget constructors if you do not need CSS. For upgrades from
legacy stylesheets or built-in Prism helpers, see the
[styling migration guide](docs/styling-migration.md).

### File themes

`widget.LoadFileTheme(base, light, dark, elements...)` takes three trusted local
CSS file paths and the widget instances to attach. Each palette combines the
base with its own light or dark file. Import `github.com/metalgrid/weld/ui/widget`,
call this helper from your build callback, and include the button in the
returned tree:

```go
func loadSaveButton() (*widget.Button, *widget.FileTheme, error) {
	save := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
	save.SetStyleClasses("primary")
	theme, err := widget.LoadFileTheme("base.css", "light.css", "dark.css", save)
	if err != nil {
		return nil, nil, err
	}
	return save, theme, nil
}
```

For example, `base.css` can contain:

```css
button#save.primary { padding: 10px; background-color: var(--surface); }
```

Define `:root { --surface: #def; }` in `light.css` and
`:root { --surface: #345; }` in `dark.css`. Keep `theme` for palette switches
and reloads. Ordinary `Layout` picks up the attached style; no stylesheet goes
in `ui.LayoutContext`.

A load starts in light mode. Call `theme.SetDark(true)` to select the compiled
dark palette, or `theme.Reload()` to reread all three files without changing the
active mode. The strict compiler rejects unknown properties and unsupported
selector syntax or values; this is not browser CSS. A failed load leaves prior
attachments intact, and a failed reload keeps both palettes, even if only the
inactive one is invalid. Load, switch, and reload on the UI thread between
frames, and run ordinary `Layout` again after a successful change.

Widget IDs, types, and classes remain selector metadata (`ui.StyleMetadata` and
`ui.StyleMetadataProvider` expose type and classes). Set classes with
`SetStyleClasses` before loading. Registration requires nonempty, unique IDs and
snapshots selector metadata and typed defaults. It does not discover children or
track subsequent class or default changes (including `Label.SetFont`). A new
load replaces attachments only on the widgets it lists; there is no detach
operation. A file theme can attach up to 4,096 widgets. Widgets matched by the
same selectors can share compiled CSS, but each widget's own defaults still
apply and are validated for both palettes.

The 4,096-widget limit is a ceiling, not a guarantee. CSS that distinguishes
many IDs, states, or named parts can exhaust the 1,023 compiled entries
available after reserving one for `:root`. Optional parts are shared by all
items in the widget, so the number of rows, cells, tabs, or options does not
affect the budget. An optional part counts toward the name and registry budgets
only if an applicable rule with declarations targets it in either palette. Switch
parts still count toward the name and dense-registry limits even when unused.
All supported part names, including optional ones, count against the 32,768
aggregate part capacity. A Slider supports 11 names, so at most 2,978 Sliders
fit that budget even if none of their parts are targeted. Targeted states and
parts may exhaust the compiled entries sooner.
The sparse planner also bounds selector count (16,384 across the three
files) and matching work. Registration allows at most 64 classes per widget,
4 KiB of type, ID, class and part names per subject, and 4 MiB of those names
across the theme. Each CSS file is limited to 256 KiB; the CSS compiler also
enforces parsing and cascade work limits. When only a sparse planning limit
is exceeded, a dense retry is possible if all host/state/part entries fit the
same registry budget.

All supported widgets use `margin` and `padding` (including side longhands).
Button, InputBox, PasswordBox, and Label with explicit `justify-content`
accept unequal padding sides. The other controls require uniform padding after
filling in absent sides from the constructor. The table lists the other CSS
fields each control uses; lengths
are pixels. `text-color` aliases `color`, and `item-gap` aliases `gap`.

| Widget (type selector) | Other fields used |
| --- | --- |
| Button (`button`) | `color`, `font-size`, `background-color`, `border-radius`, `width`, `height`, `border-width`, `border-color` |
| DataTable (`data-table`) | `color`, `font-size`, `background-color`, `border-radius`; `indicator-size` for minimum column width |
| Label (`label`) | `color`, `font-size`; `justify-content` enables fitting and use of `width` and `height` |
| InputBox (`input`), PasswordBox (`password`) | `color`, `font-size`, `background-color`, `border-radius`, `width`, `height`, `border-width`, `border-color`, `selection-color` (plain outer well and default IME selection where applicable) |
| Checkbox (`checkbox`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius`, `width`, `height`, `min-height`, `border-width`, `border-color` |
| Standalone Radio (`radio`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius`, `width`, `height`, `min-height`, `border-width`, `border-color` |
| RadioGroup (`radio-group`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius` |
| Switch (`switch`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius`, `width`, `height`, `min-height`, `border-width`, `border-color`; `background-color` on `::part(track)` and `::part(thumb)` overrides their respective fills. |
| Slider (`slider`) | `indicator-size`, `background-color`, `selection-color`, `border-radius`, `width`, `height` |
| ProgressBar (`progress-bar`) | `indicator-size`, `background-color`, `selection-color`, `border-radius`, `width`, `height`, `border-width`, `border-color` |
| List (`list`), Tree (`tree`), Tabs (`tabs`) | `color`, `font-size`, `background-color`, `selection-color`, `border-radius`; Tabs styles its chrome, not the panel. |
| Dropdown (`dropdown`) | `color`, `font-size`, `gap`, `background-color`, `selection-color`, `border-radius` |
| FontPicker (`font-picker`), FontSizePicker (`font-size-picker`) | `color`, `font-size`, `background-color`, `border-radius`; styling the display does not change option values. |

Use type, `#id`, `.class`, `:hover`, `:focus`, `:active`, and `:disabled`
selectors. Checkbox, Radio, and Switch also support `:checked` in combination
with these states. There are no selectors for individual rows, cells, tabs, or
options, child or descendant selectors, or automatic reflow. Define custom
properties at `:root` and use them with `var()`. Compiler acceptance does not
imply a widget uses the property: only Button, InputBox, PasswordBox,
Checkbox, standalone Radio, Switch, and ProgressBar use host width and border fields together.
Slider uses host width and height, but draws borders on its parts. Label uses
width and height only as described below. Widget flex slots do not configure
flex layout.
For widgets that paint these effects, CSS supports
[gradients and shadows](docs/css-effects.md) on the host. Set font paths and
nine-slice images through typed styles, not CSS.
Layout can still fail, for example if text measurement makes a Switch track
too tall.

`indicator-size` takes a finite, nonnegative number (unitless pixels or `px`),
like `gap`. An explicit zero differs from an absent declaration.

For fitted single-line labels, explicitly set the Label host's `justify-content`:

```css
label.caption { justify-content: center; width: 120px; height: 24px; padding: 2px 6px; }
```

A single run is left-aligned for `start` and `space-between`, centered for
`center`, `space-around`, and `space-evenly`, and right-aligned for `end`.
Width and height are preferred border-box dimensions, excluding margin and
subject to parent constraints. Absent or `auto` dimensions use the full text's
measured size plus padding. The run is vertically centered in the padded
interior. Its origin is snapped to whole window pixels, but the interior and
any inherited clip are not rounded.

Default-font text that exceeds the width can be shortened at rune boundaries
with an ellipsis. A custom-font run (including an icon glyph) is omitted if it
is too wide; no run is drawn when the cell cannot fit even an ellipsis. This
is not wrapping, grapheme-aware truncation, or support for Label backgrounds,
borders, `min-*`, or `max-*`. Without `justify-content`, Label keeps its original
unfitted paint and ignores CSS width and height. On a fitted Label, paint
uses the last successful layout, even after a text or font setter or a
failed layout. `LayoutResolved` restores ordinary typed paint on success.

Button `width` and `height` prefer a fixed border box, subject to the parent's
minimum and maximum constraints. Margin and the host `shadow`'s outward
space are outside that box. Missing or `auto` dimensions use the measured
content plus the host padding on both sides of that axis. Borders are painted
inside the box when both a positive width and visible color are supplied.
Button does not use CSS `min-*`, `max-*`, or `:checked`.

Use `button::part(label) { padding: 0 3px; }` to set the label's fitting and
alignment inset without changing its natural button size. Absent sides use the
host padding; text color and font still come from the host. With a fixed CSS
dimension, unequal host padding, label padding, or visible surface decorations,
the label is centered in this inset, clipped, and aligned to whole window
pixels. Fitting adds an ellipsis for the default font; an overlong custom-font
label is omitted instead. Plain themes without these Button declarations keep
the original centered, clipped label. See
[surface parts](docs/css-effects.md#surface-parts) for optional paint layers.

Use `button.SetText("Reload")` to change the caption and
`button.SetIcon(fontPath, glyph)` to set a single glyph in a separate font
run. An empty font path uses the default font; a zero rune clears the icon.
These methods work with typed styles and file themes and do not require
reattachment. Paint keeps the last successful layout, including both runs,
if any measurement fails. The caption supplies the default accessible name,
not the glyph; use `SetAccessibleName` to name an icon-only button or retain
an explicit name across caption changes.

The optional `button::part(icon)` styles a glyph, not a child or a separate
hit target. `font-size` and `color` default to the host text style. An explicit
zero font size or width, or a transparent color, hides the glyph without
reserving space. With a caption, `width` defaults to the measured glyph
width. `padding-left`, `padding-right`, and `gap` default to zero and add to
the mixed icon's advance before the left-aligned caption. The mixed icon
is suppressed unless the label inset has room beyond that advance plus
another `padding-right` of trailing reserve. When the mixed icon slot is
reserved but the glyph is too wide, the caption still starts after the slot
and the glyph is omitted. An icon-only button centers the glyph in the full
label inset, ignoring positive width and spacing values. The caption fits as
above; the glyph is never ellipsized or scaled
to fit. Both runs keep their own clips and align to whole window pixels.
CSS cannot select the font path or glyph, and the icon part does not paint
its own surface.

InputBox and PasswordBox also use `width` and `height` as border-box preferences,
subject to parent constraints. Missing or `auto` dimensions use the editor's
natural size. Each padding side independently insets the text viewport. For
example, `padding: 0 10px` leaves the top and bottom uninset. The editor scrolls
its display run instead of ellipsizing it. Surface layers paint before the
editor text and caret. Use `input:focus::part(mark) { background-color: #bcd2ff; }`
to override the IME preedit selection fill without changing the well.
`transparent` hides this fill; when omitted, it uses `selection-color`.
PasswordBox does not show preedit or expose the unmasked value in paint or
accessibility metadata.

Checkbox `width` and `height` prefer the size of the **indicator**, not the
whole row. Missing or `auto` dimensions use the larger of `indicator-size`
and the measured caption height. `min-height` prefers a minimum for the whole
row, including padding but excluding margin and host shadow space. Parent
constraints still take precedence. The caption and indicator are vertically
centered and clipped; the remaining width fits the caption (with an ellipsis
for the default font). Input and accessibility bounds cover the whole row,
not just the indicator.

An explicit indicator dimension, a row minimum, a visible CSS border,
[a surface part that contributes paint](docs/css-effects.md#surface-parts),
or a mark color or size declaration (in either checked state) enables this CSS
layout and paint. A host gradient or shadow alone doesn't change the plain
layout or its `x` mark. In the CSS layout, the checked indicator uses the
embedded check icon only when `::part(mark)` has a visible `background-color`.
The part's optional `font-size` sets the icon size; zero hides it. Without an
explicit size, the mark uses the caption's font size clamped to at least 6px
and at most the indicator's shorter side. If that side is under 6px, no
automatic mark is measured or drawn. An explicit host `background-color`
takes precedence over the checked `selection-color` fallback.
`CheckboxState.SetChecked` updates the mark and paint without firing the
callback or requiring a layout. Geometry, caption metrics, palette and
interaction styling still come from the last successful layout. A successful
`LayoutResolved` restores plain paint until the next successful ordinary layout.

Standalone Radio uses the same indicator sizing, row minimum, caption fitting,
and optional surface layers as Checkbox. Without an explicit indicator dimension,
row minimum, visible border or surface part, or mark declaration, it keeps the
plain radio glyphs. In the CSS layout, the selected radio draws a centered dot
using `::part(mark) { background-color: #fff; indicator-size: 8px; }`.
The diameter is clamped to the indicator's shorter side and to 128px so the
dot stays circular within the supported 64px radius. When omitted, the diameter
defaults to half the indicator's shorter side, subject to the same limit. Zero
diameter or an absent or transparent mark color hides the dot.
An explicit host `background-color`, including `transparent`, takes precedence
over the checked `selection-color` fallback. The full row remains the hit target.
`RadioGroupState.Select` updates checked paint without calling the callback or
requiring layout. Geometry, caption metrics, palette and interaction styling
come from the last successful layout. `LayoutResolved` restores glyph paint;
RadioGroup's owned options still use the group's style and glyph marks.

Switch `width` and `height` prefer the size of the **track**, not the row.
Absent or `auto` height uses the larger of `indicator-size` and the measured
caption height; absent or `auto` width is twice that track height. `min-height`
prefers a minimum for the padded row, excluding margin and host shadow space.
The parent can constrain both dimensions. The caption fits in the remaining
width; input and accessibility bounds cover the whole row. A visible border,
optional surface layer, explicit track dimension or row minimum, or mark color
or padding in either checked state enables this layout. A host gradient, host
shadow, or named track or thumb fill alone keeps the original plain layout.

In the CSS layout, Switch draws the [surface layers](docs/css-effects.md#surface-parts)
on the track. `::part(mark)` padding insets the round thumb from the track's
edges; absent sides have no inset. The thumb sits at the left when unchecked
and the right when checked. Fill precedence, from highest to lowest, is:

- Track: `::part(track)` background, host background, checked `selection-color`,
  then the typed default for the current checked state. This is the bottom stop
  when `::part(top)` supplies a top stop; otherwise the host gradient can overlay it.
- Thumb: `::part(thumb)` background, `::part(mark)` background, then caption
  color. An explicit transparent color is not a fallback. A typed nine-slice
  image still replaces the fills on both parts.

Paint reads the current palette and checked state together without forcing
layout. Track and thumb geometry, caption metrics, and interaction state come
from the last successful layout. `SwitchState.SetChecked` does not fire the
callback. `LayoutResolved` uses plain typed paint until the next successful
ordinary layout.

List and Tree expose `::part(row)`, Tabs exposes `::part(tab)`, and DataTable
exposes `::part(header)` for column headings and `::part(cell)` for body cells.
Dropdown and RadioGroup expose `::part(option)` for menu rows and radio options,
respectively. List, Tree, and Dropdown expose `::part(selection)` for the
selected row or the active (highlighted) menu option; the Dropdown's committed
value and header are not affected. Searchable Dropdowns also expose
`::part(search)`. For example, `list#results:focus::part(row) { color: #123; }` changes the
text of every visible row when the List has focus. Put interaction states on
the host, before `::part(...)`. Parts share the host's hover, focus, active,
and disabled states; there is no per-item state or `:selected` selector.

These parts use `color` for text and `background-color` for fill. An omitted
property leaves existing paint unchanged, including selection fills. For
`row`, `tab`, and `option`, a declared fill applies to selected and unselected
items alike. A declared fill replaces any gradient or image on the item fill. `background-color: transparent`
reveals the host background rather than restoring the usual selection fill.
It does not remove an existing shadow. On a selected item, `::part(selection)`
replaces only the declared fields of `row` or `option`: set its `background-color`
for a solid highlight even over a host gradient, and its `color` for selected
text. Unselected items keep their row or option colors. When a Tree's selection
part declares `color`, each disclosure uses a solid fill in its row's effective
text color, selected or not. Otherwise Tree disclosure keeps the original host
paint. RadioGroup option marks and Tabs panel styles are unchanged by part
colors. Table fills cover existing cells,
including empty ones, but not missing cells in ragged rows. Dropdown option
colors do not affect the header. Search colors affect the editor text and
inner fill, not its outer well, caret, IME underline, or IME selection.
Focusing the nested search field keeps editing active without matching
`dropdown:focus` unless the dropdown host itself has focus. Part colors are
committed by successful ordinary layout and cleared by successful
`LayoutResolved`. The color overrides do not change geometry, hit testing, or
text clipping.

The shipped Demo sheets use `:root` variables for row, option, search, and
focused text. Their selection part sets a high-contrast solid fill and text
without replacing the host or search gradients. To compile the shipped Demo
sheets with a subset of controls, the collection rules need at least one List
or Tree and one searchable Dropdown. Each variable-dependent rule needs a
matching host or part even if its `var()` has a fallback.

DataTable opts into fitted, single-line captions independently for each part
that explicitly declares `justify-content`:

```css
data-table::part(header) { justify-content: center; padding: 1px 6px; }
data-table::part(cell) { justify-content: start; padding: 1px 4px; }
```

Part padding insets the caption inside its existing cell; omitted sides use
the table's usual cell padding. Fitting does not change column widths, row
heights, fills, or viewport clipping. A viewport can still crop a fitted
caption. Without explicit alignment (including with a color-only theme),
the part retains its original caption paint. A successful `LayoutResolved`
also restores plain caption paint. DataTable remains display-only.

Tabs can opt into fitted, single-line captions by explicitly setting
`justify-content` on `::part(tab)`. The caption fits within the tab's visible
width. Part `padding` sets caption insets without resizing the tab; omitted
sides keep the usual tab padding. Optionally style `::part(fill)` with a
visible `background-color` and positive `height` to draw a bottom underline
on the selected tab. `margin-left` and `margin-right` inset the underline; negative margins are not
supported. The underline is limited to the tab's height and is omitted if it
has no area. `border-radius` is capped at half the underline's smaller
dimension and at 64 logical pixels.

```css
tabs::part(tab) { justify-content: center; padding: 0 3px; }
tabs::part(fill) { height: 3px; margin: 0 5px; border-radius: 1.5px; background-color: #426fcd; }
```

Without part `justify-content`, neither fitted captions nor the underline are
used. Tab sizes, wrapping, selection, and the selected panel's own layout and
input routing do not change. The selected underline is drawn by Tabs; it does
not require an item-level CSS selector.

Slider exposes `::part(track)`, `::part(range)`, and `::part(thumb)`. Style
track height and thumb width and height independently. The constrained track
spans the minimum and maximum thumb centers, and pointer input uses those same
endpoints. If the track has no travel, pointer input selects the minimum and
keyboard input still works. Track `padding` insets only the colored range, not
the thumb travel.
`::part(range)` can use `color` and `background-color` as the upper and lower
gradient stops, or a single stop for a solid fill on the CSS surface path.
Track and thumb use `background-color`, `border-width`, `border-color`, and
`border-radius`. Their flat `track-top`, `track-highlight`, `track-shadow`,
`track-glow` and corresponding `thumb-*` parts use the same surface slots as
other CSS controls. Put state selectors before `::part(...)`, for example
`slider:focus::part(thumb-glow)`.

Slider themes with only named background colors keep the plain paint path.
An explicit background color replaces the typed fill, including any gradient
or image. `transparent` does not restore that fill. Named styles and Slider
geometry follow the last successful ordinary layout. The current value stays
live. `LayoutResolved` clears the named styles and uses the supplied typed style.

ProgressBar takes a fixed normalized value at construction. File theme `width`
and `height` prefer the track's border-box size, excluding margin and space
reserved for a host shadow. The parent's constraints still take precedence.
An omitted or `auto` dimension uses the natural size (120 pixels by the
indicator size, plus padding); `0px` explicitly prefers zero on that axis.
Padding insets the range; border width does not inset it again. The range
covers the chosen fraction of that padded interior and is not drawn at zero.

ProgressBar supports optional [surface parts](docs/css-effects.md#surface-parts)
on the track and `::part(fill)` for the range. On the track, a declared
`::part(track)` `background-color` replaces the interior fill, including a
`top` gradient or host image, without removing the border or effects. For the
range, `::part(range)` `background-color` takes precedence over `::part(fill)`.
In either named part, `transparent` suppresses the corresponding fill rather
than falling back. When no surface decoration or range fill is set, the
corresponding part keeps the existing host/typed paint (including gradients,
images, and shadows). CSS geometry and paint use the host state and palette
of the last successful `Layout`; `LayoutResolved` clears those cached CSS
choices on success without detaching the theme.

A Dropdown's owned search field and a RadioGroup's owned options use their
host's resolved style without its margin. They are not separate selector
targets, so the search field does not match `input` and the options do not
match `radio` or `:checked`. The selected radio option still uses the group's
`selection-color` for its mark. Tabs lays out its selected panel normally;
widgets in it use their typed defaults unless attached explicitly. Containers
and custom elements cannot be attached to a file theme just by exposing
selector metadata.

### Typed defaults and explicit layout

Start with `widget.DefaultStyle()`, modify the fields you need, and pass the
style to the constructor. An unattached widget uses its typed defaults in
ordinary layout. The default font is embedded Go Regular; use `Style.FontPath`
for a custom TrueType font and `Style.Background` for a nine-slice image on
widgets that paint one. For either an external font file or nine-slice paint,
set `Backend: weld.BackendRenderer` in `weld.Options`. The GPU backend accepts
only embedded font IDs (an empty path selects Go Regular) and rejects nine-slice
commands. `BackendAuto` falls back only on startup failure, not on unsupported
paint.

When you own the layout call, `LayoutResolved(context, constraints, style)`
takes a complete `widget.Style` and bypasses the attachment for that call. It
does not change constructor defaults or detach the theme; the next ordinary
`Layout` uses the normal style source again. On the UI thread,
`theme.HostStyle(element)` returns an owned snapshot for the active palette and
live selector state, without measuring text or including named parts. For
example, use it to read a CSS color or adjust a font before `LayoutResolved`.
`HostStyle` only represents fields in `widget.Style`. For Button, InputBox,
PasswordBox, and fitted Label it reports uniform effective padding, or the
constructor's scalar padding when the sides are unequal. It does not report
width, height, alignment, border width/color, or any part; `LayoutResolved`
will not reproduce those CSS declarations.

Runnable examples using only public packages:

```sh
go test ./ui/widget -run '^Example(LoadFileTheme|FileTheme_HostStyle)$' -v
```

## Verify

```sh
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/demo
```

The tests use Ginkgo and Gomega.
The SDL tests use the dummy video driver.
