# Desktop workspace

From the repository root:

```sh
go run ./examples/desktop
```

The example keeps one draft in memory and uses Weld's public widgets and
embedded file themes. There is no storage or service setup.

- **Edit draft** opens a centered dialog and focuses the **Draft title** field.
  Type a change, then choose **Discard…** to open a second dialog. Its initial
  focus is **Keep editing**; choosing it returns focus to **Discard…**.
  **Discard changes** closes both layers without saving. Reopen the editor to
  see the saved title. **Save draft** saves the title for this run and closes
  the editor. Titles accept up to 64 Unicode code points. Escape can close the
  editor when there are no unsaved changes.
- To try deferred window close, change the draft title and select **Close
  window** in the editor or use your window manager's close control. The
  **Close without saving?** dialog starts on **Keep editing**. Choose it (or
  press Escape) to veto the close and return to your unsaved text. Request
  close again and choose **Discard and close** to exit without saving. With
  no unsaved edits, the window closes without a prompt. Unlike **Discard…**,
  this confirmation is about closing the window, not just the editor.
- **Quick help** opens a layer anchored to its button without dimming the
  workspace. Close it with **Close help**, Escape, or a click outside. Focus
  returns to the opener and the outside click does not activate anything behind
  the layer. The same button can reopen it.
- Select **More actions** to open the menu below or above the button.
  Right-click the button to open the menu at the pointer. With the button
  focused, press Shift+F10 or the Menu key. Use the arrow keys to skip
  **Version history** and the separator. Press Enter to select an action.
  **Pick file…** and **Pick directory…** open a picker attached to the
  workspace window when supported. The status shows only a shortened name,
  or tells you if selection was cancelled, unavailable, or failed. The
  example does not open or read the selection.
- **Use dark theme** changes the palette, including the dialog backdrop. Open
  the editor again to see the new dim color. **Use light theme** restores the
  original palette.

The **Close window** button uses `Window.RequestClose`, so it goes through the
same `Options.OnCloseRequest` callback as a native close. The callback returns
`CloseAccept` for a clean draft and `CloseDefer` after opening the confirmation.
If the confirmation cannot open, the callback returns `CloseVeto`. The overlay
replies with `CloseRequest.Resolve(false)` to keep editing or `Resolve(true)`
to close. `Resolve` is safe from any goroutine; this example replies on the UI
thread, where it also updates the overlay. A stale reply returns
`ErrCloseRequestExpired` and cannot close the window.

The layers are declared once on the window-root `OverlayHost`. Event callbacks
show or close them without replacing the tree; `OnDismiss` clears the handles
after explicit or user dismissal. `overlay-host::part(backdrop)` supplies the dim
color, and the layer panels use ordinary widget CSS.
