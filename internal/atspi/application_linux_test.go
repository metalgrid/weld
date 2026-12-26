package atspi

import (
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

func TestApplicationWindowReferences(t *testing.T) {
	b := &Bridge{self: reference{":1.9", rootPath}}
	b.ready.Store(true)
	local := ui.ID(strings.Repeat("a", semantics.MaxIDBytes))
	tree, err := semantics.NewSnapshot([]semantics.Node{
		{ID: "root", Role: semantics.RoleGroup, Label: "Title"},
		{ID: local, Parent: "root", Role: semantics.RoleButton, Bounds: ui.Rect{X: 2, Y: 3, Width: 12, Height: 6}},
	})
	if err != nil {
		t.Fatal(err)
	}
	windows := []semantics.WindowSnapshot{{Scope: 1, Tree: tree}, {Scope: 2, Tree: tree}}
	app, err := semantics.NewApplicationSnapshot(windows)
	if err != nil {
		t.Fatal(err)
	}
	msg := func(path dbus.ObjectPath) dbus.Message {
		return dbus.Message{Headers: map[dbus.HeaderField]dbus.Variant{dbus.FieldPath: dbus.MakeVariant(path)}}
	}
	b.Publish(app)
	a := accessible{b}
	roots, fault := a.GetChildren(msg(rootPath))
	if fault != nil || len(roots) != 2 || roots[0] == roots[1] {
		t.Fatalf("expected two distinct children: %v, %v", roots, fault)
	}
	for i, root := range roots {
		m := msg(root.Path)
		if role, err := a.GetRole(m); err != nil || role != 23 {
			t.Fatalf("expected AT-SPI frame role: %d, %v", role, err)
		}
		index, err := a.GetIndexInParent(m)
		if err != nil || index != int32(i) {
			t.Fatalf("window index: got %d, %v; want %d", index, err, i)
		}
		children, err := a.GetChildren(m)
		if err != nil || len(children) != 1 || !children[0].Path.IsValid() {
			t.Fatalf("expected a valid full-length child path: %v, %v", children, err)
		}
		want := extents{2, 3, 12, 6}
		if got, err := (component{b}).GetExtents(msg(children[0].Path), windowCoordinates); err != nil || got != want {
			t.Fatalf("child geometry: got %v, %v; want %v", got, err, want)
		}
	}
	survivor, err := semantics.NewApplicationSnapshot(windows[1:])
	if err != nil {
		t.Fatal(err)
	}
	b.Publish(survivor)
	if _, ok := b.view(roots[0].Path); ok {
		t.Fatal("closed window path still resolves")
	}
	if index, err := a.GetIndexInParent(msg(roots[1].Path)); err != nil || index != 0 {
		t.Fatalf("survivor did not keep its path and move to index zero: %d, %v", index, err)
	}
}
