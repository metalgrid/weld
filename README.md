# Weld

Weld is an experimental desktop UI toolkit for Go. This Linux demo uses an
internal SDL3 backend. There is no stable public runtime yet.

The demo keeps application state outside elements. It creates and registers the
element tree once in `demo.run`, then lays out and paints the retained tree in
`demo.frame` for each frame.

Future goals include a more general UI toolkit and a broader set of platforms
and rendering backends. Those goals are not implemented by this demo.

## Requirements

- Go 1.27.5 or newer.
- SDL3, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

The `purego-sdl3` binding uses dynamic loading and does not require cgo.
The SDL runtime libraries are still required.

## Run the experimental demo

```sh
go run ./cmd/demo
```

The default window is 1024x720 pixels. Use `-width` and `-height` for other
dimensions; for example, a compact demo can use:

```sh
go run ./cmd/demo -width=640 -height=480
```

Use `-theme=light` or `-theme=dark` to choose the initial theme for visual review.
Use `-screenshot=<path>` to render once and write a PNG directly from the
renderer, then exit. For example:

```sh
SDL_VIDEODRIVER=dummy go run ./cmd/demo -screenshot=/tmp/weld-demo.png
```

The demo has six tabs:

- **Buttons**: Button, RadioGroup, and Checkbox controls.
- **Collections**: scrollable List and collapsible Tree controls.
- **Inputs**: InputBox and PasswordBox controls.
- **Typography**: FontPicker, FontSizePicker, and a live preview.
- **Dropdowns**: Dropdowns with and without search, plus a runtime theme switch.
- **Gallery**: Slider, Switch, ProgressBar, DataTable, and icon usage.

Use the mouse wheel, PageUp, or PageDown to scroll collections.
Use the arrow keys to change tabs and picker selections.
The demo also includes reference-style chrome with a title bar, toolbar, sidebar, and status bar.

Run a headless smoke test with:

```sh
SDL_VIDEODRIVER=dummy go run ./cmd/demo --smoke-test
```

## Packages

- `ui` defines elements, geometry, spacing, grid layout, scroll state, paint commands, input routing, interaction state, and bounded stylesheets.
- `ui/widget` provides buttons, collections, tabs, input boxes, password boxes, typography controls, dropdowns, sliders, switches, progress bars, data tables, reference chrome, and a bounded style resolver.
- `internal/icons` embeds the icon font, license, and named glyph catalog.
- `internal/sdl3` isolates SDL3 window, event, renderer, image, and font calls.

## Reference gallery

The demo includes a title bar, toolbar, sidebar, tab strip, status bar, and gallery content.
`prism-icons` is the internal name for the bundled Font Awesome Free 6.7.2 Solid
font, not a separate font. The font provides toolbar and window-control glyphs. Its
[license and attribution](internal/icons/LICENSE.txt) are retained.
Slider, Switch, ProgressBar, and DataTable controls are included in the widget set.

## Bounded CSS

Pass a parsed stylesheet through `ui.LayoutContext.StyleSheet`.
The resolver supports ID, class, type, and interaction-state selectors.
It supports only the existing `widget.Style` properties.
Full browser CSS is not supported.

```go
sheet, err := ui.ParseStyleSheet(`button { padding: 10; }`)
if err != nil {
	// Handle the error.
}
context := &ui.LayoutContext{StyleSheet: sheet}
```

In Weld's typed CSS compiler, `indicator-size` follows the same length rules as
`gap`: a single finite, nonnegative number, either unitless (pixels) or with a
`px` suffix. The compiler validates the value after resolving `var()`.
The canonical length slot is `indicator-size`; an explicit zero is distinct
from an absent declaration. Changing, adding, or removing the compiled value
invalidates measurement, paint, and semantic bounds.

## Prism themes

Use `widget.PrismLight` or `widget.PrismDark` with `widget.ThemeState`.
Call `ThemeState.SetTheme` to replace the active theme at runtime.
Call `ThemeState.LayoutContext` for each layout so reused elements receive the new stylesheet.

The themes support rounded corners, two-stop linear gradients, and outward soft shadows.
Full browser CSS and other renderer effects are not supported.

The default font is embedded Go Regular.
Set `widget.Style.FontPath` to use a custom TrueType font.
Set `widget.Style.Background` to use a nine-slice background image.

## Verify

```sh
go test ./...
go vet ./...
go build ./cmd/demo
```

The tests use Ginkgo and Gomega.
The SDL tests use the dummy video driver.
