# Images

Load an image once. Keep the `ui.Image` value for later frames and windows.
The zero value is invalid. The constructors return an error without a partial image.

```go
//go:embed assets/*.png
var assets embed.FS

func logo() (*widget.Image, error) {
    sheet, err := ui.LoadImageFS(assets, "assets/icons.png")
    if err != nil {
        return nil, err
    }
    icon, err := sheet.Region(image.Rect(32, 0, 64, 32))
    if err != nil {
        return nil, err
    }
    return widget.NewImage("logo", icon), nil
}
```

Import `embed`, `image`, `github.com/metalgrid/weld/ui` and `github.com/metalgrid/weld/ui/widget`.
`LoadImageFS` accepts trusted PNG and static WebP data. It checks the signature, not the extension.
Use the [same file name rules as embedded CSS](styling.md#file-themes). Weld closes the file and does not retain the file system.
The application controls access. Use only a trusted source that opens regular files without blocking indefinitely.

`ui.NewImage(rgba)` copies the visible pixels from a Go `*image.RGBA`.
Every color channel must be less than or equal to alpha. Padded rows and nonzero origins are valid.
Do not change the input during the copy. Later changes to the input do not change the image.

`img.Size()` gives the visible size in pixels. `img.Region(rect)` uses integer coordinates relative to the current view.
The minimum corner is inclusive. The maximum corner is exclusive. Empty or out-of-range rectangles return an error.
All views share the complete source buffer. A small crop keeps the entire image alive.

## Layout and drawing

`widget.NewImage(id, img)` creates a noninteractive widget. Its preferred size uses one logical unit per source pixel.
Layout constrains each axis and then fits the image inside that box. The default is centered `widget.ImageContain`.

- `SetFit(widget.ImageContain)` shows the whole image and preserves its proportions.
- `SetFit(widget.ImageCover)` fills the box and clips overflow without distortion.
- `SetFit(widget.ImageStretch)` scales both axes independently.
- `SetAlignment(widget.ImageTopRight)` anchors the result. Choose the center, any corner, or the middle of any side.
- `SetFilter(ui.FilterNearest)` selects individual pixels. `ui.FilterLinear` is the default.
- `SetImage(next)` replaces the source. Load the replacement successfully before calling this method.

Setters take effect on the next successful layout. Update the widget on the UI thread.
The image does not supply an accessible name or a CSS selector. Provide a visible label for essential information.

For custom drawing, call `ctx.DrawImage(img, destination)` or `ctx.DrawImage(img, destination, ui.FilterNearest)`.
The destination is a local `ui.Rect` in logical units. Drawing scales the view to the whole destination.
The clip limits visibility without changing the mapping. Linear filtering does not sample neighboring atlas regions.
The method returns an error for an invalid source, destination or filter without adding a command.
Use keyed `ui.PaintCommand` literals. The new `Image` field changes the size of positional literals.

## Animated images

Load an animation once and give the immutable handle to one or more widgets.
Each widget has its own playback position; the application does not need a timer
or frame-selection code.

```go
//go:embed assets/orbit.gif
var assets embed.FS

func players() (ui.Element, error) {
    animation, err := ui.LoadAnimationFS(assets, "assets/orbit.gif")
    if err != nil {
        return nil, err
    }
    left := widget.NewAnimatedImage("left", animation)
    right := widget.NewAnimatedImage("right", animation)
    return ui.NewRow("players", left, right), nil
}
```

Import `embed`, `github.com/metalgrid/weld/ui`, and
`github.com/metalgrid/weld/ui/widget`. See the complete
[Motion study example](../examples/animatedimage/README.md) for accessible
controls and a reproducibly generated, original GIF.

Playback starts after the first visible presentation. The file's delays and loop
count apply by default; a completed animation holds its final frame. `Pause()`
holds the current position, `Play()` resumes or restarts after completion, and
`Stop()` rewinds and holds the first frame. `SetLoop(true)` overrides the file
to loop forever; `SetLoop(false)` stops at the end of the current pass.
`SetSpeed(rate)` returns an error unless the rate is positive and finite; 1 uses
the file timing. Fit, alignment and filter have the same choices as `Image`.
Update widgets on their window thread. An animated image is noninteractive and
does not supply an accessible name: provide visible context and accessible
buttons for essential controls.

Playback freezes while hidden or fully clipped and resumes with the remaining
frame time. With `weld.Options.ReducedMotion` or a successful queued
`Window.SetReducedMotion(true)` request, animated images show the first frame
and their clocks are suspended. Turning the preference off resumes eligible
playback; an explicitly paused or stopped widget remains paused or stopped.
`SetReducedMotion` queues a request and can return an admission error.

`LoadAnimationFS` detects GIF, animated WebP and APNG from content, not the
extension. It uses the same file-name and trusted filesystem rules as
`LoadImageFS` and closes the file. Static PNG and static WebP belong to
`LoadImageFS`; do not rely on an animation load silently falling back to a
still image. GIF Plain Text extensions are unsupported. For APNG, a default
image outside the animation is not a playback frame. Animated lossy WebP uses
video-range conversion, while static lossy WebP retains the existing static
image decoding behavior, so their colors can differ. Identical chroma
upsampling and ICC color management are not guaranteed.

The optional `ui.AnimationLimits` bounds encoded bytes (default 16 MiB), total
full-canvas RGBA frame bytes (64 MiB), and frame count (1024). Its default
minimum effective frame duration is 10 ms; shorter delays are raised to that
minimum. Zero selects each default and negative values are invalid. The decoded
budget does not include decoder working memory. Frame textures use the same
per-window `ImageCacheBytes` budget as static images; the animation limits are
not a GPU cache or total process memory limit. See [Limits and ownership](#limits-and-ownership).

## Nine-slice skins

Use [Enamel](../examples/nineslice/README.md) to compare three button states on one sprite sheet.
Both backends support `ui.NineSlice`. Construct the skins once, outside layout and paint.

```go
// Select the second row of a 211 × 177 sheet.
row, err := sheet.Region(image.Rect(0, 59, 211, 118))
if err != nil {
    return err
}
skin, err := ui.NewNineSlice(row, ui.SliceInsets{
    Left: 44, Top: 29, Right: 44, Bottom: 29,
}, 2)
if err != nil {
    return err
}
button.SetSkin(skin)
```

Insets count source pixels from the edges of the selected view.
They must be nonnegative and leave at least one center pixel on each axis.
Density must be finite and positive. It specifies source pixels per logical unit, independent of display scale.
Here the center is 123 × 1 source pixels. Each corner occupies 22 × 14.5 logical units.
Weld stretches the edges along one axis and the center along both. It does not repeat the pixels.

When opposite borders cannot fit, Weld omits the middle on that axis.
It keeps the original sampling scale and crops the inner edges in proportion to the border widths.
For example, a 20-unit box shows the outer 15 and 5 units of 30-unit and 10-unit borders.
A viewport clip never changes the mapping.

For custom paint, use `ctx.DrawNineSlice(skin, dst)` or pass `ui.FilterNearest` as the third argument.
The default is linear. As with `DrawImage`, an invalid draw returns an error without adding commands.
Each visible cell uses a region of the same cached image. The full sampling rectangle can exceed the cell.
Use `PaintCommand.Bounds()` for the cell extent before viewport clipping.

`Button.SetSkin` replaces the fill, gradient or file background on the next successful layout.
It preserves the caption, icon, border, shadows, decorative layers, size and input area.
The artwork maps to the full button. A visible CSS border clips the image to its interior.
The inner radius is the outer radius minus the border width, with a minimum of zero.
The clip follows the button, not the individual cells or the viewport.
Without a visible border, the artwork defines the corners.
Use [CSS state rules](styling.md#registered-fonts-and-skins) to select a registered skin, or set it in Go before layout.
Use `button.SetSkin(ui.NineSlice{})` to remove the Go override. A CSS declaration takes precedence.

## Limits and ownership

The default encoded limit is 16 MiB per file. The default decoded limit is 64 MiB per root image.
The decoded limit covers four bytes per pixel, not decoder workspace or additional application copies.
Set one optional `ui.ImageLimits` argument on either constructor. `NewImage` needs no encoded input.
Set `weld.Options.ImageCacheBytes` separately for each window. Zero selects the default for each limit. Negative values are invalid.

```go
img, err := ui.LoadImageFS(assets, "assets/background.png", ui.ImageLimits{
    MaxEncodedBytes: 128 << 20,
    MaxDecodedBytes: 1 << 30,
})
// Check err before using img.
options := weld.Options{Width: 960, Height: 640, ImageCacheBytes: 1 << 30}
```

A 16,384 × 16,384 RGBA image requires 1 GiB for its pixels alone. Allow for decoder memory, transfer buffers and driver overhead.
Weld does not impose a 4,096-pixel limit. The device must support the texture dimensions.
For an image wider or taller than 4,096 pixels, the Vulkan backend checks the sampled RGBA8 format limits.
It queries SDL's Vulkan loader on first use and caches the limits for that device.
If several adapters have the same name, Weld uses the lowest matching limits.
If the query fails or no name matches, Weld rejects the large upload.
The Vulkan path needs one SDL transfer buffer per upload, with a size that fits in `uint32`. Weld does not split oversized source textures.

Each window caches up to 64 MiB of image texture payload by default. This is not a process memory limit.
The cache identifies each root by its dimensions and premultiplied pixel contents, not its path.
Loading a file again decodes it again. Reusing the image avoids decoding. Reusing a resident root avoids a new root upload.
The cache protects the visible roots for the frame. It evicts unused textures when necessary.
A frame that needs more than the budget returns an error. Releasing Go image handles does not immediately evict native textures.
Window teardown releases the cache. The GPU waits for the upload fence before it uses a new texture.
The SDL software renderer uses temporary tiles of at most 256 KiB for scaling or fractional placement.
These tiles do not count as resident source textures. Driver memory and legacy file-based `ui.NineTile` resources are separate.
