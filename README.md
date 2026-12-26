<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/weld-dark.svg">
    <img alt="Weld" src="docs/assets/weld-light.svg" width="360">
  </picture>
</p>

<p align="center">
  <strong>Build desktop apps in Go. Style them with CSS.</strong>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/runtime.md">Application guide</a> ·
  <a href="docs/styling.md">Widget styles</a> ·
  <a href="examples/splitbill/README.md">Sample app</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/prism-dark.png">
    <img alt="Prism gallery with buttons, text fields, a slider and a file table" src="docs/assets/prism-light.png" width="680">
  </picture>
</p>

Weld is an experimental desktop UI toolkit for Go on Linux. Build a widget
tree once and update it from Go callbacks. Edit the CSS files and reload
both palettes without restarting the app. If a reload fails, Weld keeps the
last working theme.

## Quick start

You need:

- Go 1.27.5 or newer.
- SDL3 3.4+, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

From the repository root, run one of these commands:

```sh
go run ./cmd/prism           # Explore the widget gallery
go run ./examples/onewindow  # Start with a single window
go run ./examples/splitbill  # Try a complete bill splitter
```

In [Prism](cmd/prism/README.md), press **F6** to switch palettes.
Edit [the theme files](themes/prism) and press **F5** to reload them.

Prism tries Vulkan first. If GPU startup fails, Prism reports the reason and
uses the SDL renderer. Run `go run ./cmd/prism --backend gpu` to require Vulkan.

## Documentation

- **Applications:** [Window lifecycle and input](docs/runtime.md) · [Linux accessibility](docs/accessibility.md)
- **Design:** [Layout](docs/layout.md) · [CSS and widget parts](docs/styling.md) · [Gradients and shadows](docs/css-effects.md)
- **Examples:** [OneWindow source](examples/onewindow/main.go) · [SplitBill](examples/splitbill/README.md) · [Demo](cmd/demo/README.md)
- **Development:** [Style migration](docs/styling-migration.md) · [Performance measurements](docs/runtime-measurement.md) · [Linux packaging](docs/linux-packaging.md)

## License

[Apache License 2.0](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
