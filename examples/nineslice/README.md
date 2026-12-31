# Enamel / A Nine-Slice Study

Enamel is a small interactive specimen board for resizable image-backed controls. Its violet, mint, and copper finishes are drawn in Go: no downloaded images, brand artwork, or runtime asset files.

From the repository root:

```sh
go run ./examples/nineslice
```

Hover over **Test finish**, hold it down, then release to count one activation. Release outside to cancel instead. Tab to the button and press Enter to activate it from the keyboard. The gold CSS focus border clips the skin to a 7-unit inner radius. Without focus, the artwork defines the corners. Resize the window to watch the live control and the stretch specimen grow while their corners stay the same size.

A tiling compositor can assign less space than the requested minimum. Below 490 × 520 logical units, Enamel shows the live control without the sample panels.

- **Live control.** The app reads the retained `widget.Button`'s `StateMetadata` during layout and calls `SetSkin` before laying it out. Active takes precedence over hover; otherwise the button uses the rest skin. The button still handles pointer input, keyboard activation, and its own caption.
- **Source rows.** `sheet.go` rasterizes a single **211 × 177 px** RGBA sheet in memory. Three **211 × 59 px** `ui.Image.Region` views share the sheet. Each uses **44 left / 29 top / 44 right / 29 bottom** source-pixel insets and density **2**, so the logical borders are **22 horizontal / 14.5 vertical** per side.
- **Resize bench.** The three paint-only samples use the same rest skin via `DrawNineSlice`. The standard sample stays at **96 × 36** logical units. The **34 × 22** crop sample is smaller than the combined borders on both axes (**44 × 29**). Its center disappears; the four corners keep their outer edges and are clipped at their inner edges instead of being squeezed.

The stylesheet is embedded with `go:embed`. The headless tests exercise the real button through `ui.Router` and inspect the resulting paint commands; they open no window or desktop bus:

```sh
go test ./examples/nineslice
```
