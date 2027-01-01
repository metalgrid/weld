package main

import (
	"image"
	"image/gif"
	"testing"

	"github.com/metalgrid/weld/ui"
)

func TestExampleLoadsHeadlessly(t *testing.T) {
	animation, err := ui.LoadAnimationFS(assets, "assets/orbit.gif")
	if err != nil {
		t.Fatal(err)
	}
	if got := animation.Size(); got != image.Pt(192, 128) {
		t.Fatalf("canvas: got %v", got)
	}
	f, err := assets.Open("assets/orbit.gif")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	decoded, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Delay) != 4 || decoded.Delay[0] == decoded.Delay[1] {
		t.Fatalf("expected unequal delays, got %v", decoded.Delay)
	}
	d := &demo{animation: animation}
	if _, err := d.build(func(bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	d.left.Pause()
	d.left.Play()
	d.left.Stop()
	d.toggleSpeed()
	d.toggleLoop()
	d.toggleMotion()
	if !d.reduced || !d.fast || !d.looping {
		t.Fatal("controls did not update")
	}
}
