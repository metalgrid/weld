package atspi

import (
	"context"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("AT-SPI table object", func() {
	ginkgo.It("keeps its name and path as selection changes and exposes only component focus", func(ctx ginkgo.SpecContext) {
		table := semantics.Node{
			ID: "files", Parent: "window", Role: semantics.RoleTable, Label: "  File list  ",
			Actions: semantics.ActionFocus, Bounds: ui.Rect{X: 4, Y: 5, Width: 30, Height: 20},
		}
		var dispatched []semantics.Action
		b := &Bridge{ctx: ctx, dispatch: func(_ context.Context, id ui.ID, operation semantics.Action) bool {
			dispatched = append(dispatched, operation)
			return id == table.ID
		}}
		b.ready.Store(true)
		publish := func() {
			snapshot, err := semantics.NewSnapshot([]semantics.Node{{ID: "window", Role: semantics.RoleGroup}, table})
			Expect(err).NotTo(HaveOccurred())
			b.Publish(snapshot)
		}
		path := b.ref(table.ID).Path
		msg := dbus.Message{Headers: map[dbus.HeaderField]dbus.Variant{dbus.FieldPath: dbus.MakeVariant(path)}}
		get := func(name string) any {
			value, err := (properties{b}).Get(msg, accessibleInterface, name)
			Expect(err).To(BeNil())
			return value.Value()
		}
		for _, selection := range []struct {
			row, column int
			description string
		}{
			{0, 0, "No selection"},
			{3, 0, "Selected row 3"},
			{3, 2, "Selected row 3, column 2"},
		} {
			table.SelectedRow, table.SelectedColumn = selection.row, selection.column
			publish()
			Expect(get("Name")).To(Equal(table.Label))
			Expect(get("Description")).To(Equal(selection.description))
			Expect(get("ChildCount")).To(Equal(int32(0)))
		}

		object := accessible{b}
		Expect(object.GetRole(msg)).To(Equal(uint32(55))) // ATSPI_ROLE_TABLE from atspi-constants.h.
		Expect(object.GetRoleName(msg)).To(Equal("table"))
		Expect(object.GetLocalizedRoleName(msg)).To(Equal("table"))
		Expect(object.GetChildren(msg)).To(BeEmpty())
		Expect(object.GetInterfaces(msg)).To(Equal([]string{accessibleInterface, componentInterface}))
		Expect(object.GetState(msg)).To(Equal([]uint32{1<<8 | 1<<11 | 1<<24 | 1<<25 | 1<<30, 0}))
		Expect((component{b}).GetExtents(msg, windowCoordinates)).To(Equal(extents{4, 5, 30, 20}))
		Expect((component{b}).GrabFocus(msg)).To(BeTrue())
		Expect((actionMethods{b}).DoAction(msg, 0)).To(BeFalse())
		table.Disabled, table.Actions = true, 0
		publish()
		Expect(get("Description")).To(Equal("Selected row 3, column 2"))
		Expect(object.GetState(msg)).To(Equal([]uint32{1<<25 | 1<<30, 0}))
		Expect((component{b}).GrabFocus(msg)).To(BeFalse())
		Expect(dispatched).To(Equal([]semantics.Action{semantics.ActionFocus}))
	})
})
