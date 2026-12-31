package weld_test

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

func checkCloseRequests() {
	for _, shared := range []bool{false, true} {
		var target *weld.Window
		var saved *weld.CloseRequest
		calls := 0
		options := weld.Options{Width: 440, Height: 320, Backend: weld.BackendRenderer,
			OnCloseRequest: func(r *weld.CloseRequest) weld.CloseDecision {
				calls++
				if r.Window != target || r.Source != weld.CloseExplicit {
					panic("wrong close request")
				}
				saved = r
				if err := r.Resolve(true); err != nil {
					panic(err)
				}
				return weld.CloseDefer
			}}
		build := func(w *weld.Window) (ui.Element, error) {
			target = w
			return ui.NewColumn("root"), w.RequestClose()
		}
		var err error
		if shared {
			err = weld.RunApp(func(a *weld.Application) error { _, err := a.NewWindow(options, build); return err })
		} else {
			err = weld.Run(options, build)
		}
		if err != nil || calls != 1 || !errors.Is(saved.Resolve(false), weld.ErrCloseRequestExpired) || !errors.Is(target.RequestClose(), weld.ErrWindowClosed) {
			panic(fmt.Sprintf("shared=%t close calls=%d err=%v", shared, calls, err))
		}
	}
}
