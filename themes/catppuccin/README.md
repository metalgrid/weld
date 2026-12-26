# Catppuccin for Prism

A CSS-only alternative for the [Prism widget gallery](../../cmd/prism/README.md).
Latte and Mocha share the gallery geometry and interaction styles in `base.css`.
Mauve marks primary actions and selection, while a solid focus rim stays visible
without glow. Teal distinguishes progress from the slider, and status text and
icons distinguish ready, syncing, paused, and error.

From the repository root:

```sh
go run ./cmd/prism --theme-dir themes/catppuccin --theme light  # Latte
go run ./cmd/prism --theme-dir themes/catppuccin --theme dark   # Mocha
```

Use **Light/Dark** or **F6** to switch palettes, and **Reload** or **F5** to
reload local CSS. For a headless check, add `--backend renderer --smoke-test` and
set `SDL_VIDEODRIVER=dummy`.

The palette files also include color-only rules for DataTable, List, Tree,
Dropdown, and RadioGroup. To use those with `widget.LoadFileTheme` outside
Prism, supply an empty or app-specific base instead of the gallery's `base.css`:
Weld requires every variable-dependent rule to match a registered target.

## Attribution

Palette values come from [Catppuccin Palette v1.8.0](https://github.com/catppuccin/palette/releases/tag/v1.8.0),
[`palette.json` at revision `07d02aa`](https://github.com/catppuccin/palette/blob/07d02aa110ef9eb7e7427afca5c73ba9cf7f8ebd/palette.json).
The official swatches are unchanged; separate role tokens add state tints and
contrast-adjusted colors where needed. Catppuccin is copyright © 2021
Catppuccin and is distributed under the [MIT License](LICENSE), reproduced
verbatim from the same upstream revision.
