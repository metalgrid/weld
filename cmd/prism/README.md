# Prism widget gallery

Run from the repository root with SDL3 and SDL_ttf available:

```sh
go run ./cmd/prism --backend auto --theme light
go run ./cmd/prism --backend gpu --theme dark --width 960 --height 684 --screenshot /tmp/prism-dark.png
go run ./cmd/prism --backend gpu --smoke-test
```

`gpu` requires the existing SDL hardware Vulkan backend; `auto` reports a startup fallback to `renderer`. Screenshots contain the client area at the drawable pixel size, which can differ from the logical window size on scaled displays. The smoke test presents a frame and runs pointer, keyboard, editor, selection, slider and theme-switch checks.

Click the **Light/Dark** control or press **F6** to switch palettes without resetting the samples. Click **Reload** or press **F5** to compile both palettes again. **Reset** only restores the sample values. **Tab** moves focus, **Enter** activates controls, and arrow keys change the slider or radio selection. Scroll a short viewport with the mouse wheel or **Page Up/Page Down**. Click table headings to sort and rows to select a sample.

The stylesheets are external. `--theme-dir` points to a trusted local directory containing `base.css`, `light.css`, and `dark.css`; the default is `themes/prism`. Reload uses Weld’s typed CSS compiler, not a browser or a second parser. The app supplies structure and reflow; the sheets supply colors, control sizes, type sizes, borders, radius and styling for control states. Surface parts use `::part(top)` for the gradient’s upper stop, `::part(highlight)` for the inner edge and `::part(shadow)` / `::part(glow)` for bounded soft effects (`height` is blur, `width` is spread, and `margin-top` is vertical offset). Track `::part(fill)` uses `color` and `background-color` as the upper and lower stops. An invalid edit keeps the previously published palettes, with a diagnostic on stderr.

The four action buttons and both editors use their full grid cells for drawing
and hit testing. Editor CSS padding adjusts the text viewport, not the hit
area. Prism rejects either palette if a button or editor state sets a nonzero
host `margin` or an outward host `shadow`. Zero margins and host shadows with
no outset are allowed. Use `::part(shadow)` or `::part(glow)` for effects that
extend beyond the cell without changing its layout or hit area.

These selectors and parts belong to the Prism app. Its CSS files are not a
portable palette for generic widgets; use the [public file-theme API](../../README.md#file-themes)
and its supported selectors and parts for those widgets.

This iteration uses native window management through SDL and the reusable Weld input editor for committed text and IME. It does not expose a Prism accessibility tree or reverse Tab traversal: the gallery’s custom control composition is not yet registered with the semantic bridge, and the SDL event abstraction does not expose key modifiers.
