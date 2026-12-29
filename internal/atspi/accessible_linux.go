package atspi

import (
	"context"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

const (
	accessibleInterface  = "org.a11y.atspi.Accessible"
	applicationInterface = "org.a11y.atspi.Application"
	componentInterface   = "org.a11y.atspi.Component"
	actionInterface      = "org.a11y.atspi.Action"
	propertiesInterface  = "org.freedesktop.DBus.Properties"
	introspectInterface  = "org.freedesktop.DBus.Introspectable"
)

var nullReference = reference{"", "/org/a11y/atspi/null"}

type objectView struct {
	bridge      *Bridge
	tree        semantics.Snapshot
	node        semantics.Node
	application bool
}

func (b *Bridge) view(path dbus.ObjectPath) (objectView, bool) {
	v := objectView{bridge: b, application: path == rootPath}
	if current := b.snapshot.Load(); current != nil {
		v.tree = *current
	}
	if v.application {
		return v, true
	}
	encoded, ok := strings.CutPrefix(string(path), string(nodeBase)+"/")
	if !ok || encoded == "" || len(encoded) > 2*semantics.MaxPublishedIDBytes {
		return v, false
	}
	bytes, err := hex.DecodeString(encoded)
	if err != nil || hex.EncodeToString(bytes) != encoded {
		return v, false
	}
	v.node, ok = v.tree.Node(ui.ID(bytes))
	return v, ok
}

func (b *Bridge) messageView(msg dbus.Message) (objectView, *dbus.Error) {
	path, _ := msg.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	if b.ready.Load() {
		if v, ok := b.view(path); ok {
			return v, nil
		}
	}
	return objectView{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownObject", []any{string(path)})
}

func (b *Bridge) ref(id ui.ID) reference {
	if id == "" {
		return b.self
	}
	return reference{b.self.Bus, dbus.ObjectPath(string(nodeBase) + "/" + hex.EncodeToString([]byte(id)))}
}

func (v objectView) children() []ui.ID {
	if !v.application {
		return v.tree.Children(v.node.ID)
	}
	return v.tree.Roots()
}

func (v objectView) parent() reference {
	if v.application {
		return v.bridge.registry
	}
	return v.bridge.ref(v.node.Parent)
}

// role returns the numeric AT-SPI ABI role and its English name.
func (v objectView) role() (uint32, string) {
	if v.application {
		return 75, "application"
	}
	switch v.node.Role {
	case semantics.RoleGroup:
		return 39, "panel"
	case semantics.RoleWindow:
		return 23, "frame"
	case semantics.RoleButton:
		return 43, "push button"
	case semantics.RoleCheckbox:
		return 7, "check box"
	case semantics.RoleSwitch:
		return 130, "switch"
	case semantics.RoleTextField:
		return 79, "entry"
	case semantics.RolePasswordField:
		return 40, "password text"
	case semantics.RoleLabel:
		return 29, "label"
	case semantics.RoleTable:
		return 55, "table"
	default:
		return 67, "unknown"
	}
}

func (v objectView) states() []uint32 {
	const (
		checked   = 1 << 4
		enabled   = 1 << 8
		focusable = 1 << 11
		focused   = 1 << 12
		sensitive = 1 << 24
		showing   = 1 << 25
		visible   = 1 << 30
	)
	mask := uint32(visible | showing)
	if !v.node.Disabled {
		mask |= enabled | sensitive
	}
	if v.node.Allows(semantics.ActionFocus) {
		mask |= focusable
	}
	if v.node.Focused {
		mask |= focused
	}
	if v.node.Checked {
		mask |= checked
	}
	var high uint32
	if v.node.Role == semantics.RoleCheckbox || v.node.Role == semantics.RoleSwitch {
		// ATSPI_STATE_CHECKABLE is bit 41, in the second wire word.
		high = 1 << (41 - 32)
	}
	return []uint32{mask, high}
}

func (v objectView) permits(action semantics.Action) bool {
	return !v.application && !v.node.Disabled && v.node.Allows(action)
}

func (v objectView) hasAction() bool {
	switch v.node.Role {
	case semantics.RoleButton, semantics.RoleCheckbox, semantics.RoleSwitch:
		return true
	}
	return false
}

func (v objectView) actionCount() int32 {
	if v.bridge.dispatch != nil && v.permits(semantics.ActionActivate) {
		return 1
	}
	return 0
}

func (v objectView) interfaces() []string {
	names := []string{accessibleInterface}
	if v.application {
		return append(names, applicationInterface)
	}
	names = append(names, componentInterface)
	if v.hasAction() {
		names = append(names, actionInterface)
	}
	return names
}

func (v objectView) description() string {
	if v.node.Role != semantics.RoleTable {
		return ""
	}
	if v.node.SelectedRow == 0 {
		return "No selection"
	}
	if v.node.SelectedColumn == 0 {
		return fmt.Sprintf("Selected row %d", v.node.SelectedRow)
	}
	return fmt.Sprintf("Selected row %d, column %d", v.node.SelectedRow, v.node.SelectedColumn)
}

func (v objectView) properties(iface string) (map[string]dbus.Variant, *dbus.Error) {
	prop := dbus.MakeVariant
	switch iface {
	case accessibleInterface:
		name := v.node.Label
		if v.application {
			name = v.bridge.name
		}
		// The generation separator is private. D-Bus strings cannot contain NUL.
		id := strings.Replace(string(v.node.ID), "\x00", "tree:", 1)
		// The label and ID are explicit metadata. Editor contents, preedit,
		// placeholder and rendered text are not part of this wire surface.
		return map[string]dbus.Variant{
			"version": prop(uint32(1)), "Name": prop(name), "Parent": prop(v.parent()),
			"ChildCount": prop(int32(len(v.children()))), "AccessibleId": prop(id),
			"Description": prop(v.description()), "Locale": prop(""), "HelpText": prop(""),
		}, nil
	case applicationInterface:
		if v.application {
			return map[string]dbus.Variant{
				"ToolkitName": prop("Weld"), "Version": prop(""), "ToolkitVersion": prop(""),
				"AtspiVersion": prop("2.1"), "InterfaceVersion": prop(uint32(1)), "Id": prop(v.bridge.id.Load()),
			}, nil
		}
	case componentInterface:
		if !v.application {
			return map[string]dbus.Variant{"version": prop(uint32(1))}, nil
		}
	case actionInterface:
		if v.hasAction() {
			return map[string]dbus.Variant{"version": prop(uint32(1)), "NActions": prop(v.actionCount())}, nil
		}
	}
	return nil, new(dbus.MakeUnknownInterfaceError(iface))
}

type accessible struct{ *Bridge }

func (a accessible) GetChildren(msg dbus.Message) ([]reference, *dbus.Error) {
	v, err := a.messageView(msg)
	if err != nil {
		return nil, err
	}
	children := v.children()
	refs := make([]reference, 0, len(children))
	for _, id := range children {
		refs = append(refs, a.ref(id))
	}
	return refs, nil
}

func (a accessible) GetChildAtIndex(msg dbus.Message, index int32) (reference, *dbus.Error) {
	v, err := a.messageView(msg)
	if err != nil {
		return nullReference, err
	}
	children := v.children()
	if index < 0 || int(index) >= len(children) {
		return nullReference, nil
	}
	return a.ref(children[index]), nil
}

func (a accessible) GetIndexInParent(msg dbus.Message) (int32, *dbus.Error) {
	v, err := a.messageView(msg)
	if err != nil {
		return -1, err
	}
	if v.application {
		return a.registryIndex(), nil
	}
	if v.node.Parent == "" {
		return int32(slices.Index(v.tree.Roots(), v.node.ID)), nil
	}
	return int32(slices.Index(v.tree.Children(v.node.Parent), v.node.ID)), nil
}

type registryIndexLookup struct {
	done  chan struct{}
	index int32
}

// registryIndex uses the live desktop ordering. The registry may remove or
// reorder other applications without changing this application's Id.
func (b *Bridge) registryIndex() int32 {
	ctx, cancel := context.WithTimeout(b.ctx, requestTimeout)
	defer cancel()

	b.indexMu.Lock()
	lookup := b.index
	if lookup == nil {
		lookup = &registryIndexLookup{done: make(chan struct{}), index: -1}
		b.index = lookup
		// Context bounds the reply but not a godbus transport write. Share
		// the pending lookup until it finishes so a blocked write cannot
		// hold up callers or accumulate writers.
		go b.lookupRegistryIndex(ctx, lookup)
	}
	b.indexMu.Unlock()

	select {
	case <-lookup.done:
		return lookup.index
	case <-ctx.Done():
		return -1
	}
}

func (b *Bridge) lookupRegistryIndex(ctx context.Context, lookup *registryIndexLookup) {
	var children []reference
	registry := b.conn.Object(b.registry.Bus, b.registry.Path)
	if err := registry.CallWithContext(ctx, accessibleInterface+".GetChildren", 0).Store(&children); err == nil {
		lookup.index = int32(slices.Index(children, b.self))
	}
	b.indexMu.Lock()
	b.index = nil
	close(lookup.done)
	b.indexMu.Unlock()
}

func (a accessible) GetRole(msg dbus.Message) (uint32, *dbus.Error) {
	v, err := a.messageView(msg)
	role, _ := v.role()
	return role, err
}

func (a accessible) GetRoleName(msg dbus.Message) (string, *dbus.Error) {
	v, err := a.messageView(msg)
	_, name := v.role()
	return name, err
}

func (a accessible) GetLocalizedRoleName(msg dbus.Message) (string, *dbus.Error) {
	return a.GetRoleName(msg)
}

func (a accessible) GetState(msg dbus.Message) ([]uint32, *dbus.Error) {
	v, err := a.messageView(msg)
	return v.states(), err
}

func (a accessible) GetInterfaces(msg dbus.Message) ([]string, *dbus.Error) {
	v, err := a.messageView(msg)
	return v.interfaces(), err
}

func (a accessible) GetApplication(msg dbus.Message) (reference, *dbus.Error) {
	if _, err := a.messageView(msg); err != nil {
		return nullReference, err
	}
	return a.self, nil
}

func (a accessible) GetAttributes(msg dbus.Message) (map[string]string, *dbus.Error) {
	_, err := a.messageView(msg)
	return map[string]string{}, err
}

type relation struct {
	Type    uint32
	Targets []reference
}

func (a accessible) GetRelationSet(msg dbus.Message) ([]relation, *dbus.Error) {
	_, err := a.messageView(msg)
	return []relation{}, err
}

type application struct{}

func (application) GetLocale(uint32) (string, *dbus.Error) { return "", nil }

// This application has no peer-to-peer endpoint; clients stay on the bus.
func (application) GetApplicationBusAddress() (string, *dbus.Error) { return "", nil }

type properties struct{ *Bridge }

func (p properties) GetAll(msg dbus.Message, iface string) (map[string]dbus.Variant, *dbus.Error) {
	v, err := p.messageView(msg)
	if err != nil {
		return nil, err
	}
	return v.properties(iface)
}

func (p properties) Get(msg dbus.Message, iface, name string) (dbus.Variant, *dbus.Error) {
	props, err := p.GetAll(msg, iface)
	if err != nil {
		return dbus.Variant{}, err
	}
	if value, ok := props[name]; ok {
		return value, nil
	}
	return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", nil)
}

func (p properties) Set(msg dbus.Message, sender dbus.Sender, iface, name string, value dbus.Variant) *dbus.Error {
	if _, err := p.Get(msg, iface, name); err != nil {
		return err
	}
	if iface != applicationInterface || name != "Id" {
		return dbus.NewError("org.freedesktop.DBus.Error.PropertyReadOnly", nil)
	}
	if string(sender) != p.registry.Bus {
		return dbus.NewError("org.freedesktop.DBus.Error.AccessDenied", nil)
	}
	id, ok := value.Value().(int32)
	if !ok {
		return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", nil)
	}
	p.id.Store(id)
	return nil
}

type introspection struct{ *Bridge }

func (i introspection) Introspect(msg dbus.Message) (string, *dbus.Error) {
	v, err := i.messageView(msg)
	if err != nil {
		return "", err
	}
	node := introspect.Node{Interfaces: []introspect.Interface{
		{Name: propertiesInterface, Methods: introspect.Methods(properties{i.Bridge})},
	}}
	for _, name := range v.interfaces() {
		iface := introspect.Interface{Name: name, Methods: introspect.Methods(i.implementation(name))}
		props, _ := v.properties(name)
		for _, key := range slices.Sorted(maps.Keys(props)) {
			access := "read"
			if name == applicationInterface && key == "Id" {
				access = "readwrite"
			}
			iface.Properties = append(iface.Properties, introspect.Property{Name: key, Type: props[key].Signature().String(), Access: access})
		}
		node.Interfaces = append(node.Interfaces, iface)
	}
	return introspect.NewIntrospectable(&node).Introspect()
}

func (b *Bridge) implementation(iface string) any {
	switch iface {
	case accessibleInterface:
		return accessible{b}
	case applicationInterface:
		return application{}
	case componentInterface:
		return component{b}
	case actionInterface:
		return actionMethods{b}
	case propertiesInterface:
		return properties{b}
	case introspectInterface:
		return introspection{b}
	}
	panic("atspi: unknown export interface")
}

func (b *Bridge) export(conn *dbus.Conn) error {
	for _, iface := range []string{accessibleInterface, applicationInterface, propertiesInterface, introspectInterface} {
		if err := conn.Export(b.implementation(iface), rootPath, iface); err != nil {
			return err
		}
	}
	for _, iface := range []string{accessibleInterface, componentInterface, actionInterface, propertiesInterface, introspectInterface} {
		if err := conn.ExportSubtree(b.implementation(iface), nodeBase, iface); err != nil {
			return err
		}
	}
	return nil
}
