# Split the bill

A small retained Weld app for splitting a restaurant check in US dollars. From the repository root, with Weld's [SDL prerequisites](../../docs/runtime.md#requirements) installed:

```sh
go run ./examples/splitbill
# Optional: choose the SDL renderer and use an editable copy of the CSS.
go run ./examples/splitbill -backend renderer -theme-dir /path/to/theme
```

Press **Tab** to focus the bill amount first, then use **Tab** / **Shift+Tab** to move between controls. You can also click an editor to focus it. Committed text is appended to the focused field; **Backspace** removes text from the end. Use **Enter** or click to activate a button. Results update on committed edits; an invalid field replaces the results with a prompt instead of leaving a stale split on screen. **Reset** restores the sample check ($84.50, 3 people, 18%) without changing the theme.

## Exact cents

- **Bill amount:** `0` to `999999.99` dollars.
- **People:** whole number from `1` to `100`.
- **Tip:** `0` to `100` percent, including fractional rates such as `18.5`.
- Use ASCII digits and, for amount and tip, an optional decimal point followed by one or two digits. Write `0.50`, not `.50`. Surrounding whitespace is ignored; omit signs, currency symbols, commas and `%`.

The app parses cents and hundredths of a percentage point as integers. It rounds the tip once, to the nearest cent with half cents rounded up, then adds it to the bill. Each diner pays the total divided by the number of people, rounded down to whole cents. If there are leftover cents, that many diners pay one cent more. For the sample check, the $15.21 tip brings the total to $99.71: two diners pay $33.24 and one pays $33.23.

## Local themes

The default theme directory is `examples/splitbill/theme`, relative to the working directory. `base.css` defines geometry and styling; `light.css` and `dark.css` define Prism-inspired control palettes on a shared ink-blue background. The theme button switches between the already loaded palettes. **Reload CSS** reads and validates all three files, preserving the active palette and the draft bill. If a file is missing or invalid, the app keeps both last good palettes and reports the error in the status line and details on stderr.

## Accessibility

On Linux, assistive technology can query **Split the bill** through AT-SPI. The per-diner share, remainder, total and tip, validation, and theme status appear as named, noninteractive labels. They do not add Tab stops or make live announcements. Invalid drafts expose the validation message instead of stale results; editor names identify the fields without revealing their contents. An unavailable AT-SPI service is nonfatal.

The example uses only `weld.Run`, public `ui` and `widget` APIs, and the Go standard library. The widget tree is built once. There is no network or data storage. Tests (`go test ./examples/splitbill`) exercise routing and painting headlessly, without opening a native window or connecting to an accessibility bus.
