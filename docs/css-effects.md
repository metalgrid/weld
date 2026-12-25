# Effects in widget file themes

[`widget.LoadFileTheme`](../README.md#file-themes) accepts these declarations on
widget hosts. The effects are visible only where the widget paints them; they
do not configure the Prism gallery's private surface parts.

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
Changes to shadow geometry affect the space reserved around a widget; changing
only its color or gradient requires repainting but not remeasurement.
