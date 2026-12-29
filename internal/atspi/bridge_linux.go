// Package atspi exposes immutable Weld accessibility snapshots over the Linux
// accessibility bus. It never reads or calls widgets. Open once per application,
// Publish after each accessibility update, and Close at application shutdown.
// A bus failure is optional to the caller: it can run the UI without a bridge.
//
// A synthetic Application root contains the window trees. Node paths are stable
// for the same semantic IDs on a connection. Application snapshots scope IDs to
// the window lifetime, and a root replacement scopes IDs to the new tree.
// Producers must not derive IDs or labels from private editor contents.
//
// This is a query-based bridge. It does not publish cache
// or accessibility events, infer screen or parent coordinates, expose editor
// text/value/preedit, or implement text editing, hit testing, or scrolling.
// Registration is not automatically retried after bus loss. The transport is
// local Unix D-Bus only; no session autolaunch or settings changes are performed.
package atspi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

const (
	rootPath        dbus.ObjectPath = "/org/a11y/atspi/accessible/root"
	nodeBase        dbus.ObjectPath = "/org/a11y/atspi/accessible/node"
	registryName                    = "org.a11y.atspi.Registry"
	socketInterface                 = "org.a11y.atspi.Socket"
	startupTimeout                  = 2 * time.Second
	requestTimeout                  = 250 * time.Millisecond
)

type reference struct {
	Bus  string
	Path dbus.ObjectPath
}

// Bridge owns a private connection and exposes the latest published snapshot.
// A Bridge must not be copied. Publish and Close may be called concurrently.
type Bridge struct {
	name           string
	conn           *dbus.Conn
	transport      net.Conn
	self, registry reference
	ready          atomic.Bool
	id             atomic.Int32
	snapshot       atomic.Pointer[semantics.Snapshot]

	indexMu sync.Mutex
	index   *registryIndexLookup

	ctx         context.Context
	cancel      context.CancelFunc
	dispatch    func(context.Context, ui.ID, semantics.Action) bool
	cooperative bool
	busy        atomic.Bool
	closeOnce   sync.Once
	closeErr    error
}

// Open registers an application root. The supplied context bounds startup, not
// the lifetime of the bridge. If no accessibility bus or registry is available,
// Open returns an error and the caller can continue without a bridge.
//
// dispatch may be nil for a read-only bridge. Otherwise it must promptly honor
// context cancellation and should only enqueue UI work, returning whether it
// accepted the request. There is at most one callback in flight; busy or timed
// out requests return false. A new snapshot can arrive after the permission
// check, so the UI consumer must revalidate at execution time.
func Open(ctx context.Context, name string, dispatch func(context.Context, ui.ID, semantics.Action) bool) (*Bridge, error) {
	return open(ctx, &Bridge{name: name, dispatch: dispatch})
}

// OpenWithActionHandoff registers an application root using an
// ActionHandoff.Request callback. The callback must refuse canceled requests
// before dispatch and return the actual result once dispatch starts. Unlike
// Open, the bridge waits for that result even after timeout or shutdown.
func OpenWithActionHandoff(ctx context.Context, name string, dispatch func(context.Context, ui.ID, semantics.Action) bool) (*Bridge, error) {
	return open(ctx, &Bridge{name: name, dispatch: dispatch, cooperative: true})
}

func open(ctx context.Context, b *Bridge) (*Bridge, error) {
	if b.name == "" || !utf8.ValidString(b.name) || strings.ContainsRune(b.name, 0) {
		return nil, errors.New("atspi: invalid application name")
	}
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	address := os.Getenv("AT_SPI_BUS_ADDRESS")
	if address == "" {
		session, transport, err := connect(ctx, os.Getenv("DBUS_SESSION_BUS_ADDRESS"), nil)
		if err != nil {
			return nil, fmt.Errorf("atspi: connect to session bus: %w", err)
		}
		stop := context.AfterFunc(ctx, func() { _ = transport.Close() })
		err = session.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&address)
		stop()
		_ = transport.Close()
		_ = session.Close()
		if err != nil {
			return nil, fmt.Errorf("atspi: find accessibility bus: %w", err)
		}
	}
	if err := b.connect(ctx, address); err != nil {
		return nil, fmt.Errorf("atspi: connect to accessibility bus: %w", err)
	}
	// godbus call contexts bound replies, but not a blocked transport write.
	stopStartup := context.AfterFunc(ctx, func() { _ = b.transport.Close() })
	defer stopStartup()
	if err := b.register(ctx); err != nil {
		_ = b.Close()
		return nil, err
	}
	if !stopStartup() || ctx.Err() != nil {
		_ = b.Close()
		return nil, fmt.Errorf("atspi: register application: %w", ctx.Err())
	}
	return b, nil
}

func (b *Bridge) connect(ctx context.Context, address string) error {
	conn, transport, err := connect(ctx, address, b.export)
	if err != nil {
		return err
	}
	b.conn, b.transport = conn, transport
	b.id.Store(-1)
	b.ctx, b.cancel = context.WithCancel(conn.Context())
	return nil
}

// connect dials only local Unix addresses, without triggering session autolaunch.
// prepare installs all exports before Auth starts the receiver: godbus's default
// handler does not synchronize subtree lookups with interface changes.
func connect(ctx context.Context, address string, prepare func(*dbus.Conn) error) (*dbus.Conn, net.Conn, error) {
	var failures []error
	for candidate := range strings.SplitSeq(address, ";") {
		fields, ok := strings.CutPrefix(candidate, "unix:")
		if !ok {
			continue
		}
		for field := range strings.SplitSeq(fields, ",") {
			key, value, ok := strings.Cut(field, "=")
			if !ok || (key != "path" && key != "abstract") || value == "" {
				continue
			}
			path, err := url.PathUnescape(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid Unix bus address: %w", err)
			}
			if strings.ContainsRune(path, 0) || (key == "path" && !strings.HasPrefix(path, "/")) {
				return nil, nil, errors.New("invalid Unix bus socket path")
			}
			if key == "abstract" {
				path = "@" + path
			}
			var dialer net.Dialer
			raw, err := dialer.DialContext(ctx, "unix", path)
			if err != nil {
				failures = append(failures, err)
				break
			}
			stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
			conn, err := dbus.NewConn(raw)
			if err == nil && prepare != nil {
				err = prepare(conn)
			}
			if err == nil {
				err = conn.Auth([]dbus.Auth{dbus.AuthExternal(fmt.Sprint(os.Geteuid()))})
			}
			if err == nil {
				err = conn.Hello()
			}
			stop()
			if err == nil {
				err = ctx.Err()
			}
			if err == nil {
				return conn, raw, nil
			}
			_ = raw.Close()
			if conn != nil {
				_ = conn.Close()
			}
			failures = append(failures, err)
			break
		}
	}
	if len(failures) == 0 {
		return nil, nil, errors.New("no local Unix bus address")
	}
	return nil, nil, errors.Join(failures...)
}

func (b *Bridge) register(ctx context.Context) error {
	b.self = reference{b.conn.Names()[0], rootPath}
	bus := b.conn.BusObject()
	var owner string
	lookup := func() error {
		return bus.CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, registryName).Store(&owner)
	}
	err := lookup()
	if fault, ok := errors.AsType[dbus.Error](err); ok && fault.Name == "org.freedesktop.DBus.Error.NameHasNoOwner" {
		err = bus.CallWithContext(ctx, "org.freedesktop.DBus.StartServiceByName", 0, registryName, uint32(0)).Err
		if err == nil {
			err = lookup()
		}
	}
	if err != nil {
		return fmt.Errorf("atspi: find registry: %w", err)
	}
	b.registry = reference{owner, rootPath}
	// Publish both references and the dispatch context before handling calls.
	// Embed may itself trigger the registry's Application.Id write.
	b.ready.Store(true)
	var socket reference
	if err := b.conn.Object(owner, rootPath).CallWithContext(ctx, socketInterface+".Embed", 0, b.self).Store(&socket); err != nil {
		return fmt.Errorf("atspi: embed application: %w", err)
	}
	if socket != b.registry {
		return errors.New("atspi: unexpected registry root from Embed")
	}
	return nil
}

// Publish atomically replaces the whole tree. A zero snapshot clears the tree.
func (b *Bridge) Publish(snapshot semantics.Snapshot) {
	b.snapshot.Store(&snapshot)
}

// Close cancels dispatch and unregisters the application. It does not wait for
// UI callbacks. Disconnect also removes the application if Unembed cannot run.
func (b *Bridge) Close() error {
	b.closeOnce.Do(func() {
		b.cancel()
		// registryd's Unembed drops the application without sending a reply.
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		stop := context.AfterFunc(ctx, func() { _ = b.transport.Close() })
		defer stop()
		if b.registry.Bus != "" {
			// A send racing disconnect can return a Call with no Done channel.
			b.conn.Object(b.registry.Bus, rootPath).GoWithContext(ctx, socketInterface+".Unembed", dbus.FlagNoReplyExpected, nil, b.self)
		}
		// Close the socket first to release any D-Bus writer blocked on it.
		_ = b.transport.Close()
		b.closeErr = b.conn.Close()
		if errors.Is(b.closeErr, net.ErrClosed) {
			b.closeErr = nil
		}
	})
	return b.closeErr
}

func (b *Bridge) forward(path dbus.ObjectPath, action semantics.Action) bool {
	if !b.ready.Load() || b.dispatch == nil || b.ctx.Err() != nil || !b.busy.CompareAndSwap(false, true) {
		return false
	}
	ctx, cancel := context.WithTimeout(b.ctx, requestTimeout)
	defer cancel()
	dispatch := func() bool {
		// Load the latest snapshot immediately before forwarding, never the
		// snapshot used to describe an action in a previous client request.
		n, ok := b.view(path)
		return ok && n.permits(action) && ctx.Err() == nil && b.dispatch(ctx, n.node.ID, action)
	}
	if b.cooperative {
		defer b.busy.Store(false)
		// Only the handoff knows whether cancellation beat UI dispatch.
		return dispatch()
	}

	result := make(chan bool, 1)
	go func() {
		accepted := dispatch()
		b.busy.Store(false)
		result <- accepted
	}()
	select {
	case accepted := <-result:
		return ctx.Err() == nil && accepted
	case <-ctx.Done():
		return false
	}
}
