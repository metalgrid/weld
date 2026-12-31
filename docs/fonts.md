# Application fonts

Load a trusted font once. Give the face a name in each window that uses it.
Both backends use that name for measurement, shaping and drawing.

```go
// assets can be an embed.FS or another trusted fs.FS.
body, err := ui.LoadFontFS(assets, "fonts/body.ttf")
if err != nil {
    return err
}
symbols, err := ui.LoadFontFS(assets, "fonts/symbols.otf")
if err != nil {
    return err
}
opts.Fonts = map[string]ui.Font{"body": body, "symbols": symbols}

style := widget.DefaultStyle()
style.FontPath = "body"
button := widget.NewButton("save", "Save", style, nil)
button.SetIcon("symbols", '\ue001') // Use a glyph that the symbols face supplies.
```

Pass `opts` to `weld.Run` or `app.NewWindow`. Each window copies its name map before renderer startup.
You can change the map after window creation without changing that window. Do not write to it during creation.
Two windows can use different faces under the same name. The runtime shares no global registry.

## Names and migration

`FontPath` now means a name, not a local file path. The SDL renderer no longer opens unknown names as files.
For host files, use `ui.LoadFontFS(os.DirFS(dir), "body.ttf")` and register the result.
Use trusted directories only. `os.DirFS` follows symbolic links. Use `os.Root.FS()` for confinement.

- Reserve `""` and `"go-regular"` for Go Regular, `"go-mono"` for Go Mono, and `"prism-icons"` for the embedded icon face.
- Names are case-sensitive UTF-8. Blank names, slashes, backslashes, colons and NUL are invalid.
- Use the same names in `widget.Style.FontPath`, `ui.PaintCommand.FontPath`, `MeasureText`, `ShapeText` and `Button.SetIcon`.
- Unknown names cause errors. A missing glyph uses the selected face's missing-glyph behavior. Weld does not search for another face.
- CSS can select [one registered face](styling.md#registered-fonts-and-skins) and set supported font sizes. It cannot load a font.

## Limits and ownership

`ui.LoadFontFS` reads one standalone TTF or OTF file and closes it. It does not retain the file system.
The loader uses Go’s `sfnt` parser for TrueType and CFF1. For CFF2, it checks the container and header only. It rejects collections and unsupported formats.
It does not check every glyph or guarantee that the native renderer can use the face. Use only trusted fonts.
The GPU accepts alpha glyphs only. It rejects color and signed distance field glyphs without closing the shared device.
Check the license before you distribute a font.

- `ui.FontLimits{MaxBytes: 32 << 20}` as the third loader argument raises the default 16 MiB file limit to 32 MiB.
- `opts.FontBytes = 128 << 20` raises the default 64 MiB per-window limit to 128 MiB.
- Zero selects the default. Negative limits and zero-value `ui.Font` entries are invalid.
- The window counts identical registered data once, even under several names. Different files at the same path do not share an identity.
- These limits exclude parsing, native glyph caches and GPU atlas memory. The GPU permits up to 16 visible face and size combinations per frame, at 6–512 physical pixels inclusive. The range is checked after vertical drawable scaling, before rounding to the nearest 1/64 pixel. For example, 100 logical units at 4× requests a 400 px font.

The window retains the registered font data and closes its native fonts on teardown. Application handles remain valid for other windows.
