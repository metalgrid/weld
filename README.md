<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/weld-dark.svg">
    <img alt="Weld" src="docs/assets/weld-light.svg" width="360">
  </picture>
</p>

<p align="center">
  <strong>Go straight to the GPU.</strong><br>
  Native desktop UI for Go. CSS themes without a WebView.
</p>

<p align="center">
  <a href="#built-with-weld">Built with Weld</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/api/README.md">API reference</a> ·
  <a href="docs/runtime.md">Application guide</a> ·
  <a href="docs/styling.md">Widget styles</a> ·
  <a href="#examples">Examples</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/prism-dark.png">
    <img alt="Prism gallery with buttons, text fields, a slider and a file table" src="docs/assets/prism-light.png" width="680">
  </picture>
</p>

Weld is an experimental desktop UI toolkit for Linux. It uses SDL3 and
prefers Vulkan for GPU acceleration.

Combine retained widgets with immediate-mode drawing in the same window.
For example, build a toolbar once and draw a custom chart each time its data
changes. Weld handles layout and input for the widget tree.

Weld reads a subset of CSS directly. Edit and reload both palettes while
your app runs. If a reload fails, Weld keeps the last working theme.

## Built with Weld

[Waylight](https://github.com/metalgrid/waylight) uses Weld for its Wayland
login greeter and theme browser. You can preview the login screen with sample
accounts and try themes from the [public catalog](https://github.com/metalgrid/waylight-themes)
without changing your system’s login screen.

[MXL Linux Launcher](https://github.com/metalgrid/mxl-linux-launcher) uses Weld
for its setup wizard, update controls and news feed. It helps you install,
update and launch Median XL, a Diablo II mod, on Linux.

## Quick start

You need:

- Go 1.27.5 or newer.
- SDL3 3.4+, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

From the repository root, start the [OneWindow example](examples/onewindow/main.go):

```sh
go run ./examples/onewindow
```

For a tour of the controls and themes, run `go run ./cmd/prism`.

In [Prism](cmd/prism/README.md), press **F6** to switch palettes.
Edit [the theme files](themes/prism) and press **F5** to reload them.
For [Catppuccin Latte and Mocha](themes/catppuccin/README.md), run
`go run ./cmd/prism --theme-dir themes/catppuccin`.

Prism tries Vulkan first. If GPU startup fails, Prism reports the reason and
uses the SDL renderer. Run `go run ./cmd/prism --backend gpu` to require Vulkan.

## Examples

Run `go run ./examples/<name>` from the repository root.
For example, `go run ./examples/databrowser` opens a table with 100,000 synthetic records.

| Task | Examples |
| --- | --- |
| Build an application | [onewindow](examples/onewindow/main.go) · [splitbill](examples/splitbill/README.md) · [multiwindow](examples/multiwindow/README.md) |
| Update and edit data | [progress](examples/progress/README.md) · [databrowser](examples/databrowser/README.md) |
| Draw and style controls | [drawing](examples/drawing/README.md) · [customstyles](examples/customstyles/README.md) · [nineslice](examples/nineslice/README.md) |
| Animate paint and images | [transitions](examples/transitions/README.md) · [keyframes](examples/keyframes/README.md) · [animatedimage](examples/animatedimage/README.md) |
| Add dialogs, menus and drag and drop | [desktop](examples/desktop/README.md) · [dragdrop](examples/dragdrop/README.md) |
| Integrate with the desktop | [branding](examples/branding/README.md) · [tray](examples/tray/README.md) · [notifications](examples/notifications/README.md) |

The tray example registers a desktop item. The notifications example sends a real notification when you select **Send**.

## Documentation

- **[Public API](docs/api/README.md):** [weld](docs/api/weld.md) · [ui](docs/api/ui.md) · [widget](docs/api/widget.md)
- **Applications:** [Window lifecycle and input](docs/runtime.md) · [Linux accessibility](docs/accessibility.md) · [Layout](docs/layout.md)
- **Styling:** [CSS and widget parts](docs/styling.md) · [Gradients and shadows](docs/css-effects.md) · [Style migration](docs/styling-migration.md)
- **Graphics:** [Drawing](docs/drawing.md) · [Images and animation](docs/images.md) · [Fonts](docs/fonts.md)
- **Development:** [Demo gallery](cmd/demo/README.md) · [Performance measurements](docs/runtime-measurement.md) · [Linux packaging](docs/linux-packaging.md)

## License

[Apache License 2.0](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
