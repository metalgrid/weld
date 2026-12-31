# Stillwater Station

A fictional alpine field station rendered with Weld’s public API. The landscape and three portraits are original vector drawings built with `ui.PaintContext`; there are no image assets to download. Selecting a portrait only changes the preview. There is no sign-in, account storage, or connection to Waylight.

From the Weld repository root, with the usual Weld runtime requirements:

```sh
go run ./examples/customstyles -backend=gpu
go run ./examples/customstyles -backend=renderer -light
go test ./examples/customstyles
```

The example starts in Night unless you pass `-light`. The clock shows local time and updates on minute boundaries. Click a portrait, or use Tab / Shift+Tab to move focus and Space or Enter to select it. The selection border and check mark stay visible when focus moves away. The **Switch to Day / Night** button works with a click or Enter. Narrow windows center the panel; wider windows reveal the scene's title and coordinates.

## One theme for both kinds of drawing

- [`theme/base.css`](theme/base.css) defines the shapes, dimensions, and selectors. [`theme/light.css`](theme/light.css) and [`theme/dark.css`](theme/dark.css) supply the brushes for the wallpaper, glass, portrait illustrations, and retained controls.
- `widget.ThemeOptions.LoadThemeFS` loads all three embedded stylesheets once. It attaches the theme to the real retained labels and button, and registers the wallpaper, glass panel, and portrait drawings independently of widgets.
- Each layout captures one `FileTheme.Styles()` snapshot. `Lookup` resolves custom hosts and `Part` resolves layers such as the divider or portrait ring. The portrait combines Weld’s hover, focus, and press metadata with its own selection state. For example, `portrait:selected:focus::part(ring)` styles the outer ring without changing the card’s hit bounds.
- `SetDark` changes the compiled variant for the custom drawings and retained widgets together. This does not read CSS during layout or paint, and Go code never chooses a display color based on the palette.

For a visual check, try both backends: toggle the palette, focus and press each portrait, then release over a different card to confirm it does not select. The headless tests verify the resulting paint commands, routing, and accessibility metadata without opening a window.
