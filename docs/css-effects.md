# Effects in widget file themes

[`widget.LoadFileTheme`](styling.md#file-themes) accepts these declarations on
widget hosts. The effects are visible only where the widget paints them.

```css
:root { --ink: #1c2b4a20; }
button {
  border-radius: 12px;
  gradient: linear-gradient(to bottom, #ffffffff, #bed7faff);
  shadow: 0 4 6 1 var(--ink);
}
```

- **`gradient`** takes two colors and either `to bottom` (top to bottom) or
  `to right` (left to right). The direction is required. Both stops use the
  standard file-theme color syntax: `#rgb`, `#rgba`, `#rrggbb`, `#rrggbbaa`, or
  `transparent`. Stop positions and other directions are not supported.
- **`shadow`** takes X offset, Y offset, blur, spread, and a color, in that
  order. The four lengths are in pixels, with an optional `px` suffix. Each
  offset can be negative and must be between −128 and 128. Blur and spread
  must each be between 0 and 64. The shadow inherits the painted fill radius.
- **`shadow-color`** uses the same color syntax. The color in `shadow` and a
  separate `shadow-color` declaration compete for the same slot: higher
  specificity wins, or the later declaration at equal specificity. Setting
  `shadow-color` alone does not create shadow geometry.

Missing declarations preserve the widget's constructor defaults. Use
`gradient: none` or `shadow: none` to clear the corresponding effect, including
an effect set by the constructor. `shadow: none` clears only the geometry, not
its separately cascaded color.

The strict compiler does not accept `background-gradient`, `box-shadow`, or
`shadow-radius`. See the [migration guide](styling-migration.md#rewrite-legacy-declarations)
for conversion and typed alternatives. Nine-slice images supplied by Go take
precedence over gradients where the widget paints a background image.

The compiler expands `var()` before it checks effect values. A bad declaration
in either palette rejects the load or reload, even if the palette is inactive.
Changes to host shadow geometry affect the space reserved around a widget;
changing only its color or gradient does not affect that layout space.

<a id="button-surface-parts"></a>

## Surface parts

A file-themed Button, InputBox, PasswordBox, Checkbox, standalone Radio,
Switch, or ProgressBar can add these optional layers. Checkbox and Radio
apply them to the indicator. Switch and ProgressBar apply them to the track.
Put a state selector on the host, for example `switch:focus::part(glow)`.

- `::part(top)` uses `background-color` as the top stop of a vertical gradient;
  the underlying surface fill is the bottom stop. Switch can override that
  fill with the background of `::part(track)`.
- `::part(highlight)` uses `background-color` for an inner top rim and `height`
  for its thickness (default 1 pixel).
- `::part(shadow)` and `::part(glow)` use `background-color` for their color,
  `height` for blur (default 4 pixels), `width` for spread (default 0), and
  `margin-top` for Y offset (default 0). Blur and spread are capped at 64
  pixels and offset at 128. These effects do not reserve layout space, unlike
  the host's `shadow`. They can extend past the border box. If the widget
  inherits a paint clip (for example, from a scroll viewport), each decorative
  shadow or glow is drawn only if its full bounds fit inside that clip.
  This does not change the host shadow's layout or clip expansion.

Layers are drawn in order: host shadow, part shadow, glow, border, inner fill,
and highlight. An image from the Go style takes precedence over either
gradient. Otherwise a declared top stop takes precedence over the host
`gradient`, and an absent top stop lets the host's usual fill apply. An
explicit transparent top color still defines a gradient stop; a missing or
transparent shadow, glow, or highlight color emits no corresponding layer.
Only ProgressBar uses `::part(fill)` here. Its `color` and `background-color`
are the top and bottom stops for the range's vertical gradient. A single
stop paints a solid when visible. A named `::part(range)` background overrides
both stops, and a named `::part(track)` background similarly overrides the
track's interior rather than just changing its bottom stop. Transparent named
fills suppress the interior or range fill without suppressing separate effects.

`::part(mark)` is not a surface layer. InputBox uses it for committed and preedit
selection fills, PasswordBox for masked selection, Checkbox for the check icon, Radio for the selected dot, and
Switch for the thumb's fill and inset. See [file themes](styling.md#file-themes).
