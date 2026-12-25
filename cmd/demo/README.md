# Demo theme

From the repository root, open Gallery with:

```sh
go run ./cmd/demo --tab gallery --theme dark
```

The demo reads `base.css`, `light.css`, and `dark.css` from `themes/demo` by
default (`../../themes/demo` when running from `cmd/demo`). Use `--theme-dir`
to load the three files from a different directory. An invalid explicit path
is an error, not a request to use the defaults.

One file theme covers the Tabs bar and the controls on all six tabs. Use the
widget type or its existing ID (for example, `button.primary`, `#input`, or
`#tabs`) to target a control. The Dropdown search field and the RadioGroup
options follow their parent control's style; they aren't separate CSS targets.
Layout containers aren't CSS targets either.

Press **F5** after editing the files. Reload validates both palettes, preserves
the current light/dark selection, and does not reset control state or focus.
A rejected reload is reported to stderr and keeps both last working palettes.
The **Switch theme** button on the Dropdowns tab switches palettes without
rereading the files.

The default CSS matches the legacy light and dark colors, gradients, shadows,
and geometry. Shadows reserve their own layout space; no extra margins are
needed. The shell's labels (including icons) and the Typography tab's live
preview still use the built-in Prism palette. They switch between light and
dark but are not changed by CSS edits. The preview still follows the selected
font face and size.
