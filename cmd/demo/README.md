# Demo Gallery theme

From the repository root, open Gallery with:

```sh
go run ./cmd/demo --tab gallery --theme dark
```

Gallery reads `base.css`, `light.css`, and `dark.css` from `themes/demo` by
default (`../../themes/demo` when running from `cmd/demo`). Use `--theme-dir`
to load the three files from a different directory. An invalid explicit path
is an error, not a request to use the defaults.

Press **F5** after editing the files. Reload validates both palettes, preserves
the current light/dark selection, and does not reset any controls. A rejected
reload is reported to stderr and keeps the last working palettes. The **Switch
theme** button on the Dropdowns tab switches both the Gallery and the rest of
the demo without rereading the files.

Only Gallery's contents use the file theme. Its default CSS reproduces the
legacy colors, gradients, shadows, and control geometry in both palettes. The
shadow itself reserves its layout space; no extra margins are needed. The
shell and other tabs retain the generated legacy theme.
