# Exhibit board

This example opens **Inbox** and **Review** in one `weld.RunApp`. Each window shows a scrollable lane of the same in-memory board. From the repository root:

```sh
go run ./examples/dragdrop
```

Use `-backend renderer` to select the SDL renderer explicitly. If the windows overlap, put them side by side.

- **Pointer:** Drag a card onto another card to insert before it, in either window. A mint line marks the insertion point. Drop on **Drop here to append** to place it last, including in an empty lane. Hold the pointer near the top or bottom of a list during a drag to use `ScrollView` edge scrolling. Press **Esc** to cancel.
- **Keyboard:** Tab to a card or click it. **Ctrl+↑ / Ctrl+↓** moves it one place; **Ctrl+T** appends it to the other lane. Use the OS window switcher to follow a transferred card; the example requests logical focus but does not raise the other window.

`Accept` only checks the private move offer. `Drop` rechecks it and commits once to the shared model; keyboard commands use the same insertion operation. `End` never removes a card. Feedback paints over the retained row, and posted tree updates wait for the drag to end. Cards keep their IDs when rebuilt or moved. The CSS under `theme/` is embedded; no working-directory assets are required.

This app does not import files, accept external drops, or save changes. Live pointer drag, cancellation, and edge scrolling require Weld's drag runtime; they cannot be exercised on a wrappers-only checkout. The tests run without starting windows and cover the model, focused-command behavior, and themed tree builds:

```sh
go test ./examples/dragdrop
```
