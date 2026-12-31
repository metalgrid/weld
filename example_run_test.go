package weld_test

import (
	"fmt"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func init() { runtime.LockOSThread() }

func ExampleRun() {
	err := weld.Run(weld.Options{Title: "Counter", Width: 320, Height: 160}, func(w *weld.Window) (ui.Element, error) {
		style := widget.DefaultStyle()
		count := 0
		label := widget.NewLabel("count", "0", style)
		button := widget.NewButton("add", "Add one", style, func() {
			count++
			label.SetText(fmt.Sprint(count))
		})
		return ui.NewColumn("root", label, button), nil
	})
	if err != nil {
		panic(err)
	}
}
