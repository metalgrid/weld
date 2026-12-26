package window

import (
	"errors"
	"os"
	"testing"

	"github.com/metalgrid/weld/testdata/runtimemeasure"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func TestMain(m *testing.M) {
	if runtimemeasure.Main(measureRetainedWindow) {
		return
	}
	os.Exit(m.Run())
}

func TestRuntimeMeasure(t *testing.T) { runtimemeasure.Supervise(t) }

func measureRetainedWindow(mode string) (err error) {
	native, err := runtimemeasure.Open("retained-window", mode, 480, 240)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, native.Close()) }()

	measured := runtimemeasure.New(native)
	err = runWindow(measured, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
		style := widget.DefaultStyle()
		label := widget.NewLabel("status", "Frame A", style)
		alternate := false
		update := func() {
			alternate = !alternate
			if alternate {
				label.SetText("Frame B")
			} else {
				label.SetText("Frame A")
			}
		}
		button := widget.NewButton("toggle", "Change status", style, update)
		root := ui.NewColumn("root", label, button)
		callback := func() error {
			update()
			return nil
		}
		measured.Start(func() error { return h.Post(callback) }, h.Close)
		return root, nil
	})
	return measured.Finish(err)
}
