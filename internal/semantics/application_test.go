package semantics

import (
	"strings"
	"testing"

	"github.com/metalgrid/weld/ui"
)

func TestApplicationSnapshot(t *testing.T) {
	prefix := strings.Repeat("x", MaxIDBytes-1)
	a, b := ui.ID(prefix+"a"), ui.ID(prefix+"b")
	bounds := ui.Rect{X: 6, Y: 13, Width: 20, Height: 10}
	window, err := NewSnapshot([]Node{
		{ID: "root", Role: RoleGroup, Label: "Title"},
		{ID: a, Parent: "root", Role: RoleButton, Bounds: bounds, Focused: true, Actions: ActionFocus},
		{ID: b, Parent: "root", Role: RoleLabel, Label: "Label"},
	})
	if err != nil {
		t.Fatal(err)
	}
	windows := []WindowSnapshot{{Scope: 1, Tree: window}, {Scope: 2, Tree: window}}
	app, err := NewApplicationSnapshot(windows)
	if err != nil {
		t.Fatal(err)
	}
	windows[0] = WindowSnapshot{}
	roots := app.Roots()
	if len(roots) != 2 || roots[0] == roots[1] || len(app.Nodes()) != 6 {
		t.Fatalf("expected two distinct ordered trees, got roots %q", roots)
	}
	for i, root := range roots {
		children := app.Children(root)
		if len(children) != 2 || children[0] == children[1] || len(children[0]) != MaxScopedIDBytes {
			t.Fatalf("full-length IDs not preserved: %q", children)
		}
		n, ok := app.Node(children[0])
		scope, local, valid := SplitScopedID(n.ID)
		if !ok || !valid || scope != uint64(i+1) || local != a || n.Parent != root || n.Bounds != bounds || !n.Focused {
			t.Fatalf("wrong scoped node: %+v", n)
		}
		parent, ok := app.Node(root)
		if !ok || parent.Label != "Title" || parent.Parent != "" {
			t.Fatalf("wrong window root: %+v", parent)
		}
	}
	if _, ok := app.Node(a); ok {
		t.Fatal("an unscoped ID resolved in the app forest")
	}
	for _, entries := range [][]WindowSnapshot{
		{{Scope: 0, Tree: window}},
		{{Scope: 1, Tree: window}, {Scope: 1, Tree: window}},
		{{Scope: 1, Tree: app}},
		make([]WindowSnapshot, MaxWindows+1),
	} {
		if _, err := NewApplicationSnapshot(entries); err == nil {
			t.Fatal("accepted an invalid window list")
		}
	}
}
