//go:build linux && !android

package picker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

// dialSessionBus only dials local Unix addresses. It never autolaunches a bus.
func dialSessionBus(ctx context.Context) (net.Conn, error) {
	dialer := net.Dialer{}
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if address == "" {
		if runtime := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(runtime) {
			return dialer.DialContext(ctx, "unix", filepath.Join(runtime, "bus"))
		}
		return nil, errors.New("no session bus address")
	}

	var dialErr error
	for candidate := range strings.SplitSeq(address, ";") {
		if socket := unixSocket(candidate); socket != "" {
			conn, err := dialer.DialContext(ctx, "unix", socket)
			if err == nil {
				return conn, nil
			}
			dialErr = err
		}
	}
	if dialErr != nil {
		return nil, dialErr
	}
	return nil, errors.New("no supported Unix session bus address")
}

func unixSocket(address string) string {
	fields, ok := strings.CutPrefix(address, "unix:")
	if !ok {
		return ""
	}
	var socket string
	for pair := range strings.SplitSeq(fields, ",") {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || (key != "path" && key != "abstract") {
			continue
		}
		name, err := url.PathUnescape(value)
		if err != nil || name == "" || strings.ContainsRune(name, 0) || socket != "" {
			return ""
		}
		if key == "abstract" {
			socket = "@" + name
		} else if filepath.IsAbs(name) {
			socket = name
		} else {
			return ""
		}
	}
	return socket
}

type portalBus struct {
	wire    net.Conn
	conn    *dbus.Conn
	request atomic.Pointer[portalRequest]
}

func (b *portalBus) connect(ctx context.Context) error {
	deadline, _ := ctx.Deadline()
	if err := b.wire.SetDeadline(deadline); err != nil {
		return fmt.Errorf("bound bus handshake: %w", err)
	}
	// godbus Auth and Hello do not take contexts. Interrupt socket operations
	// on cancellation, then leave reads unbounded once the handshake finishes.
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = b.wire.SetDeadline(time.Now())
		close(interrupted)
	})
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()

	conn, err := dbus.NewConn(b.wire,
		dbus.WithSignalHandler(b),
		dbus.WithOutgoingInterceptor(b.recordOpenSerial),
		dbus.WithIncomingInterceptor(b.attachOpenSender),
	)
	if err != nil {
		return fmt.Errorf("create private bus connection: %w", err)
	}
	b.conn = conn
	if err := b.handshake(ctx); err != nil {
		_ = conn.Close()
		return err
	}
	return nil
}

func (b *portalBus) handshake(ctx context.Context) error {
	if err := b.conn.Auth([]dbus.Auth{dbus.AuthExternal(strconv.Itoa(os.Geteuid()))}); err != nil {
		return fmt.Errorf("authenticate session bus: %w", err)
	}
	if err := b.conn.Hello(); err != nil {
		return fmt.Errorf("register on session bus: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.wire.SetReadDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear bus read deadline: %w", err)
	}
	return nil
}

func (b *portalBus) desktopOwner(ctx context.Context, activate bool) (string, error) {
	bus := b.conn.BusObject()
	var owner string
	err := bus.CallWithContext(ctx, busName+".GetNameOwner", 0, desktopName).Store(&owner)
	if e, ok := errors.AsType[dbus.Error](err); activate && ok && e.Name == busName+".Error.NameHasNoOwner" {
		var status uint32
		if err := bus.CallWithContext(ctx, busName+".StartServiceByName", 0, desktopName, uint32(0)).Store(&status); err != nil {
			return "", fmt.Errorf("activate portal: %w", err)
		}
		return b.desktopOwner(ctx, false)
	}
	if err != nil {
		return "", fmt.Errorf("resolve portal owner: %w", err)
	}
	if !strings.HasPrefix(owner, ":") || len(owner) == 1 {
		return "", errors.New("bus returned an invalid portal owner")
	}
	return owner, nil
}

func (b *portalBus) subscribe(ctx context.Context, r *portalRequest) error {
	b.request.Store(r)
	if err := b.conn.AddMatchSignalContext(ctx,
		dbus.WithMatchSender(busName), dbus.WithMatchInterface(busName),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchObjectPath(busPath),
		dbus.WithMatchArg(0, desktopName),
	); err != nil {
		return fmt.Errorf("watch portal owner: %w", err)
	}
	if err := b.conn.AddMatchSignalContext(ctx,
		dbus.WithMatchSender(r.owner), dbus.WithMatchInterface(requestInterface),
		dbus.WithMatchMember("Response"), dbus.WithMatchObjectPath(r.path),
	); err != nil {
		return fmt.Errorf("subscribe to portal response: %w", err)
	}
	// The owner could have disappeared before the owner watch was installed.
	owner, err := b.desktopOwner(ctx, false)
	if err != nil {
		return err
	}
	if owner != r.owner {
		return errors.New("portal owner changed during setup")
	}
	return nil
}

func (b *portalBus) open(ctx context.Context, r *portalRequest, parent, title string, options map[string]dbus.Variant) error {
	call := b.conn.Object(r.owner, desktopPath).CallWithContext(ctx, fileChooserInterface+".OpenFile", 0, parent, title, options)
	if call.Err != nil {
		if e, ok := errors.AsType[dbus.Error](call.Err); ok && strings.HasPrefix(e.Name, "org.freedesktop.portal.Error.") && e.Name != "org.freedesktop.portal.Error.NotImplemented" {
			return errFailed
		}
		return ErrUnavailable
	}
	if len(call.Body) != 2 || call.Body[0] != r.path || call.Body[1] != r.owner {
		return errors.New("portal returned an unexpected request path or sender")
	}
	return nil
}

func (b *portalBus) recordOpenSerial(msg *dbus.Message) {
	if r := b.request.Load(); r != nil && msg.Type == dbus.TypeMethodCall &&
		msg.Headers[dbus.FieldInterface].Value() == fileChooserInterface &&
		msg.Headers[dbus.FieldMember].Value() == "OpenFile" {
		r.openSerial.Store(msg.Serial())
	}
}

func (b *portalBus) attachOpenSender(msg *dbus.Message) {
	if r := b.request.Load(); r != nil && msg.Type == dbus.TypeMethodReply {
		serial, ok := msg.Headers[dbus.FieldReplySerial].Value().(uint32)
		if ok && serial != 0 && serial == r.openSerial.Load() {
			// godbus discards the sender header when delivering a Call. Add it
			// to this reply's local body before handing the Call to open.
			msg.Body = append(msg.Body, msg.Headers[dbus.FieldSender].Value())
		}
	}
}

func (b *portalBus) DeliverSignal(_, _ string, signal *dbus.Signal) {
	r := b.request.Load()
	if r == nil {
		return
	}
	switch signal.Name {
	case responseSignal:
		if signal.Sender != r.owner || signal.Path != r.path {
			return
		}
	case ownerChangedSignal:
		if signal.Sender != busName || signal.Path != busPath || len(signal.Body) != 3 ||
			signal.Body[0] != desktopName || signal.Body[1] != r.owner {
			return
		}
	default:
		return
	}
	// Keep the first terminal event, including a Response before the reply.
	select {
	case r.event <- signal:
	default:
	}
}

func (b *portalBus) wait(ctx context.Context, r *portalRequest) (*dbus.Signal, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case signal := <-r.event:
		return signal, nil
	case <-b.conn.Context().Done():
		// A terminal signal already received precedes the disconnect.
		select {
		case signal := <-r.event:
			return signal, nil
		default:
			return nil, errors.New("session bus disconnected")
		}
	}
}

func (b *portalBus) closeRequest(r *portalRequest, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if b.wire.SetWriteDeadline(deadline) == nil {
		// Cleanup is best effort; closing the private connection is the fallback.
		_ = b.conn.Object(r.owner, r.path).CallWithContext(ctx, requestInterface+".Close", 0).Err
	}
}
