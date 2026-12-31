//go:build linux && !android

package tray

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const itemPath dbus.ObjectPath = "/StatusNotifierItem"

const (
	itemInterface       = "org.kde.StatusNotifierItem"
	propertiesInterface = "org.freedesktop.DBus.Properties"
)

// The worker owns the connection and calls update serially. D-Bus methods may
// run concurrently and each reads exactly one immutable snapshot.
type item struct {
	conn    *dbus.Conn
	current atomic.Pointer[itemSnapshot]
	send    func(Action) bool
}

type itemSnapshot struct {
	*Config
	byID       map[int32]Item
	properties map[string]dbus.Variant
}

type iconPixmap struct {
	Width, Height int32
	ARGB          []byte
}

type toolTip struct {
	IconName    string
	IconPixmap  []iconPixmap
	Title, Text string
}

func newItemSnapshot(config *Config) *itemSnapshot {
	pixmaps := []iconPixmap{}
	if len(config.ARGB) != 0 {
		pixmaps = append(pixmaps, iconPixmap{config.Width, config.Height, config.ARGB})
	}
	snapshot := &itemSnapshot{
		Config: config,
		byID:   make(map[int32]Item, len(config.Items)),
		properties: map[string]dbus.Variant{
			"Category":            dbus.MakeVariant("ApplicationStatus"),
			"Id":                  dbus.MakeVariant(config.ID),
			"Title":               dbus.MakeVariant(config.Title),
			"Status":              dbus.MakeVariant("Active"),
			"WindowId":            dbus.MakeVariant(int32(0)), // KDE's interface uses a signed int.
			"ItemIsMenu":          dbus.MakeVariant(false),
			"Menu":                dbus.MakeVariant(menuPath),
			"IconThemePath":       dbus.MakeVariant(""),
			"IconName":            dbus.MakeVariant(""),
			"IconPixmap":          dbus.MakeVariant(pixmaps),
			"OverlayIconName":     dbus.MakeVariant(""),
			"OverlayIconPixmap":   dbus.MakeVariant([]iconPixmap{}),
			"AttentionIconName":   dbus.MakeVariant(""),
			"AttentionIconPixmap": dbus.MakeVariant([]iconPixmap{}),
			"AttentionMovieName":  dbus.MakeVariant(""),
			"ToolTip":             dbus.MakeVariant(toolTip{Title: config.Title}),
		},
	}
	for _, entry := range config.Items {
		snapshot.byID[entry.ID] = entry
	}
	return snapshot
}

// exportItem exports the two tray objects. The caller registers the item with
// the watcher and owns the connection, including cleanup on a partial failure.
func exportItem(conn *dbus.Conn, config *Config, send func(Action) bool) (*item, error) {
	if conn == nil || config == nil || send == nil {
		return nil, errors.New("tray: item export requires a connection, config and action sender")
	}
	i := &item{conn: conn, send: send}
	i.current.Store(newItemSnapshot(config))
	if err := i.exportMenu(); err != nil {
		return nil, err
	}
	properties := &wireProperties{itemInterface, func() map[string]dbus.Variant {
		return i.current.Load().properties
	}}
	iface := introspect.Interface{
		Name: itemInterface,
		Signals: []introspect.Signal{
			{Name: "NewTitle"}, {Name: "NewIcon"}, {Name: "NewToolTip"},
			{Name: "NewAttentionIcon"}, {Name: "NewOverlayIcon"},
			{Name: "NewStatus", Args: []introspect.Arg{{Name: "status", Type: "s"}}},
		},
	}
	if err := i.exportObject(itemPath, i, properties, iface, map[string]prop.EmitType{
		"Id": prop.EmitTrue, "Title": prop.EmitTrue, "IconPixmap": prop.EmitInvalidates, "ToolTip": prop.EmitInvalidates,
	}); err != nil {
		return nil, err
	}
	return i, nil
}

func (i *item) update(config *Config) error {
	if config == nil {
		return errors.New("tray: cannot update item without a config")
	}
	next := newItemSnapshot(config)
	previous := i.current.Swap(next)
	changed := make(map[string]dbus.Variant)
	var invalidated []string
	var errs []error
	if previous.ID != next.ID {
		changed["Id"] = next.properties["Id"]
	}
	if previous.Title != next.Title {
		changed["Title"] = next.properties["Title"]
		invalidated = append(invalidated, "ToolTip")
		errs = append(errs, i.conn.Emit(itemPath, itemInterface+".NewTitle"), i.conn.Emit(itemPath, itemInterface+".NewToolTip"))
	}
	if previous.Width != next.Width || previous.Height != next.Height || !bytes.Equal(previous.ARGB, next.ARGB) {
		invalidated = append(invalidated, "IconPixmap")
		errs = append(errs, i.conn.Emit(itemPath, itemInterface+".NewIcon"))
	}
	if len(changed)+len(invalidated) > 0 {
		errs = append(errs, i.conn.Emit(itemPath, propertiesInterface+".PropertiesChanged", itemInterface, changed, invalidated))
	}
	if previous.Revision != next.Revision || !slices.Equal(previous.Items, next.Items) {
		errs = append(errs, i.conn.Emit(menuPath, menuInterface+".LayoutUpdated", next.Revision, menuRootID))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("tray: emit item updates: %w", err)
	}
	return nil
}

func (i *item) Activate(msg dbus.Message, _, _ int32) *dbus.Error {
	if !hasSignature(msg, "ii") {
		return invalidArgs("expected signed screen coordinates")
	}
	return i.admit(i.current.Load().Revision, OpenID)
}

// The host displays the exported menu. There are no secondary or scroll actions.
func (*item) ContextMenu(_, _ int32) *dbus.Error       { return nil }
func (*item) SecondaryActivate(_, _ int32) *dbus.Error { return nil }
func (*item) Scroll(_ int32, _ string) *dbus.Error     { return nil }

func (i *item) admit(revision uint32, id int32) *dbus.Error {
	if !i.send(Action{Revision: revision, ID: id}) {
		return dbus.MakeFailedError(errors.New("tray: action was not admitted"))
	}
	return nil
}

func (i *item) exportObject(path dbus.ObjectPath, methods any, properties *wireProperties, iface introspect.Interface, emits map[string]prop.EmitType) error {
	iface.Methods = introspect.Methods(methods)
	for name, value := range properties.values() {
		p := prop.Prop{Value: value.Value(), Emit: prop.EmitConst}
		if emit, ok := emits[name]; ok {
			p.Emit = emit
		}
		iface.Properties = append(iface.Properties, p.Introspection(name))
	}
	slices.SortFunc(iface.Properties, func(a, b introspect.Property) int { return cmp.Compare(a.Name, b.Name) })
	node := introspect.NewIntrospectable(&introspect.Node{
		Name:       string(path),
		Interfaces: []introspect.Interface{iface, prop.IntrospectData},
	})
	for _, entry := range []struct {
		name   string
		object any
	}{
		{iface.Name, methods},
		{propertiesInterface, properties},
		{"org.freedesktop.DBus.Introspectable", node},
	} {
		if err := i.conn.Export(entry.object, path, entry.name); err != nil {
			return fmt.Errorf("tray: export %s on %s: %w", entry.name, path, err)
		}
	}
	return nil
}

// Resolving Get and GetAll from the snapshot avoids a separate mutable
// property cache that could disagree with the current menu revision.
type wireProperties struct {
	name   string
	values func() map[string]dbus.Variant
}

func (p *wireProperties) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	if iface != p.name {
		return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownInterface", nil)
	}
	value, ok := p.values()[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", nil)
	}
	return value, nil
}

func (p *wireProperties) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != p.name {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownInterface", nil)
	}
	return p.values(), nil
}

func (p *wireProperties) Set(iface, name string, _ dbus.Variant) *dbus.Error {
	if _, err := p.Get(iface, name); err != nil {
		return err
	}
	return dbus.NewError("org.freedesktop.DBus.Error.PropertyReadOnly", nil)
}

// godbus Store can coerce some types before invoking a method; reject messages
// whose actual signature does not match the advertised interface.
func hasSignature(msg dbus.Message, want string) bool {
	sig, ok := msg.Headers[dbus.FieldSignature].Value().(dbus.Signature)
	return ok && sig.String() == want
}

func invalidArgs(message string) *dbus.Error {
	return dbus.NewError(dbus.ErrMsgInvalidArg.Name, []any{message})
}
