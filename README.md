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
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/api/README.md">API reference</a> ·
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

Weld is an experimental desktop UI toolkit for Linux. It uses SDL3 and
prefers Vulkan for GPU acceleration.

Combine retained widgets with immediate-mode drawing in the same window.
For example, build a toolbar once and draw a custom chart each time its data
changes. Weld handles layout and input for the widget tree.

Weld reads a subset of CSS directly. Edit and reload both palettes while
your app runs. If a reload fails, Weld keeps the last working theme.

## Quick start

You need:

- Go 1.27.5 or newer.
- SDL3 3.4+, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

From the repository root, run one of these commands:

```sh
go run ./cmd/prism           # Explore the widget gallery
go run ./examples/onewindow  # Start with a single window
go run ./examples/multiwindow # Open two independent counters
go run ./examples/splitbill  # Try a complete bill splitter
go run ./examples/progress   # Report progress from a worker
go run ./examples/drawing    # Draw a tide chart and a flow diagram
go run ./examples/transitions # Try paint transitions and reduced motion
go run ./examples/keyframes  # Try CSS keyframe sequences
go run ./examples/nineslice   # Resize a button with three sprite skins
go run ./examples/customstyles # Style custom drawing and widgets with one CSS theme
go run ./examples/desktop    # Try nested dialogs and anchored help
go run ./examples/branding   # Try window icons and custom cursors
go run ./examples/tray       # Reopen a window from a Linux system tray
go run ./examples/notifications  # Send, replace and dismiss Linux notifications
```

In [Prism](cmd/prism/README.md), press **F6** to switch palettes.
Edit [the theme files](themes/prism) and press **F5** to reload them.
For [Catppuccin Latte and Mocha](themes/catppuccin/README.md), run
`go run ./cmd/prism --theme-dir themes/catppuccin`.

Prism tries Vulkan first. If GPU startup fails, Prism reports the reason and
uses the SDL renderer. Run `go run ./cmd/prism --backend gpu` to require Vulkan.

## Documentation

- **[Public API](docs/api/README.md):** [weld](docs/api/weld.md) · [ui](docs/api/ui.md) · [widget](docs/api/widget.md)
- **Applications:** [Window lifecycle and input](docs/runtime.md) · [Linux accessibility](docs/accessibility.md)
- **Design:** [Layout](docs/layout.md) · [Drawing](docs/drawing.md) · [Images](docs/images.md) · [Fonts](docs/fonts.md) · [CSS and widget parts](docs/styling.md) · [Gradients and shadows](docs/css-effects.md)
- **Examples:** [OneWindow source](examples/onewindow/main.go) · [Multiwindow](examples/multiwindow/README.md) · [SplitBill](examples/splitbill/README.md) · [Progress](examples/progress/README.md) · [Harbor Signal](examples/drawing/README.md) · [Demo](cmd/demo/README.md)
- **Development:** [Style migration](docs/styling-migration.md) · [Performance measurements](docs/runtime-measurement.md) · [Linux packaging](docs/linux-packaging.md)

## License

[Apache License 2.0](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
