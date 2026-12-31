# Style widgets

Use `widget.LoadFileTheme` for external CSS or `widget.LoadThemeFS` for application assets.
Pass typed `widget.Style` defaults to widget constructors if you do not need CSS. For upgrades from
legacy stylesheets or built-in Prism helpers, see the
[styling migration guide](styling-migration.md).

[File themes](#file-themes) · [Widget reference](#widget-reference) · [Typed defaults](#typed-defaults-and-explicit-layout) · [Effects](css-effects.md)

## File themes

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

For embedded CSS, import `embed` and put the files in a `theme` directory beside the Go source:

```go
//go:embed theme/*.css
var assets embed.FS

func loadEmbeddedButton() (*widget.Button, *widget.FileTheme, error) {
	save := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
	save.SetStyleClasses("primary")
	theme, err := widget.LoadThemeFS(assets,
		"theme/base.css", "theme/light.css", "theme/dark.css", save)
	if err != nil {
		return nil, nil, err
	}
	return save, theme, nil
}
```

`LoadThemeFS` takes a trusted Go `fs.FS`. It needs no extraction or working directory for `embed.FS`.
Use relative UTF-8 names with `/` separators. Do not use empty components, `.`, `..`, backslashes, colons or NUL.
Weld checks all three names before opening a file. It never searches the host filesystem if a name is missing.
CSS cannot select a file system or request an external URL.

The application owns the file system. Use a source that supports synchronous reads of regular files on the UI thread.
Weld cannot restrict what a custom file system does. In particular, `os.DirFS` can follow symlinks outside its directory.
Use trusted directories or a confined source such as `os.Root.FS()`.

The theme retains the file system for `Reload`. Weld closes each file after reading at most 256 KiB plus one overflow byte.
A read, close, parse or validation error prevents publication. Keep the source stable during each load.
Weld publishes both palettes together but cannot make three separate reads atomic.

Windows can share the source. Load a separate theme for each widget tree to keep palette changes independent.
Each theme owns its compiled palettes. A source name identifies a role within that load, not a process-wide cache entry.
The three source contents determine the stylesheet revision, not the paths or modification times. Weld recompiles on explicit reload.
Replacing a file does not change a running theme until reload succeeds. Embedded content changes require a rebuild.
Drop the theme and its widgets when finished. Close application-owned resources only after their last use.
This API does not change how Weld loads external images or fonts.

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

## Registered fonts and skins

Register assets in Go. Select them by name in CSS. The theme does not open asset paths, fetch URLs or search system fonts.
For example, load a [font](fonts.md) and three [skins](images.md#nine-slice-skins) before starting the window.

```go
faces := map[string]ui.Font{"body": body, "symbols": symbols}
options.Fonts = faces // Pass options to weld.Run or app.NewWindow.
resources := widget.ThemeOptions{
    Fonts: faces,
    Skins: map[string]ui.NineSlice{
        "rest": rest, "hover": hover, "pressed": pressed,
    },
}
button.SetIcon("symbols", '+')
theme, err := resources.LoadThemeFS(assets, "base.css", "light.css", "dark.css", button)
// Check err before using theme.
```

```css
button {
  font-family: "body";
  background-image: skin("rest");
  border-width: 2px;
  border-color: transparent;
  border-radius: 9px;
}
button::part(icon) { font-family: "symbols"; }
button:hover { background-image: skin("hover"); }
button:active { background-image: skin("pressed"); }
button:focus { border-color: #efd29d; }
button:disabled { background-image: none; }
```

Use one quoted, case-sensitive face name. Built-ins are `"go-regular"`, `"go-mono"` and `"prism-icons"`.
Use the same application font map for the theme and each window that draws it.
The theme validates names, not the contents of a separate window registry.
Both theme loaders snapshot registrations. Reload changes CSS, not the asset registry.
Use a new theme to change registrations. The limit is 4,096 combined registrations and 4 MiB of name bytes.
Each name can contain up to 4,096 bytes. Blank names, paths, NUL and zero handles are invalid.

Text-bearing widgets use the host face for measurement and paint.
A button's `::part(label)` can override the host face. Its icon keeps the `SetIcon` face unless `::part(icon)` overrides it.
Buttons still need a glyph from Go. Widget face selections must stay the same across all interaction states within each palette.
A palette switch or reload can change them. Run layout again after either operation.

Only buttons use `background-image` as a widget skin. A missing declaration preserves the Go skin or file background.
Explicit `none` suppresses both and exposes the gradient or solid fill. A skin never sets the size or hit area.
Keep geometry declarations constant across states if you need stable bounds.
Normal selector precedence applies. Put the active rule after hover for equal specificity.
`LayoutResolved` bypasses CSS and uses the Go skin. `HostStyle` does not return a skin or part styles.

Custom drawing subjects and their parts support both properties, including state-specific faces.
`ResolvedStyle.FontFamily()` returns the face name. `ResolvedStyle.Skin()` returns the ready-to-draw skin.
The second return value reports presence. Explicit `none` returns a zero skin and true.
Do not pass a zero skin to `DrawNineSlice`.

Both palettes must resolve every selected resource before publication. Unknown names reject the entire load or reload.
See [Enamel](../examples/nineslice/README.md) for embedded and editable themes.

## Selectors and limits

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

## Native cursors

By default, Weld uses the desktop pointer theme. Editable fields and dropdown search use
an I-beam before focus. Actionable buttons and options use a hand. Empty
space and disabled controls use the default arrow.

```css
button.busy { cursor: progress; }
slider::part(thumb) { cursor: ew-resize; }
dropdown::part(search) { cursor: auto; }
```

A hit on a named part checks the most specific supported region first, then
the host. An explicit `auto` restores the automatic choice. An explicit
`default` selects the default role. A hit counts as `:hover` for cursor selection
even when layout moves a control under a stationary mouse. This check
does not dispatch a pointer event or change keyboard focus. Selection and
slider drags retain their press cursor until release or cancellation.

Supported values are `auto`, `default`, `pointer`, `text`, `ew-resize`,
`ns-resize`, `grab`, `grabbing`, `not-allowed` and `progress`. SDL 3.4
has no separate open and closed hands. Weld uses the pointing hand for
`grab` and the move cursor for `grabbing`. Missing system shapes fall
back to the default arrow. Cursor URLs are not supported.

### Custom cursor artwork

Set `weld.Options.Cursors` when you open a window. For example, with
two loaded images and the standard `image` package:

```go
options.Cursors = map[ui.Cursor]weld.CursorImage{
    ui.CursorPointer: {
        Image: pointer, Image2x: pointer2x, Hotspot: image.Pt(4, 11),
    },
}
```

Use a base image from 1 to 256 pixels on each axis. The hotspot must
lie inside that image. Optional `Image2x` must have twice its width and
height. Otherwise, omit it and Weld doubles each pixel. Supply one hotspot
in base pixels, not a second scaled hotspot. The native driver chooses the
representation for the display. Weld snapshots the map before build.

CSS, active drags, pointer capture and the top overlay still determine the
role. Artwork changes only the resulting shape. Map `ui.CursorDefault` to
replace the arrow, including over disabled controls. Do not map
`ui.CursorAuto`: it selects another role. Missing roles or unsupported
native cursors use the normal system fallback. If an optional image fails
to load, omit its entry. An invalid entry fails window creation.

### Custom controls

Implement `ui.CursorProvider` to choose a shape by local position. The
following methods extend an existing `ui.Element` named `splitter`.
Embed `widget.CursorStyle` by value in its struct to opt into CSS overrides.

```go
func (s *splitter) StyleMetadata() ui.StyleMetadata {
    return ui.StyleMetadata{Type: "splitter"}
}

func (s *splitter) CursorAt(local ui.Point) ui.Cursor {
    if s.handle.Contains(local) {
        return ui.CursorEWResize
    }
    return ui.CursorDefault
}
```

Pass a pointer to the control to `widget.LoadFileTheme` or `widget.LoadThemeFS`.
The loader snapshots the selector identity. An explicit host cursor takes
precedence over `CursorAt`. An absent value or `auto` uses the method, or
the arrow if there is no method. Implement the standard state metadata
interfaces for focus, active and disabled states. Custom cursor hosts
do not receive widget layout, decoration, named parts or `HostStyle`.
Do not copy the control after attachment.

Use the same clipping and child coordinates for cursor lookup and event
routing in custom containers. Keep `CursorAt` free of side effects.
Weld can call it after layout without a mouse event. A stack tests the
last painted child first for both cursor selection and pointer events.

## Paint transitions

Use `transition` on a retained widget or a part that paints the property.
Put the list on the base rule to animate both directions.

```css
button {
  background-color: #363047;
  border-radius: 6px;
  transition: background-color 160ms ease-out, border-radius 120ms linear;
}
button:hover { background-color: #625589; border-radius: 12px; }
```

Each entry specifies a property, a duration, an optional curve and an optional delay, in that order.
Use `ms` or `s` for times from zero through 60 seconds each.
The default curve is `ease`. Other curves are `linear`, `ease-in`, `ease-out` and `ease-in-out`.
A zero duration with a delay switches the value when the delay ends.

List each property once: `color`, `background-color`, `selection-color`,
`border-color`, `shadow-color`, `border-radius` or `gradient`.
Use `transition: none` to cancel the list. Weld rejects `all` and layout properties.
The destination rule controls each change. An interruption starts from the last presented sample.
Weld mixes colors in premultiplied sRGB. Gradients need two stops and the same direction at both ends.
Other gradient changes and image skins switch immediately.
Shadow color includes alpha. The shadow follows the surface corners, but Weld does not interpolate offset, blur or spread.
Transitions do not change layout or hit bounds. Separate size or font changes still apply immediately.

Interaction and `SetDark` changes can start transitions. The first frame and a successful reload apply immediately.
`Styles()`, `HostStyle()` and `LayoutResolved` do not sample transitions.
See [reduced motion](runtime.md#reduced-motion) and [Signal Studio](../examples/transitions).

## Paint keyframes

Use one `animation` on a retained widget host or part that paints the selected
properties. Keyframes do not animate custom drawing snapshots or layout.

```css
@keyframes pulse {
  from { background-color: #24465a; }
  50% { background-color: #45bba5; }
  to { background-color: #24465a; }
}
button:hover { animation: pulse 800ms ease-in-out 0ms infinite; }
button:active { animation: none; }
```

Both endpoints (`from` and `to`, or 0% and 100%) are required. Each stop
must declare the same paint properties, chosen from the transition properties
above. Percentages describe time only, not dimensions; layout properties are
rejected. Keyframe stops resolve variables from the palette's `:root`.
The `animation` declaration can also use local variables.

Curves, colors and compatible gradients follow the transition rules.
If the gradient direction changes or one endpoint is `none`, the gradient
switches when the eased segment reaches 50%.

The shorthand takes a name and a positive duration up to 60 seconds, followed
optionally, in order, by a curve (default `ease`), delay (zero to 60 seconds,
default zero), and a positive integer count (default one) or `infinite`.
Easing applies to each segment; the delay applies only once. Normal paint shows
during the delay. While playing, keyframes override transitions on the same
properties; other transitions continue. On completion, `animation: none`, or
loss of the rule, current normal paint returns immediately.

Playback starts on first presentation or when the effective animation changes.
An unchanged completed rule does not restart. A successful theme reload starts
fresh; a failed reload preserves playback. `Styles()`, `HostStyle()` and
`LayoutResolved` remain immediate, not animation samples. Hidden windows do
not request samples; on return they use elapsed time without replay. Reduced
motion cancels playback until a new activation, and shutdown clears motion.
See [runtime motion](runtime.md#reduced-motion) and the
[Motion Observatory example](../examples/keyframes).

## Supported properties

All supported widgets use `margin` and `padding` (including side longhands).
Button, InputBox, PasswordBox, Paragraph, and Label with explicit `justify-content`
accept unequal padding sides. The other controls require uniform padding after
filling in absent sides from the constructor. The table lists the other CSS
fields each control uses; lengths
are pixels. `text-color` aliases `color`, and `item-gap` aliases `gap`.

| Widget (type selector) | Other fields used |
| --- | --- |
| Button (`button`) | `color`, `font-size`, `font-family`, `background-image`, `background-color`, `border-radius`, `width`, `height`, `border-width`, `border-color` |
| DataTable (`data-table`) | `color`, `font-size`, `background-color`, `border-radius`; `indicator-size` for minimum column width |
| TextArea (`text-area`) | `color`, `background-color`, `font-size`, asymmetric `padding`, `margin`, `width`, `height`, `cursor` and `::part(selection)` background color. |\n| Paragraph (`paragraph`) | `color`, `background-color`, `font-size`, asymmetric `padding`, `margin`, `width` and `height`. See [wrapped display text](layout.md#wrapped-display-text). |\n| Label (`label`) | `color`, `font-size`; `justify-content` enables fitting and use of `width` and `height` |
| InputBox (`input`), PasswordBox (`password`) | `color`, `font-size`, `background-color`, `border-radius`, `width`, `height`, `border-width`, `border-color`, `selection-color` (plain outer well and default selection fill) |
| Checkbox (`checkbox`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius`, `width`, `height`, `min-height`, `border-width`, `border-color` |
| Standalone Radio (`radio`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius`, `width`, `height`, `min-height`, `border-width`, `border-color` |
| RadioGroup (`radio-group`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius` |
| Switch (`switch`) | `color`, `font-size`, `indicator-size`, `gap`, `background-color`, `selection-color`, `border-radius`, `width`, `height`, `min-height`, `border-width`, `border-color`; `background-color` on `::part(track)` and `::part(thumb)` overrides their respective fills. |
| VirtualView (`list` or `data-table`) | `width`, `height`, `color`, `font-size`, `background-color`, `selection-color`, `border-radius`, `indicator-size` (scrollbar) |
| Menu (`menu`) | Background, text, font size, padding, width and height. Use `::part(selection)`, `::part(disabled)` and `::part(separator)` for row colors. |
| Popover (`popover`) | Content-sized vertical panel. Set dimensions or min/max bounds. Use the same `track` and `thumb` parts as a scroll view. |
| OverlayHost (`overlay-host`) | `background-color` on `::part(backdrop)` for centered dialogs. A transparent fill disables dimming. Style layer content separately. |
| ScrollView (`scroll-view`) | `width`, `height`, `indicator-size`, `font-size` (scroll step), `background-color`, `selection-color`, `border-radius` |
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
[gradients and shadows](css-effects.md) on the host. Text-bearing hosts also support `font-family`. See [registered fonts and skins](#registered-fonts-and-skins).
Layout can still fail, for example if text measurement makes a Switch track
too tall.

`indicator-size` takes a finite, nonnegative number (unitless pixels or `px`),
like `gap`. An explicit zero differs from an absent declaration.

## Widget reference

[Selectors and limits](#selectors-and-limits) ·
[Supported properties](#supported-properties) ·
[Labels](#labels) ·
[Buttons and icons](#buttons-and-icons) ·
[Text and password inputs](#text-and-password-inputs) ·
[Checkboxes](#checkboxes) ·
[Radio buttons](#radio-buttons) ·
[Switches](#switches) ·
[Collections and selection](#collections-and-selection) ·
[Table captions](#table-captions) ·
[Tabs](#tabs) ·
[Sliders](#sliders) ·
[Progress bars](#progress-bars) ·
[Composite controls](#composite-controls)

### Labels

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

### Buttons and icons

Button `width` and `height` prefer a fixed border box, subject to the parent's
minimum and maximum constraints. Margin and the host `shadow`'s outward
space are outside that box. Missing or `auto` dimensions use the measured
content plus the host padding on both sides of that axis. Borders are painted
inside the box when both a positive width and visible color are supplied.
Button does not use CSS `min-*`, `max-*`, or `:checked`.

Use `button::part(label) { padding: 0 3px; }` to set the label's fitting and
alignment inset without changing its natural button size. Absent sides use the
host padding. The host supplies the text color and default face. With a fixed CSS
dimension, unequal host padding, label padding, or visible surface decorations,
the label is centered in this inset, clipped, and aligned to whole window
pixels. Fitting adds an ellipsis for the default font; an overlong custom-font
label is omitted instead. Plain themes without these Button declarations keep
the original centered, clipped label. See
[surface parts](css-effects.md#surface-parts) for optional paint layers.

Use `button.SetText("Reload")` to change the caption and
`button.SetIcon(fontPath, glyph)` to set a single glyph in a separate font
run. An empty font name uses the default font; a zero rune clears the icon.
These methods work with typed styles and file themes and do not require
reattachment. Paint keeps the last successful layout, including both runs,
if any measurement fails. The caption supplies the default accessible name,
not the glyph; use `SetAccessibleName` to name an icon-only button or retain
an explicit name across caption changes.

The optional `button::part(icon)` styles a glyph, not a child or a separate
hit target. `font-size` and `color` default to the host text style. An explicit
zero font size or width hides the glyph without reserving space.
A transparent glyph normally takes no space. When its own or inherited color can animate,
the button reserves the glyph advance even at zero alpha. With a caption, `width` defaults to the measured glyph
width. `padding-left`, `padding-right`, and `gap` default to zero and add to
the mixed icon's advance before the left-aligned caption. The mixed icon
is suppressed unless the label inset has room beyond that advance plus
another `padding-right` of trailing reserve. When the mixed icon slot is
reserved but the glyph is too wide, the caption still starts after the slot
and the glyph is omitted. An icon-only button centers the glyph in the full
label inset, ignoring positive width and spacing values. The caption fits as
above; the glyph is never ellipsized or scaled
to fit. Both runs keep their own clips and align to whole window pixels.
CSS can select the icon face but not the glyph. The icon part does not paint its own surface.

### Text and password inputs

InputBox and PasswordBox also use `width` and `height` as border-box preferences,
subject to parent constraints. Missing or `auto` dimensions use the editor's
natural size. Each padding side independently insets the text viewport. For
example, `padding: 0 10px` leaves the top and bottom uninset. The editor scrolls
its display run instead of ellipsizing it. Surface layers paint before the
editor text and caret. Use `input:focus::part(mark) { background-color: #bcd2ff; }`
to override the selection fill for committed text and IME preedit without changing the well.
`transparent` hides this fill; when omitted, it uses `selection-color`.
PasswordBox does not show preedit or expose the unmasked value in paint or
accessibility metadata.

### Checkboxes

Checkbox `width` and `height` prefer the size of the **indicator**, not the
whole row. Missing or `auto` dimensions use the larger of `indicator-size`
and the measured caption height. `min-height` prefers a minimum for the whole
row, including padding but excluding margin and host shadow space. Parent
constraints still take precedence. The caption and indicator are vertically
centered and clipped; the remaining width fits the caption (with an ellipsis
for the default font). Input and accessibility bounds cover the whole row,
not just the indicator.

An explicit indicator dimension, a row minimum, a visible CSS border,
[a surface part that contributes paint](css-effects.md#surface-parts),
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

### Radio buttons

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

### Switches

Switch `width` and `height` prefer the size of the **track**, not the row.
Absent or `auto` height uses the larger of `indicator-size` and the measured
caption height; absent or `auto` width is twice that track height. `min-height`
prefers a minimum for the padded row, excluding margin and host shadow space.
The parent can constrain both dimensions. The caption fits in the remaining
width; input and accessibility bounds cover the whole row. A visible border,
optional surface layer, explicit track dimension or row minimum, or mark color
or padding in either checked state enables this layout. A host gradient, host
shadow, or named track or thumb fill alone keeps the original plain layout.

In the CSS layout, Switch draws the [surface layers](css-effects.md#surface-parts)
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

### Collections and selection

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

A closed Dropdown with a plain constructor style uses a light overlay of
`SelectionColor` on hover. File themes and `LayoutResolved` do not add this
overlay. Use `dropdown:hover { background-color: #3a4765; }` in a file theme.
Moving the pointer over an open menu highlights the visible option without
moving keyboard focus or committing a value. Arrow keys continue from that
option. Click or press Enter to select it. Escape keeps the previous value.
Use `dropdown::part(selection)` to style this highlight.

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
inner fill, not its outer well, caret, IME underline, or selection fill.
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

### Table captions

[Virtual views](layout.md#virtual-lists-and-tables) use `list::part(row)`
or `data-table::part(header)` and `data-table::part(cell)`. They always fit
captions. Part padding and `justify-content` affect the caption inside its
allocated row. Host padding determines the row height. Both views support
`::part(selection)` for selected colors and `::part(track)` and `::part(thumb)`
for the vertical scrollbar. Track width reserves the gutter on overflow.
Thumb height specifies a minimum.

The interactive `Table` uses the same `data-table` host. Its additional
parts are `disabled` for disabled rows, `editor` for the inline field and
`error` for the validation message. Use `color` and `background-color`
for each part. The horizontal scrollbar uses the track height and minimum
thumb width. Column widths come from the application.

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

### Tabs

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

### Scroll views

```css
scroll-view { height: 240px; padding: 4px; }
scroll-view::part(track) { width: 12px; height: 10px; background-color: #303943; }
scroll-view::part(thumb) { width: 24px; height: 24px; background-color: #aabbcc; border-radius: 4px; }
scroll-view:focus::part(thumb) { background-color: #89b4fa; }
```

The host size includes uniform padding and [scrollbars](layout.md#scrollable-viewports).
The track width sets the vertical gutter. The track height sets the
horizontal gutter. Thumb width and height set the minimum lengths along
their respective axes. Missing dimensions use `indicator-size`. The
track and thumb use the host background and selection colors by default.

### Sliders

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

### Progress bars

Use `NewProgressBar` for a fixed value. For live progress, pass a shared
`ProgressState` to `NewProgressBarWithState`. The bar reads the current value
during paint. Changing the value does not replace the bar or its theme.

File theme `width`
and `height` prefer the track's border-box size, excluding margin and space
reserved for a host shadow. The parent's constraints still take precedence.
An omitted or `auto` dimension uses the natural size (120 pixels by the
indicator size, plus padding); `0px` explicitly prefers zero on that axis.
Padding insets the range; border width does not inset it again. The range
covers the chosen fraction of that padded interior and is not drawn at zero.

ProgressBar supports optional [surface parts](css-effects.md#surface-parts)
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

### Composite controls

A Dropdown's owned search field and a RadioGroup's owned options use their
host's resolved style without its margin. They are not separate selector
targets, so the search field does not match `input` and the options do not
match `radio` or `:checked`. The selected radio option still uses the group's
`selection-color` for its mark. Tabs lays out its selected panel normally;
widgets in it use their typed defaults unless attached explicitly. Containers
and custom elements cannot be attached to a file theme just by exposing
selector metadata.

## Typed defaults and explicit layout

Start with `widget.DefaultStyle()`, modify the fields you need, and pass the
style to the constructor. An unattached widget uses its typed defaults in
ordinary layout. The default font is embedded Go Regular; use `Style.FontPath`
for a [registered font name](fonts.md) and `Button.SetSkin` for [sprite skins](images.md#nine-slice-skins).
Both backends support these resources. For legacy `Style.Background` file images, set
`Backend: weld.BackendRenderer` in `weld.Options`. `BackendAuto` falls back only on startup failure, not on unsupported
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

## Style custom drawing

Use `widget.ThemeOptions` to register custom drawing targets alongside widgets.
The two loaders accept the same paths and elements as the package functions.
You can also omit the elements if you supply at least one custom subject.

```go
opts := widget.ThemeOptions{Subjects: []widget.StyleSubject{{
    Key: "portrait", Type: "avatar", ID: "current",
    Classes: []string{"large"}, Parts: []string{"ring"},
    States: widget.StyleFocus | widget.StyleSelected,
}}}
theme, err := opts.LoadThemeFS(assets, "base.css", "light.css", "dark.css", button)
```

Check the load error before using the theme. The key identifies a lookup,
not a CSS selector. The type, ID and classes form the selector identity.

```css
avatar.large { border-radius: 32px; }
avatar#current:selected::part(ring) { border-width: 2px; }
avatar:focus::part(ring) { border-color: var(--focus); }
```

Declare `--focus` in both palettes. Take one snapshot per layout or paint
pass. Supply the actual state flags for that pass.

```go
frame := theme.Styles()
state := widget.StyleSelected | widget.StyleFocus
host, hostOK := frame.Lookup("portrait", state)
ring, ringOK := frame.Part("portrait", "ring", state)
radius, hasRadius := host.Radius()
ink, hasInk := ring.BorderColor()
```

- A snapshot keeps its original values after `SetDark` or `Reload`. Take a
  fresh snapshot to see changes. Discard old frames to release their palettes.
  Reload validates both palettes before changing any attachment or custom style.
- The flags are `StyleHover`, `StyleFocus`, `StyleActive`, `StyleSelected`,
  `StyleChecked` and `StyleDisabled`. Register the flags you use. Any subset
  works, including zero. Unknown keys, undeclared states and unknown parts
  return false. A registered part with no matching declarations returns true.
- Getters return the compiled declaration and a presence flag. Missing is
  different from zero or transparent. Parts do not inherit ordinary host
  declarations. Custom drawings have no widget defaults.
- `Foreground` reads `color`. `Fill` reads `background-color`.
  `Gradient` and `Shadow` return independent copies, or nil and true for
  explicit `none`. Use `ShadowColor` for the ink and `Radius` for corners.
  Sizing getters return a `StyleLength` with `PX` and `Auto`.
- Use a unique key and a selector type. Neither can be blank or contain NUL.
  Each subject needs a
  distinct combination of type, ID and classes. The loaders copy the lists.
  Widgets and custom subjects share the 4,096-host and 32,768-part limits.
  Declare at most 64 distinct parts per custom subject. Weld reserves
  `top`, `highlight`, `shadow`, `glow`, `fill` and `mark`.
  The existing CSS compiler limits still apply.

See [the custom drawing example](../examples/customstyles/).
Registration supplies styling only. Your application still owns layout,
input, focus and accessibility for custom drawing.

Runnable examples using only public packages:

```sh
go test ./ui/widget -run '^Example(LoadFileTheme|FileTheme_HostStyle)$' -v
```
