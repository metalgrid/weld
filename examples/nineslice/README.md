# Enamel / A Nine-Slice Study

Enamel is a small interactive specimen board for resizable image-backed controls. Its violet, mint, and copper finishes are drawn in Go: no downloaded images, brand artwork, or runtime asset files.

From the repository root:

```sh
go run ./examples/nineslice
```

Hover over **Test finish**, hold it down, then release to count one activation. Release outside to cancel instead. Tab to the button and press Enter to activate it from the keyboard. The gold CSS focus border clips the skin to a 7-unit inner radius. Without focus, the artwork defines the corners. Resize the window to watch the live control and the stretch specimen grow while their corners stay the same size.

Use **Caption** and **Icon** to preview Go Regular, Go Mono, Go Bold, or Go Italic independently.
Choose **Theme default** to restore one face. Use Tab to focus a selector, Enter to open it, and the arrow keys to move.
Press Enter to select or Escape to cancel. Enamel keeps previews in memory and never writes to the theme files.

A tiling compositor can assign less space than the requested minimum. Below 490 × 520 logical units, Enamel shows the live control without the sample panels.

- **Live control.** CSS chooses from the registered `rest`, `hover`, and `pressed` skins using `background-image: skin("name")`. Active takes precedence over hover, and a disabled button uses `background-image: none`. The button still owns its hit box, focus, and activation. Go supplies the lozenge glyph with `SetIcon`; `button::part(label)` and `button::part(icon)` independently select the registered `caption` (Go Regular) and `icon` (Go Mono) faces with `font-family`. The icon does not change the accessible name.
- **Source rows.** `sheet.go` rasterizes a single **211 × 177 px** RGBA sheet in memory. Three **211 × 59 px** `ui.Image.Region` views share the sheet. Each uses **44 left / 29 top / 44 right / 29 bottom** source-pixel insets and density **2**, so the logical borders are **22 horizontal / 14.5 vertical** per side.
- **Resize bench.** The three paint-only samples use the same rest skin via `DrawNineSlice`. The standard sample stays at **96 × 36** logical units. The **34 × 22** crop sample is smaller than the combined borders on both axes (**44 × 29**). Its center disappears; the four corners keep their outer edges and are clipped at their inner edges instead of being squeezed.

## Editing the theme

The default theme is embedded. To edit a local copy, pass a trusted directory containing both `studio.css` and `fixed.css`:

```sh
go run ./examples/nineslice -theme-dir ./examples/nineslice/theme
```

Press **F5** to reload after editing. A successful reload resets both selectors to **Theme default**. There is no polling. A failed reload reports an error to stderr and keeps the previous theme, focus, and activation count. Stylesheets select registered names only; they do not load images or fonts from disk.

## Tests and font notices

The headless tests route real button events, reload a temporary CSS theme, and inspect paint commands. They open no window or desktop bus:

```sh
go test ./examples/nineslice
```

The Go Regular, Go Mono, Go Bold, and Go Italic data come from the existing `golang.org/x/image/font/gofont` packages. No font files are copied into the example. For a binary distribution, include the Bigelow & Holmes font notice and license in [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md), along with the other notices applicable to the binary.
