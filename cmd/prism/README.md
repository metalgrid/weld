# Prism widget gallery

Check the [requirements](../../docs/runtime.md#requirements). Run these commands from the repository root:

```sh
go run ./cmd/prism --backend auto --theme light
go run ./cmd/prism --backend gpu --theme dark --width 960 --height 684 --screenshot /tmp/prism-dark.png --smoke-test
```

`gpu` requires the SDL hardware Vulkan backend; `auto` reports a startup fallback to `renderer`. `--screenshot` saves the startup client area at the drawable pixel size, which can differ from the logical window size on scaled displays. With both flags, Prism writes the screenshot **before** running smoke; it does not save the final smoke state. Either flag on its own runs its check and exits.

## Catppuccin

Prism uses `themes/prism` by default. To try [Catppuccin](../../themes/catppuccin/README.md),
start with Latte or Mocha:

```sh
go run ./cmd/prism --theme-dir themes/catppuccin --theme light
go run ./cmd/prism --theme-dir themes/catppuccin --theme dark
```

Press **F6** to switch palettes and **F5** to reload the selected theme directory.

## What smoke verifies

`--smoke-test` requires the selected backend to report a presented frame before and after the interaction sequence. A skipped frame is retried at roughly 16 ms intervals for up to five seconds per presentation wait. A window close, draw or synchronization error, or exhausted wait fails the command.

Between those frames, Prism dispatches synthetic events into the actual gallery using a fixed logical viewport and fallback text metrics. The sequence checks pointer activation and cancellation, keyboard focus and activation, editor composition and commit, choice and stepper state, sidebar collapse and navigation, tab selection, table order in both sort directions and row selection, palette switch, successful reload, and Reset. Reload reads the configured theme directory without editing it. The sequence checks that switch and reload retain the edited samples and navigation, and that Reset restores samples without changing the current page, sidebar expansion, or theme.

For checks without a display, use SDL's dummy driver with the renderer:

```sh
SDL_VIDEODRIVER=dummy go run ./cmd/prism --backend renderer --theme light --width 350 --height 420 --smoke-test
SDL_VIDEODRIVER=dummy go run ./cmd/prism --backend renderer --theme dark --width 960 --height 684 --smoke-test
```

Dummy runs check the renderer and gallery, not Vulkan, real window-system events, or physical display output. The synthetic events do not prove native mouse, keyboard, IME candidate positioning, resize, or window focus behavior. For native verification, run with `--backend gpu` without the dummy driver, then launch interactively (omit both one-shot flags) and try the following:

1. Expand and collapse **Gallery** and **Components**; switch pages with their leaves and the tabs. Resize below 660 px for glyph-only navigation and below 370 px for no sidebar; verify the tabs still work. In a short viewport, use the wheel or **Page Up/Page Down** to reveal clipped controls.
2. Release a button press outside the button to cancel it. Use **Tab** for focus and **Enter** or **Space** to activate a button. Type and commit with an OS IME in a focused editor; check candidate placement and that moving focus or leaving the window cancels uncommitted composition.
3. Set a checkbox, radio, or switch. Drag the slider, use **Left/Right** to step by one, **Home/End** to jump to 0 or 100, or use **−/+** to step by five. On **Data**, click a heading twice and confirm order reverses; click a row to select it.
4. Click **Light/Dark** or press **F6**; the edits should remain. For reload testing, copy `themes/prism` to a temporary directory, launch with `--theme-dir` pointing there, and edit a color in the active palette. Click **Reload** or press **F5**; expect the color to change without losing state. Try adding `.input { margin-top: 1px; }` to the inactive palette and reload again; expect a rejection on stderr and both previous palettes to remain available. **Reset** restores the sample defaults without switching theme or page.

## Themes and runtime boundaries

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
public `DataTable` when attached through [`widget.LoadFileTheme`](../../docs/styling.md#file-themes).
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

Prism owns its SDL window, gallery layout, hit testing, focus, and dispatch;
it does not run through the public [`weld.Run`](../../docs/runtime.md#run-a-public-one-window-app)
runtime. It reuses Weld's CSS, widget controls, and text editor for committed
text and IME, but its smoke test does not verify public runtime routing or
accessibility. Buttons, editors, and choice widgets can report clipped cell
bounds when bounds collection is enabled on the paint context. Prism does not
enable collection, connect to AT-SPI, or publish a gallery accessibility tree.
The public runtime offers opt-in accessibility separately. Prism also does not
support reverse Tab traversal because its SDL event abstraction does not expose
key modifiers.
