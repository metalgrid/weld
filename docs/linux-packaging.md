# Local Linux amd64 packaging

This is a local bundle for Prism, Demo, OneWindow, and
[SplitBill](../examples/splitbill/README.md), not an installer or a public release.
Build from the repository with its required Go version and pinned modules
already cached. The packager needs Bash, GNU coreutils and tar;
the smoke script also uses `file`. Neither script installs anything, downloads
modules or toolchains, or changes the checkout's `go.mod` or `go.sum`. Go can
use its normal user-local caches.

## Build and verify

```sh
output_parent=$(mktemp -d)
output="$output_parent/local bundle"
./scripts/package-linux-amd64.sh "$output"
./scripts/smoke-linux-amd64.sh "$output"
```

Pass a **new** output directory under an existing, writable parent. The packager
refuses existing files, directories, and symlinks. On a build or packaging
error it removes the new, incomplete output. On success it leaves:

- `weld-linux-amd64/`: the staging tree, containing launchers `prism`, `demo`,
  `onewindow`, and `splitbill` with their Go executables. Each app has its own
  exact `base.css`, `light.css`, and `dark.css`; SplitBill's are under
  `examples/splitbill/theme`. The bundle includes the root license and notices
  and `internal/icons/LICENSE.txt` for the embedded Font Awesome font.
  The optional Prism theme in `themes/catppuccin` includes Latte, Mocha and
  the Catppuccin MIT license.
- `weld-linux-amd64.tar.gz`: the archive of that tree. It contains no native
  libraries, build logs, test artifacts, or other checkout files. The Go builds
  use `-trimpath -buildvcs=false` and the archive uses numeric owners.
- `SHA256SUMS`: the archive hash. The archive has its own `SHA256SUMS` for the
  payload files. These checks detect corruption; they do not authenticate an
  archive or establish permission to distribute it.

Use the launchers at the top of the bundle, not the raw `bin/` executables.
They resolve the default CSS relative to the launcher and keep the caller's
working directory. `--help` and explicit `--theme-dir DIR` / `--theme-dir=DIR`
are forwarded; relative override paths and relative screenshot paths are
relative to the caller. Quote paths containing spaces. For example, from any
working directory:

```sh
bundle="$output/weld-linux-amd64"
"$bundle/prism" --help
"$bundle/prism" --theme-dir "$bundle/themes/catppuccin" --theme dark
SDL_VIDEODRIVER=dummy "$bundle/demo" --backend renderer --theme dark \
    --theme-dir 'my CSS' --screenshot 'demo dark.png'
```

Use a new screenshot path if you need to preserve an existing file: screenshot
flags are forwarded unchanged and the applications can overwrite that file.
Demo defaults to `light` and `renderer`, rejects an explicit empty theme
path, and runs its screenshot path **instead of** the interaction smoke test
when both flags are set. Run the two modes separately. Demo's interaction
smoke resets the theme to light before exercising its controls; the screenshot
runs validate startup in each palette. Prism can take a startup screenshot and
then continue into interaction smoke when both flags are given.

## Runtime requirements and smoke limits

- Linux x86-64 with the glibc loader. The inspected `CGO_ENABLED=0` binaries
  still use system `libc.so.6`, `libdl.so.2`, and `libpthread.so.0` through the
  purego binding; this is not a static or musl bundle. No cross-distro or
  minimum glibc version claim is made.
- System SDL 3.4 or newer in the 3.x series (`libSDL3.so.0`), with compatible
  SDL3_ttf (`libSDL3_ttf.so.0`) and SDL3_image (`libSDL3_image.so.0`), including
  their own runtime dependencies. The bindings load these by soname, so they
  do not appear in the executable's `DT_NEEDED` entries. The local headless
  check used SDL 3.4.22, SDL3_ttf 3.2.2, and SDL3_image 3.4.10.
- On Linux amd64, cross-window Wayland drag and drop also requires the system
  library `libwayland-client.so.0`. See [drag and drop](runtime.md#drag-and-drop).
- Native GPU mode additionally needs Wayland, a system Vulkan loader and a
  working hardware Vulkan driver/ICD. Software-only Vulkan is not supported by
  that backend. `--backend gpu` fails without a supported device;
  `--backend auto` can fall back to the SDL renderer at startup only (the
  default for Prism, OneWindow, and SplitBill). The GPU painter does not
  support file-based `ui.NineTile` commands. Both backends support `ui.NineSlice`. The headless check does not exercise GPU,
  Wayland, native windows, or real accessibility buses.

The smoke script checks both hashes, extracts into fresh scratch space, moves
the bundle to a path containing spaces, and launches from a separate working
directory with SDL's dummy video and software renderer. It checks help,
Prism and Demo's light/dark PNGs and interaction smoke, relative theme and
screenshot paths with spaces, and missing theme failures. OneWindow and
SplitBill have no screenshot or one-shot mode: successful startups stay open
until a bounded timeout. For both, an explicit theme override missing only
`dark.css` must fail. This does not test their interactive palette toggles.
SplitBill opts in to AT-SPI. The smoke script points the D-Bus session and
system buses and the AT-SPI bus at private nonexistent sockets and verifies
that unavailable accessibility does not stop SplitBill.

## Dependency and notice review

Review the actual executables with `go version -m`, `go list -deps` with the
same build settings, and `readelf -d`. The [third-party notices](../THIRD_PARTY_NOTICES.md)
record the locally inspected Go modules and toolchain attributions. OneWindow
and SplitBill link the Go D-Bus library; only SplitBill enables accessibility.
The Go runtime, ordinary Go module code, embedded fonts, and shaders live in
the executables; SDL libraries and their dependencies are separately installed.
Recheck the notices if the dependencies or toolchain change. This local
inventory is not approval to distribute the bundle or to redistribute system
libraries.
