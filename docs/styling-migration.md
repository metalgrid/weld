# Migrate from legacy styling

The legacy styling API was removed. Use [`widget.LoadFileTheme`](styling.md#file-themes)
for external CSS, or [typed Go styles](styling.md#typed-defaults-and-explicit-layout)
when you do not need CSS. There is no compatibility parser or inline cascade.

| Removed API | Replacement |
| --- | --- |
| `ui.StyleSheet`, `ui.ParseStyleSheet`, `ui.StyleDeclarations`, and stylesheet `Resolve`/`Validate` | Move declarations into trusted local `base.css`, `light.css`, and `dark.css`. Call `widget.LoadFileTheme` with the three paths and the widgets to attach. |
| `ui.LayoutContext.StyleSheet` and `(*ui.LayoutContext).ResolveStyle` | Pass the ordinary layout context without a stylesheet. Attached widgets resolve their file theme during `Layout`; unattached widgets use typed defaults. |
| `ui.InlineStyleProvider`, `ui.ValidateInlineStyle`, widget `InlineStyle` and `SetInlineStyle` | Move declarations to an external ID or class rule (normal cascade precedence), use typed constructor defaults, or pass a complete per-call override to `LayoutResolved`. No rule has the old automatic inline precedence. |
| `widget.Theme`, `ThemeState`, `NewTheme`, `NewThemeWithPalette`, `NewThemeState`, and their methods | Retain the `*widget.FileTheme` from `LoadFileTheme`. Use `SetDark` to switch palettes and `Reload` to reread all three files and validate both palettes while keeping the active mode. A rejected reload preserves both working palettes. |
| `widget.Palette`, `PrismLight`/`PrismDark`, `PrismLightTheme`/`PrismDarkTheme`, and `PrismLightPalette`/`PrismDarkPalette` | Use your own light/dark CSS tokens or Go style values. There is no built-in drop-in Prism palette or promise of Prism gallery parity for generic widgets. [`cmd/prism`](../cmd/prism/README.md) is a separate gallery with its own styling and composition. |

Keep widget IDs, `ui.StyleMetadata`, `ui.StyleMetadataProvider`, and
`SetStyleClasses`. Set classes before loading: `Reload` reuses the registration
snapshot. Custom elements do not become attachable by implementing the metadata
interface.

## Rewrite legacy declarations

| Old syntax | Supported alternative and limits |
| --- | --- |
| `background` and `background-path`; `background-slice` and its side longhands (`background-slice-top`, `background-slice-right`, `background-slice-bottom`, `background-slice-left`) | For buttons, use [background-image](styling.md#registered-fonts-and-skins) with a registered skin or `none`. CSS cannot open an image path. Set `widget.Style.Background` to `&ui.NineTile{Path: path, Slice: edges}` with `ui.Edges`, or to `nil` to remove it. On widgets that paint the image, it takes precedence over the gradient and solid fill. Use `background-color` for a CSS solid fill once competing images and gradients are cleared. To replace `background: none`, clear the image in Go and use `gradient: none` if needed. |
| `font-path` or `font-path: none` | Set a [registered font name](fonts.md) in `widget.Style.FontPath`; use an empty string for embedded Go Regular. CSS can select a single registered face with `font-family: "body"` but cannot load a font or use a family list. |
| `box-shadow`, `shadow-radius`, or the old flexible `shadow` arguments | Use `shadow: X Y blur spread color` in that order, or `shadow: none`. Supply all four lengths and a color; CSS inherits the fill radius and has no separate radius. Use typed `Style.Shadow` (`*ui.Shadow`) and `Style.ShadowColor` for an explicit radius and color. See the [effect limits](css-effects.md). |
| `background-gradient`, bare comma-separated stops, or a gradient with no direction or a hyphenated direction | Use `gradient: linear-gradient(to bottom, #fff, #bed7fa)` (or `to right`), or `gradient: none`. CSS requires exactly two stops and one of those two directions, with no positions or angle. Typed `Style.Gradient` (`*ui.Gradient`) has the same two-stop, two-direction model. |
| Named colors such as `white`, `black`, `red`, `green`, or `blue` | Use `#rgb`, `#rgba`, `#rrggbb`, `#rrggbbaa`, or `transparent`. `text-color` and `item-gap` remain aliases for `color` and `gap`. |

Both backends now reject font file paths. Use `ui.LoadFontFS` and register the face in `weld.Options.Fonts`.
Use [Button.SetSkin](images.md#nine-slice-skins) for nine-slice sprites on both backends.
For legacy file-based `ui.NineTile` paint, set `Backend: weld.BackendRenderer` in `weld.Options`. `BackendAuto` falls back
only on startup failure, not on unsupported paint.

Start with `widget.DefaultStyle()` for typed defaults. Set assets before attaching
CSS, or make a one-call override with `LayoutResolved` when you control layout.
For example, with the public `ui` and `ui/widget` packages imported, use an
attached button's current host style with a different font size:

```go
func layoutButtonPreview(theme *widget.FileTheme, button *widget.Button, ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
	style, err := theme.HostStyle(button)
	if err != nil {
		return ui.Size{}, err
	}
	style.FontSize = 24
	return button.LayoutResolved(ctx, bounds, style)
}
```

Call this on the UI thread. `HostStyle` does not include named parts, and the
next ordinary `Layout` uses the attachment again. For a permanent default, set
fields on a `widget.Style` before passing it to the constructor instead.
