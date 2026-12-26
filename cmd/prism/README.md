# Prism widget gallery

Run from the repository root with SDL3 and SDL_ttf available:

```sh
go run ./cmd/prism --backend auto --theme light
go run ./cmd/prism --backend gpu --theme dark --width 960 --height 684 --screenshot /tmp/prism-dark.png
go run ./cmd/prism --backend gpu --smoke-test
```

`gpu` requires the existing SDL hardware Vulkan backend; `auto` reports a startup fallback to `renderer`. Screenshots contain the client area at the drawable pixel size, which can differ from the logical window size on scaled displays. The smoke test presents a frame and runs pointer, keyboard, editor, selection, slider and theme-switch checks.

Click the **Light/Dark** control or press **F6** to switch palettes without resetting the samples. Click **Reload** or press **F5** to compile both palettes again. **Reset** only restores the sample values. **Tab** moves focus; **Enter** or **Space** activates a focused button. Drag the slider, use **Left/Right** to step by one, **Home/End** to jump to 0 or 100, or the **−/+** buttons to step by five. **Up/Down** change the radio selection. Scroll a short viewport with the mouse wheel or **Page Up/Page Down**. Click table headings to sort and rows to select a sample.

The stylesheets are external. `--theme-dir` points to a trusted local directory containing `base.css`, `light.css`, and `dark.css`; the default is `themes/prism`. Reload uses Weld’s typed CSS compiler, not a browser or a second parser. The app supplies structure and reflow; the sheets supply colors, control sizes, type sizes, borders, radius and styling for control states. Surface parts use `::part(top)` for the gradient’s upper stop, `::part(highlight)` for the inner edge and `::part(shadow)` / `::part(glow)` for bounded soft effects (`height` is blur, `width` is spread, and `margin-top` is vertical offset). The slider’s `::part(range)` and the progress bar’s `::part(fill)` use `color` and `background-color` as the upper and lower stops. An invalid edit keeps the previously published palettes, with a diagnostic on stderr.

The action, toolbar, stepper, and sidebar buttons, both editors, the slider,
and the checkbox, radio, and switch rows use their full grid cells for layout and hit testing. Editor padding adjusts
the text viewport, and choice padding and gap adjust the indicator and caption
inside the row, not the hit area. Disabled choice rows are painted but are not
hits. The progress bar is non-interactive and uses its full cell for layout;
CSS `padding` sets the fill inset without moving the bar. Prism rejects either
palette if any fixed-cell state sets a nonzero host `margin` or an outward host
`shadow`. Zero margins and host shadows with no outset are allowed. Use
`::part(shadow)` or `::part(glow)` for effects that extend beyond the cell
without changing its layout or hit area.

The toolbar and stepper use persistent `widget.Button` instances styled by the
current `.button` rules. Edit `::part(icon)` for glyph font size and color,
or for slot width, horizontal padding, and gap next to a caption. Use
`::part(label)` for the content inset. None of these edits move the hit cells. Below width 390 the toolbar switches to glyph-only;
otherwise the palette button shows the active palette. All five buttons keep
their accessible names regardless of the visible caption.

The sidebar uses six persistent `widget.Button` instances styled by `.nav`;
Gallery and Components also match `.nav-group`. Those two buttons expand or
collapse their own children. The four leaf buttons select the same pages as
the tabs and use the `.nav:checked` / `.nav:selected` visual state. Each row
is a single hit and focus target. The trailing chevron shares the group row's
hit area and is not a separate control.

Use `.nav::part(icon)` for glyph size, color, and the icon slot beside the
caption. `.nav::part(label)` sets the caption inset; the group rule reserves
extra space on the right so the caption doesn't overlap the chevron. Both
palettes validate the reachable navigation states on reload. Below width 660
only the centered glyphs remain, using host padding rather than the caption
inset. Below width 370 the sidebar is hidden. All six buttons keep their
accessible names when the captions are hidden.

Four non-interactive chrome labels use persistent `widget.Label` instances in
fixed cells: the header title (`.title`), header caption (`.caption`), toolbar
“Widget samples” (`.muted`), and footer backend (`.caption`). Both palettes
validate these cells on reload. `justify-content` aligns the fitted text and
`padding` changes its inset without moving the cell. The header caption,
toolbar label, and footer backend appear at widths of at least 490, 610, and
370 respectively. Other gallery text, including the changing footer status,
still uses the gallery’s existing painter.

The persistent `widget.Slider` uses the gallery’s current `.slider` styles.
Style its `track`, `range`, and `thumb` parts directly. To decorate the track or
thumb, prefix `top`, `highlight`, `shadow`, or `glow` with `track-` or `thumb-`
(for example, `.slider:focus::part(thumb-glow)`). The `.track` and `.thumb`
stylesheet aliases are not gallery hit or paint targets. The slider keeps
capture when dragged outside its cell, and the progress bar reads the same
value state.

The four gallery tabs share fitted caption and selected underline paint with
`widget.Tabs`, not its strip, wrapping, or panel layout. The gallery keeps its
single strip, equal-width hit cells, and independent hover, focus, press, and
selection styles. `.tab` uses `padding` and `justify-content` for the caption;
`.tab::part(fill)` uses `background-color`, `height`, horizontal margins, and
`border-radius` for the selected underline. The underline stays inside its
cell: negative margins are rejected, empty underlines are skipped, and the
radius is capped at half its smaller dimension and at 64 logical pixels.
Caption and underline edits do not move the hit cells.

The Prism sheets are not a drop-in theme for generic widgets. Both palettes
share the gallery's table background, heading colors, and cell colors with the
public `DataTable` when attached through [`widget.LoadFileTheme`](../../README.md#file-themes).
The shipped palettes only share colors with `DataTable`, which keeps its own
layout and clipping and is display-only. The sortable, selectable gallery table
shares fitted caption paint with the public widget, not its layout or input.
Edit `.column` or `.row` to change caption `justify-content` or `padding`.
These insets do not move the glyphs, cells, or hit areas. The active sort
heading still reserves 15px at the trailing edge of the caption, and each
status caption reserves 21px at its leading edge. The gallery switches from
two to four columns at 325px table width and from four to five at 515px.

The palettes also share panel, editor, focus, and accent colors with attached
`List`, `Tree`, `Dropdown`, and `RadioGroup` widgets. They leave those controls'
geometry and behavior unchanged. Row and option rules set ink only; the
`::part(selection)` rules provide a high-contrast solid fill and ink for
selected rows and the active Dropdown option. Tree disclosure uses the
current row's ink, and the checked RadioGroup mark uses the group's
`selection-color`. The searchable Dropdown's `::part(search)` colors its text
and inner well; focus selectors use the
Dropdown host's focus, not the nested editor's. These rules do not change the
Prism gallery layout or substitute generic widgets for its gallery controls.

Prism uses native window management through SDL and the reusable Weld input
editor for committed text and IME. Buttons, editors, and choice widgets report
clipped cell bounds when accessibility bounds collection is enabled on the paint
context. Prism does not enable that collection or opt in to AT-SPI; it does not
publish a gallery accessibility tree. Reverse Tab traversal is not available
because the SDL event abstraction does not expose key modifiers.
