// Command databrowser demonstrates editing and navigating a virtual inventory.
// The inventory is synthetic and edits only live for the current run.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	tableID   ui.ID = "stock-table"
	findAsset ui.ID = "WS-100000"
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	themeDir := flag.String("theme-dir", "examples/databrowser/theme", "directory with base.css, light.css, and dark.css")
	flag.Parse()

	err := weld.Run(weld.Options{
		Title: "Warehouse / Stock catalog", Width: 1000, Height: 660,
		Backend: weld.Backend(*backend), Background: ui.Color{R: 18, G: 27, B: 44, A: 255},
		AccessibilityName: "Warehouse stock catalog",
	}, func(w *weld.Window) (ui.Element, error) {
		browser := &stockBrowser{model: newStockModel(stockCount), focus: w.RequestFocus}
		return browser.build(*themeDir)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type stockBrowser struct {
	model   *stockModel
	focus   func(ui.ID) error
	columns []widget.TableColumn
	table   *widget.Table
	status  *widget.Label
	palette *widget.Button
	theme   *widget.FileTheme
	dark    bool
}

func (b *stockBrowser) build(themeDir string) (ui.Element, error) {
	style := widget.DefaultStyle()
	section := widget.NewLabel("section", "WAREHOUSE  /  INVENTORY", style)
	title := widget.NewLabel("title", "Stock catalog", style)
	intro := widget.NewLabel("intro", "100,000 synthetic assets  /  Target edits are in-memory  /  Locked rows are read-only", style)
	navigate := widget.NewLabel("navigate", "Click a cell or use the arrow keys. Shift+Space selects a row. Home/End and Page Up/Down jump through the table.", style)
	operate := widget.NewLabel("operate", "Click a heading to sort or drag its divider to resize. In Target: F2 or Enter to edit, Enter to save, Esc to cancel.", style)
	jump := widget.NewButton("find", "Find "+string(findAsset), style, b.jump)
	b.palette = widget.NewButton("palette", "Use dark table", style, b.switchTheme)
	reload := widget.NewButton("reload", "Reload CSS", style, b.reloadTheme)
	b.status = widget.NewLabel("last-action", "", style)
	b.setStatus("Ready. Select a Target cell to try an edit (1 to 5,000 units).")

	b.columns = []widget.TableColumn{
		{ID: assetColumn, Title: "Asset ID", Width: 138, MinWidth: 98, Sortable: true},
		{ID: areaColumn, Title: "Work area", Width: 177, MinWidth: 90, Sortable: true},
		{ID: stateColumn, Title: "State", Width: 131, MinWidth: 84, Sortable: true},
		{ID: targetColumn, Title: "Target (units)", Width: 138, MinWidth: 105, Editable: true},
		{ID: noteColumn, Title: "Operations note", Width: 344, MinWidth: 110},
	}
	b.table = widget.NewTable(tableID, b.columns, b.model, style, widget.TableOptions{
		RowEnabled:        b.model.enabled,
		OnSelect:          b.selectCell,
		OnSort:            b.sortRows,
		OnResize:          b.resizeColumn,
		Commit:            b.commit,
		AccessibilityName: "Warehouse stock records",
	})

	theme, err := widget.LoadFileTheme(
		filepath.Join(themeDir, "base.css"), filepath.Join(themeDir, "light.css"), filepath.Join(themeDir, "dark.css"),
		section, title, intro, navigate, operate, jump, b.palette, reload, b.status, b.table,
	)
	if err != nil {
		return nil, fmt.Errorf("databrowser: load theme: %w", err)
	}
	b.theme = theme
	root := ui.NewColumn("catalog", section, title, intro, ui.NewRow("actions", jump, b.palette, reload),
		navigate, operate, b.table, b.status)
	return ui.NewSpaced(root, ui.Edges{Top: 22, Right: 28, Bottom: 20, Left: 28}, ui.Edges{}), nil
}

func (b *stockBrowser) setStatus(message string) { b.report(message, message) }

// Only the visual status includes record keys, values and detailed errors.
func (b *stockBrowser) report(summary, message string) {
	b.status.SetText("Last action  /  " + message)
	b.status.SetAccessibleName("Last action: " + summary)
}

func (b *stockBrowser) columnTitle(id ui.ID) string {
	for _, column := range b.columns {
		if column.ID == id {
			return column.Title
		}
	}
	return string(id)
}

func (b *stockBrowser) selectCell(cell widget.TableCell) {
	switch {
	case cell.Row == "":
		b.setStatus("Selection cleared.")
	case cell.Column == "":
		b.report("Row selected.", fmt.Sprintf("Selected row %s.", cell.Row))
	default:
		b.report("Cell selected.", fmt.Sprintf("Selected %s / %s.", cell.Row, b.columnTitle(cell.Column)))
	}
}

func (b *stockBrowser) sortRows(column ui.ID, descending bool) {
	if err := b.model.sortBy(column, descending); err != nil {
		b.report("Sort failed.", "Sort failed. "+err.Error())
		return
	}
	if err := b.table.Refresh(); err != nil {
		b.report("Refresh failed.", "Refresh failed. "+err.Error())
		return
	}
	direction := "ascending"
	if descending {
		direction = "descending"
	}
	b.report("Sort applied.", fmt.Sprintf("Sorted by %s (%s).", b.columnTitle(column), direction))
}

func (b *stockBrowser) resizeColumn(column ui.ID, width float32) {
	b.report("Column resized.", fmt.Sprintf("Resized %s to %.0f px.", b.columnTitle(column), width))
}

func (b *stockBrowser) commit(cell widget.TableCell, text string) error {
	if cell.Column != targetColumn {
		err := fmt.Errorf("databrowser: column %q is read-only", cell.Column)
		b.report("Edit rejected.", "Edit rejected. "+err.Error())
		return err
	}
	target, err := b.model.commitTarget(cell.Row, text)
	if err != nil {
		b.report("Edit rejected.", "Edit rejected. "+err.Error())
		return err
	}
	b.report("Edit saved.", fmt.Sprintf("Saved %s / Target: %d units.", cell.Row, target))
	return nil
}

func (b *stockBrowser) jump() {
	if err := b.table.ScrollTo(findAsset); err != nil {
		b.report("Could not find asset.", "Could not find asset. "+err.Error())
		return
	}
	if err := b.table.Select(widget.TableCell{Row: findAsset}); err != nil {
		b.report("Could not select asset.", "Could not select asset. "+err.Error())
		return
	}
	if err := b.focus(tableID); err != nil {
		b.report("Could not focus table.", "Could not focus table. "+err.Error())
		return
	}
	b.report("Asset found.", fmt.Sprintf("Found %s by ID in the current sort order.", findAsset))
}

func (b *stockBrowser) switchTheme() {
	if err := b.theme.SetDark(!b.dark); err != nil {
		b.report("Palette switch failed.", "Palette switch failed. "+err.Error())
		return
	}
	b.dark = !b.dark
	if b.dark {
		b.palette.SetText("Use light table")
		b.setStatus("Dark table palette active.")
	} else {
		b.palette.SetText("Use dark table")
		b.setStatus("Light table palette active.")
	}
}

func (b *stockBrowser) reloadTheme() {
	if err := b.theme.Reload(); err != nil {
		b.setStatus("CSS reload rejected; previous palettes kept.")
		fmt.Fprintln(os.Stderr, err)
		return
	}
	b.setStatus("CSS reloaded from disk.")
}
