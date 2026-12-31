// Command nineslice is an interactive material study of image-backed buttons.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

const minWidth, minHeight = 490, 570

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	flag.Parse()

	err := weld.Run(weld.Options{
		Title: "Enamel / A Nine-Slice Study", AccessibilityName: "Nine-slice material study",
		Width: 832, Height: 580, MinWidth: minWidth, MinHeight: minHeight,
		Backend: weld.Backend(*backend),
	}, func(*weld.Window) (ui.Element, error) {
		return newStudio()
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
