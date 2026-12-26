package main

import (
	"errors"
	"os"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/testdata/runtimemeasure"
)

func TestMain(m *testing.M) {
	if runtimemeasure.Main("prism", measurePrism) {
		return
	}
	os.Exit(m.Run())
}

func TestRuntimeMeasure(t *testing.T) { runtimemeasure.Supervise(t) }

func measurePrism(mode string, options runtimemeasure.ChildOptions) (err error) {
	native, err := runtimemeasure.Open("prism", mode, defaultWidth, defaultHeight)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, native.Close()) }()

	g, err := newGallery(testThemeDir, css.ThemeLight)
	if err != nil {
		return err
	}
	// The idle probe requires an untimed wait. A visible focused editor
	// would schedule caret frames before the producer can start.
	g.setFocus("", false)
	g.backend = string(native.Backend())
	measured := runtimemeasure.New(native, options)
	p := &prism{platform: measured, gallery: g, dirty: true, layoutDirty: true}
	measured.Start(native.Wake, runtimemeasure.Quit)
	return measured.Finish(p.runEventLoop())
}
