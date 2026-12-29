package atspi

import (
	"context"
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

func TestRootReplacementReferences(t *testing.T) {
	for _, name := range []string{"standalone", "application"} {
		t.Run(name, func(t *testing.T) {
			local := ui.ID(strings.Repeat("a", semantics.MaxIDBytes-1) + "/")
			tree, err := semantics.NewSnapshot([]semantics.Node{
				{ID: "root", Role: semantics.RoleGroup},
				{ID: local, Parent: "root", Role: semantics.RoleButton, Actions: semantics.ActionActivate},
			})
			if err != nil {
				t.Fatal(err)
			}
			publish := func(b *Bridge, generation uint64) dbus.ObjectPath {
				snapshot := tree.WithTreeGeneration(generation)
				if name == "application" {
					var err error
					snapshot, err = semantics.NewApplicationSnapshot([]semantics.WindowSnapshot{{Scope: 1, Tree: snapshot}})
					if err != nil {
						t.Fatal(err)
					}
				}
				b.Publish(snapshot)
				return b.ref(snapshot.Children(snapshot.Roots()[0])[0]).Path
			}
			var calls []ui.ID
			b := &Bridge{ctx: t.Context(), cooperative: true, dispatch: func(_ context.Context, id ui.ID, _ semantics.Action) bool {
				calls = append(calls, id)
				return true
			}}
			b.ready.Store(true)
			old := publish(b, 0)
			fresh := publish(b, 1)
			if old == fresh || !fresh.IsValid() {
				t.Fatalf("replacement path was not distinct and valid: %q, %q", old, fresh)
			}
			if _, ok := b.view(old); ok || b.forward(old, semantics.ActionActivate) || len(calls) != 0 {
				t.Fatal("old object path still resolves or admits actions")
			}
			if v, ok := b.view(fresh); !ok || !b.forward(fresh, semantics.ActionActivate) || len(calls) != 1 || calls[0] != v.node.ID {
				t.Fatal("replacement path did not resolve and forward the new published ID")
			} else {
				props, err := v.properties(accessibleInterface)
				if err != nil {
					t.Fatal(err)
				}
				id := props["AccessibleId"].Value().(string)
				if strings.ContainsRune(id, 0) || !strings.HasSuffix(id, string(local)) {
					t.Fatalf("invalid accessible ID on D-Bus: %q", id)
				}
			}
		})
	}
}
