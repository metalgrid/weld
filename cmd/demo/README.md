# Demo theme

From the repository root, open Gallery with:

```sh
go run ./cmd/demo --tab gallery --theme dark
```

The demo reads `base.css`, `light.css`, and `dark.css` from `themes/demo` by
default (`../../themes/demo` when running from `cmd/demo`). Use `--theme-dir`
to load the three files from a different directory. An invalid explicit path
is an error, not a request to use the defaults.

One [`widget.LoadFileTheme`](../../README.md#file-themes) attachment set covers
the shell, Tabs bar, and controls on all six tabs. Use
the widget type or its existing ID (for example, `button.primary`, `#input`,
`#tabs`, or `#chrome-title`) to target a widget. The Dropdown search field
and RadioGroup options follow their parent control's style; they aren't
separate CSS targets. Layout containers aren't CSS targets either.

- `#demo-window` supplies the window's `background-color`. The clear is
  always opaque and falls back to `#181c24` when the custom CSS omits it.
- The sidebar uses its normal `#chrome-*` label selectors at 800 px and
  wider. Below 800 px it uses precompiled `label.compact-sidebar` hosts.
  To override an individual compact label, append `-compact` to its selector
  (for example, `#chrome-layouts-compact`). Routing IDs do not change, and
  resizing does not read or recompile CSS.
- The title bar and toolbar icons keep their embedded icon font.
- `font-picker#font` and `font-size-picker#size` style the Typography picker
  hosts. Host `color` and `font-size` apply to both the selected caption and
  its `v` marker, using the control's constructor font face. The pickers cycle
  their options in place; there is no popup or separately styleable caption,
  marker, or option. The hosts support uniform padding, margins, and surface
  styling, but do not use CSS width, height, border strokes, or text alignment.
  Narrow layouts clip the text without fitting or ellipsizing it.
- `#preview` styles the Typography preview separately. The live picker values
  override the preview's font face and size (including any CSS `font-size`)
  for that frame without changing the theme defaults.

Press **F5** after editing the files. Reload validates both palettes, preserves
the current light/dark selection, and does not reset control state or focus.
A rejected reload is reported to stderr and keeps both last working palettes.
The **Switch theme** button on the Dropdowns tab switches palettes without
rereading the files.

Shadows reserve their own layout space; no extra margins are needed.

Historical migration note: the default Demo CSS matched the Demo's previous
light and dark colors, gradients, shadows, and geometry. That comparison was
for this app, not for the Prism gallery or generic widgets.
