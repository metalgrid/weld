//go:build linux && !android

package tray

import (
	"slices"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	menuPath      dbus.ObjectPath = "/MenuBar"
	menuInterface                 = "com.canonical.dbusmenu"
	menuRootID    int32           = 0

	// These limits bound work driven by clients, not the trusted menu snapshot.
	maxMenuBatch             = 1024
	maxMenuPropertyNames     = 64
	maxMenuPropertyNameBytes = 128
)

type menu struct{ item *item }

type menuLayout struct {
	ID         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}

type menuEntryProperties struct {
	ID         int32
	Properties map[string]dbus.Variant
}

type menuEvent struct {
	ID        int32
	Name      string
	Data      dbus.Variant
	Timestamp uint32
}

func (i *item) exportMenu() error {
	values := map[string]dbus.Variant{
		"Version":       dbus.MakeVariant(uint32(3)),
		"TextDirection": dbus.MakeVariant("ltr"),
		"Status":        dbus.MakeVariant("normal"),
		"IconThemePath": dbus.MakeVariant([]string{}),
	}
	props := &wireProperties{menuInterface, func() map[string]dbus.Variant { return values }}
	iface := introspect.Interface{
		Name: menuInterface,
		Signals: []introspect.Signal{
			{Name: "LayoutUpdated", Args: []introspect.Arg{{Name: "revision", Type: "u"}, {Name: "parent", Type: "i"}}},
			{Name: "ItemsPropertiesUpdated", Args: []introspect.Arg{{Name: "updatedProps", Type: "a(ia{sv})"}, {Name: "removedProps", Type: "a(ias)"}}},
			{Name: "ItemActivationRequested", Args: []introspect.Arg{{Name: "id", Type: "i"}, {Name: "timestamp", Type: "u"}}},
		},
	}
	return i.exportObject(menuPath, &menu{i}, props, iface, nil)
}

func (m *menu) GetLayout(msg dbus.Message, id, depth int32, names []string) (uint32, menuLayout, *dbus.Error) {
	if !hasSignature(msg, "iias") || depth < -1 || !validPropertyNames(names) {
		return 0, menuLayout{}, invalidArgs("invalid layout arguments")
	}
	snapshot := m.item.current.Load()
	entry, found := snapshot.menuItem(id)
	if !found {
		return 0, menuLayout{}, invalidArgs("unknown menu ID")
	}
	layout := menuLayout{ID: id, Properties: menuProperties(entry, names)}
	if id == menuRootID && depth != 0 {
		layout.Children = make([]dbus.Variant, 0, len(snapshot.Items))
		for _, child := range snapshot.Items {
			layout.Children = append(layout.Children, dbus.MakeVariant(menuLayout{ID: child.ID, Properties: menuProperties(child, names)}))
		}
	}
	return snapshot.Revision, layout, nil
}

func (m *menu) GetGroupProperties(msg dbus.Message, ids []int32, names []string) ([]menuEntryProperties, *dbus.Error) {
	if !hasSignature(msg, "aias") || len(ids) > maxMenuBatch || !validPropertyNames(names) {
		return nil, invalidArgs("invalid property group arguments")
	}
	snapshot := m.item.current.Load()
	if len(ids) == 0 {
		result := make([]menuEntryProperties, 0, len(snapshot.Items)+1)
		result = append(result, menuEntryProperties{menuRootID, menuProperties(Item{}, names)})
		for _, entry := range snapshot.Items {
			result = append(result, menuEntryProperties{entry.ID, menuProperties(entry, names)})
		}
		return result, nil
	}
	result := make([]menuEntryProperties, 0, len(ids))
	for _, id := range ids {
		if entry, found := snapshot.menuItem(id); found {
			result = append(result, menuEntryProperties{id, menuProperties(entry, names)})
		}
	}
	return result, nil
}

func (m *menu) GetProperty(msg dbus.Message, id int32, name string) (dbus.Variant, *dbus.Error) {
	if !hasSignature(msg, "is") || len(name) > maxMenuPropertyNameBytes {
		return dbus.Variant{}, invalidArgs("invalid property arguments")
	}
	entry, found := m.item.current.Load().menuItem(id)
	if !found {
		return dbus.Variant{}, invalidArgs("unknown menu ID")
	}
	if value, found := menuProperties(entry, []string{name})[name]; found {
		return value, nil
	}
	if value, found := menuPropertyDefaults[name]; found {
		return value, nil
	}
	return dbus.Variant{}, invalidArgs("unknown menu property")
}

func (m *menu) Event(msg dbus.Message, id int32, name string, _ dbus.Variant, _ uint32) *dbus.Error {
	if !hasSignature(msg, "isvu") {
		return invalidArgs("invalid event arguments")
	}
	return m.event(m.item.current.Load(), id, name)
}

func (m *menu) EventGroup(msg dbus.Message, events []menuEvent) ([]int32, *dbus.Error) {
	if !hasSignature(msg, "a(isvu)") || len(events) > maxMenuBatch {
		return nil, invalidArgs("invalid event group arguments")
	}
	snapshot := m.item.current.Load()
	var failed []int32
	var known bool
	for _, event := range events {
		if _, found := snapshot.menuItem(event.ID); found {
			known = true
		}
		if err := m.event(snapshot, event.ID, event.Name); err != nil {
			failed = append(failed, event.ID)
		}
	}
	if len(events) != 0 && !known {
		return nil, invalidArgs("no known menu IDs")
	}
	return failed, nil
}

func (m *menu) event(snapshot *itemSnapshot, id int32, name string) *dbus.Error {
	entry, found := snapshot.menuItem(id)
	if !found {
		return invalidArgs("unknown menu ID")
	}
	switch name {
	case "clicked":
		if id == menuRootID || entry.Separator {
			return invalidArgs("menu ID cannot be activated")
		}
		return m.item.admit(snapshot.Revision, id)
	case "hovered", "opened", "closed":
		return nil
	default:
		return invalidArgs("unsupported menu event")
	}
}

func (m *menu) AboutToShow(msg dbus.Message, id int32) (bool, *dbus.Error) {
	if !hasSignature(msg, "i") {
		return false, invalidArgs("invalid about-to-show arguments")
	}
	if _, found := m.item.current.Load().menuItem(id); !found {
		return false, invalidArgs("unknown menu ID")
	}
	return false, nil
}

func (m *menu) AboutToShowGroup(msg dbus.Message, ids []int32) ([]int32, []int32, *dbus.Error) {
	if !hasSignature(msg, "ai") || len(ids) > maxMenuBatch {
		return nil, nil, invalidArgs("invalid about-to-show group arguments")
	}
	snapshot := m.item.current.Load()
	var failed []int32
	for _, id := range ids {
		if _, found := snapshot.menuItem(id); !found {
			failed = append(failed, id)
		}
	}
	if len(ids) != 0 && len(failed) == len(ids) {
		return nil, nil, invalidArgs("no known menu IDs")
	}
	return nil, failed, nil
}

func (s *itemSnapshot) menuItem(id int32) (Item, bool) {
	if id == menuRootID {
		return Item{}, true
	}
	entry, found := s.byID[id]
	return entry, found
}

var menuPropertyDefaults = map[string]dbus.Variant{
	"type":             dbus.MakeVariant("standard"),
	"label":            dbus.MakeVariant(""),
	"enabled":          dbus.MakeVariant(true),
	"visible":          dbus.MakeVariant(true),
	"icon-name":        dbus.MakeVariant(""),
	"icon-data":        dbus.MakeVariant([]byte{}),
	"shortcut":         dbus.MakeVariant([][]string{}),
	"toggle-type":      dbus.MakeVariant(""),
	"toggle-state":     dbus.MakeVariant(int32(-1)),
	"children-display": dbus.MakeVariant(""),
	"disposition":      dbus.MakeVariant("normal"),
}

// Layout and group replies can omit default values. Labels are plain text;
// DBusMenu otherwise treats a single underscore as a keyboard mnemonic.
func menuProperties(entry Item, names []string) map[string]dbus.Variant {
	properties := make(map[string]dbus.Variant)
	switch {
	case entry.ID == menuRootID:
		properties["children-display"] = dbus.MakeVariant("submenu")
	case entry.Separator:
		properties["type"] = dbus.MakeVariant("separator")
		properties["enabled"] = dbus.MakeVariant(false)
	case entry.Label != "":
		properties["label"] = dbus.MakeVariant(strings.ReplaceAll(entry.Label, "_", "__"))
	}
	if len(names) != 0 {
		for name := range properties {
			if !slices.Contains(names, name) {
				delete(properties, name)
			}
		}
	}
	return properties
}

func validPropertyNames(names []string) bool {
	if len(names) > maxMenuPropertyNames {
		return false
	}
	for _, name := range names {
		if len(name) == 0 || len(name) > maxMenuPropertyNameBytes {
			return false
		}
	}
	return true
}
