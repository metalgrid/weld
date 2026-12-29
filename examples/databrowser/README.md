# Warehouse stock catalog

Browse 100,000 synthetic inventory records. The demo reads its theme from disk, but it does not read or write inventory files. Edits are lost when you exit.

From the repository root:

```sh
go run ./examples/databrowser
go run ./examples/databrowser -backend renderer
go run ./examples/databrowser -backend gpu
```

The default, `-backend auto`, tries the GPU first. The explicit `gpu` and `renderer` modes require the requested backend.

## Try it

- **Select and navigate.** Click a cell, or Tab to the table and use the arrow keys. Press **Shift+Space** to select a whole row. **Home**, **End**, **Page Up**, and **Page Down** move through the records. The scrollbar moves through the same dataset. Locked records, such as `WS-000007`, can be read but not selected or edited.
- **Sort and resize.** Click **Asset ID**, **Work area**, or **State** to sort; click again to reverse the direction. Ties keep their original ID order. Drag a header divider to change the width. Resize **Operations note** to see how long captions fit as the width changes.
- **Jump by ID.** **Find WS-100000** locates that asset in the current sort order, selects its row, and sends focus back to the table.
- **Edit a target.** Select an unlocked cell in **Target (units)**, then press **Enter** or **F2**. Enter a whole number from **1 to 5,000** and press **Enter** to save. Try `0` or `2.5` first: the edit stays open, and **Last action** reports the rejection. Correct the value, or press **Escape** to keep the original.

The labels and table use public Weld APIs. The application owns the order and uses `Table.Refresh` after sorting; the table refreshes after a successful commit. The model stores row IDs separately from the current display order, so duplicate cell values never become identity keys.

## Edit the appearance

Change [the local CSS files](theme) and click **Reload CSS**. Use **Use dark table** or **Use light table** to inspect both palettes without rebuilding the widget. `-theme-dir` points the example at another directory containing `base.css`, `light.css`, and `dark.css`. The **Last action** label has an explicit accessible name that updates with its visible message.

Run the deterministic tests without opening a desktop window:

```sh
go test ./examples/databrowser
```
