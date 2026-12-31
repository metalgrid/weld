//go:build linux && !android

package tray

import (
	"context"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/sessionbus"
)

const (
	watcherName           = "org.kde.StatusNotifierWatcher"
	watcherPath           = dbus.ObjectPath("/StatusNotifierWatcher")
	watchItemPath         = string(itemPath)
	watchBusName          = "org.freedesktop.DBus"
	watchBusPath          = dbus.ObjectPath("/org/freedesktop/DBus")
	watchProperties       = propertiesInterface
	hostProperty          = "IsStatusNotifierHostRegistered"
	itemsProperty         = "RegisteredStatusNotifierItems"
	watchHandshakeTimeout = 2 * time.Second
	watchRPCTimeout       = time.Second
)

func run(ctx context.Context, initial *Config, updates <-chan *Config, host func(bool), send func(Action) bool) {
	worker := trayWatcher{host: host, signals: watchSignals{wake: make(chan struct{}, 1)}}
	worker.serve(ctx, initial, updates, send)
	// There is no timer polling when the session bus itself is unavailable.
	<-ctx.Done()
}

type trayWatcher struct {
	conn       *dbus.Conn
	socket     net.Conn
	host       func(bool)
	signals    watchSignals
	seen       watchChanges
	owner      string
	resolved   bool
	registered bool
	confirmed  bool
	available  bool
}

func (w *trayWatcher) serve(ctx context.Context, initial *Config, updates <-chan *Config, send func(Action) bool) {
	if !w.connect(ctx) {
		return
	}
	defer w.conn.Close()
	defer w.socket.Close()
	defer w.setAvailable(false)
	stop := context.AfterFunc(ctx, func() { _ = w.socket.Close() })
	defer stop()

	item, err := exportItem(w.conn, initial, send)
	if err != nil {
		return
	}
	w.refresh(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.conn.Context().Done():
			return
		case <-w.signals.wake:
			w.refresh(ctx)
		case config := <-updates:
			if err := item.update(config); err != nil {
				return
			}
		}
	}
}

// traySocket bounds outgoing messages, including calls and signals emitted by
// godbus outside the lifecycle worker. Closing the socket interrupts both I/O
// directions without waiting for godbus's output lock.
type traySocket struct{ net.Conn }

func (s traySocket) Write(data []byte) (int, error) {
	if err := s.SetWriteDeadline(time.Now().Add(watchRPCTimeout)); err != nil {
		return 0, err
	}
	n, err := s.Conn.Write(data)
	if err != nil {
		// A partial message leaves the D-Bus stream unusable.
		_ = s.Close()
	}
	return n, err
}

func (w *trayWatcher) connect(ctx context.Context) bool {
	handshake, cancel := context.WithTimeout(ctx, watchHandshakeTimeout)
	defer cancel()
	raw, err := sessionbus.Dial(handshake)
	if err != nil {
		return false
	}
	stop := context.AfterFunc(handshake, func() { _ = raw.Close() })
	defer stop()

	conn, err := dbus.NewConn(traySocket{raw}, dbus.WithContext(ctx), dbus.WithSignalHandler(&w.signals))
	if err != nil {
		_ = raw.Close()
		return false
	}
	if conn.Auth([]dbus.Auth{dbus.AuthExternal(strconv.Itoa(os.Geteuid()))}) != nil || conn.Hello() != nil ||
		!w.subscribe(handshake, conn) || handshake.Err() != nil || !stop() {
		_ = raw.Close()
		_ = conn.Close()
		return false
	}
	w.conn = conn
	w.socket = raw
	w.signals.mu.Lock()
	name := conn.Names()[0]
	// Plasma and GNOME AppIndicator use different separators for the same
	// unique bus name and object path. Neither a name nor a path alone proves registration.
	w.signals.itemIDs = [2]string{name + watchItemPath, name + "@" + watchItemPath}
	w.signals.mu.Unlock()
	return true
}

func (w *trayWatcher) subscribe(ctx context.Context, conn *dbus.Conn) bool {
	// Install every match before the initial GetNameOwner. The bus matches
	// the watcher's well-known name to its current owner at signal delivery.
	return conn.AddMatchSignalContext(ctx,
		dbus.WithMatchSender(watchBusName), dbus.WithMatchInterface(watchBusName),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchObjectPath(watchBusPath), dbus.WithMatchArg(0, watcherName),
	) == nil && conn.AddMatchSignalContext(ctx,
		dbus.WithMatchSender(watcherName), dbus.WithMatchInterface(watcherName), dbus.WithMatchObjectPath(watcherPath),
	) == nil && conn.AddMatchSignalContext(ctx,
		dbus.WithMatchSender(watcherName), dbus.WithMatchInterface(watchProperties),
		dbus.WithMatchMember("PropertiesChanged"), dbus.WithMatchObjectPath(watcherPath), dbus.WithMatchArg(0, watcherName),
	) == nil
}

func (w *trayWatcher) currentOwner(ctx context.Context) string {
	var owner string
	if w.conn.BusObject().CallWithContext(ctx, watchBusName+".GetNameOwner", 0, watcherName).Store(&owner) != nil ||
		!strings.HasPrefix(owner, ":") || len(owner) == 1 {
		return ""
	}
	return owner
}

func (w *trayWatcher) refresh(ctx context.Context) {
	before := w.signals.snapshot()
	if !w.resolved || before.owner != w.seen.owner {
		w.setAvailable(false)
		w.registered = false
		w.confirmed = false
		lookup, cancel := context.WithTimeout(ctx, watchRPCTimeout)
		owner := w.currentOwner(lookup)
		cancel()
		if !w.signals.watchOwner(before.owner, owner) {
			return // A newer owner change is already queued.
		}
		w.resolved = true
		w.owner = owner
	}
	if before.itemLoss != w.seen.itemLoss {
		// A snapshot can omit an item while the watcher registers it.
		// An explicit removal invalidates even an unconfirmed registration.
		if w.confirmed || before.removed != w.seen.removed {
			w.registered = false
			w.confirmed = false
		}
		w.setAvailable(false)
	}
	if before.hostLoss != w.seen.hostLoss {
		w.setAvailable(false)
	}
	w.seen = before
	if w.owner == "" {
		return
	}

	// Use the unique owner so no request can move to a successor partway
	// through registration or verification. Never activate a missing watcher.
	watcher := w.conn.Object(w.owner, watcherPath)
	if !w.registered {
		register, cancel := context.WithTimeout(ctx, watchRPCTimeout)
		err := watcher.CallWithContext(register, watcherName+".RegisterStatusNotifierItem", dbus.FlagNoAutoStart, watchItemPath).Store()
		cancel()
		if err != nil {
			return
		}
		w.registered = true
	}

	verify := w.signals.snapshot()
	if verify.owner != before.owner || verify.itemLoss != before.itemLoss {
		w.setAvailable(false)
		return
	}
	check, cancel := context.WithTimeout(ctx, watchRPCTimeout)
	defer cancel()
	var properties map[string]dbus.Variant
	err := watcher.CallWithContext(check, watchProperties+".GetAll", dbus.FlagNoAutoStart, watcherName).Store(&properties)
	items, _ := properties[itemsProperty].Value().([]string)
	host, _ := properties[hostProperty].Value().(bool)
	if err != nil || !w.signals.containsItem(items) || w.currentOwner(check) != w.owner {
		w.setAvailable(false)
		return
	}
	// Signals sent ahead of the owner barrier have already been recorded
	// synchronously by the reader. A raced change schedules another check.
	after := w.signals.snapshot()
	if after.owner != before.owner || after.itemLoss != before.itemLoss || after.hostLoss != before.hostLoss || ctx.Err() != nil {
		w.setAvailable(false)
		return
	}
	if after == verify && w.conn.Connected() {
		w.confirmed = true
		w.setAvailable(host)
	} else if !host {
		w.setAvailable(false)
	}
}

func (w *trayWatcher) setAvailable(available bool) {
	if w.available != available {
		w.available = available
		w.host(available)
	}
}

type watchChanges struct {
	owner, itemLoss, removed, hostLoss, properties uint64
}

// watchSignals runs on the D-Bus reader, before subsequent RPC replies can be
// delivered. The wake-up can coalesce, but generations retain owner changes
// and losses even if the same watcher or host returns before the worker wakes.
type watchSignals struct {
	mu      sync.Mutex
	changes watchChanges
	owner   string
	itemIDs [2]string
	wake    chan struct{}
}

func (s *watchSignals) snapshot() watchChanges {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changes
}

func (s *watchSignals) watchOwner(generation uint64, owner string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.changes.owner != generation {
		return false
	}
	s.owner = owner
	return true
}

func (s *watchSignals) DeliverSignal(_, _ string, signal *dbus.Signal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if signal.Sender == watchBusName && signal.Path == watchBusPath && signal.Name == watchBusName+".NameOwnerChanged" &&
		len(signal.Body) == 3 && signal.Body[0] == watcherName {
		s.changes.owner++
		s.owner = ""
	} else if s.owner == "" || signal.Sender != s.owner || signal.Path != watcherPath {
		return
	} else {
		switch signal.Name {
		case watcherName + ".StatusNotifierItemRegistered", watcherName + ".StatusNotifierItemUnregistered":
			if len(signal.Body) != 1 || (signal.Body[0] != s.itemIDs[0] && signal.Body[0] != s.itemIDs[1]) {
				return
			}
			if signal.Name == watcherName+".StatusNotifierItemUnregistered" {
				s.changes.removed++
				s.changes.itemLoss++
			}
		case watcherName + ".StatusNotifierHostRegistered":
		case watcherName + ".StatusNotifierHostUnregistered":
			s.changes.hostLoss++
		case watchProperties + ".PropertiesChanged":
			if !s.propertyChange(signal.Body) {
				return
			}
		default:
			return
		}
		s.changes.properties++
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *watchSignals) containsItem(items []string) bool {
	return slices.Contains(items, s.itemIDs[0]) || slices.Contains(items, s.itemIDs[1])
}

func (s *watchSignals) propertyChange(body []any) bool {
	if len(body) != 3 || body[0] != watcherName {
		return false
	}
	changed, _ := body[1].(map[string]dbus.Variant)
	invalidated, _ := body[2].([]string)
	relevant := slices.Contains(invalidated, hostProperty) || slices.Contains(invalidated, itemsProperty)
	if value, ok := changed[hostProperty]; ok {
		relevant = true
		if host, _ := value.Value().(bool); !host {
			s.changes.hostLoss++
		}
	}
	if value, ok := changed[itemsProperty]; ok {
		relevant = true
		if items, _ := value.Value().([]string); !s.containsItem(items) {
			s.changes.itemLoss++
		}
	}
	return relevant
}
