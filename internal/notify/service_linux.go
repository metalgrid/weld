//go:build linux && !android

package notify

import (
	"cmp"
	"context"
	"errors"
	"html"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/sessionbus"
)

const (
	notificationName = "org.freedesktop.Notifications"
	notificationPath = dbus.ObjectPath("/org/freedesktop/Notifications")
	busName          = "org.freedesktop.DBus"
	busPath          = dbus.ObjectPath("/org/freedesktop/DBus")
	operationTimeout = 2 * time.Second
	withdrawTimeout  = 500 * time.Millisecond
)

func run(ctx context.Context, initial Request, updates <-chan Request, emit func(Event)) {
	worker := notificationWorker{
		emit:     emit,
		revision: initial.Revision,
		signals:  notificationSignals{wake: make(chan struct{}, 1)},
	}
	defer worker.disconnect()
	err := worker.serve(ctx, initial, updates)
	if worker.terminal {
		return
	}
	// A later dismissal must not turn a failed replacement into success.
	cause := context.Cause(ctx)
	withdrawErr := worker.withdraw()
	if cause != nil {
		if cause == ErrDismiss {
			worker.finish(withdrawErr)
		}
	} else if err != nil {
		worker.finish(err)
	}
}

type notificationWorker struct {
	conn     *dbus.Conn
	socket   net.Conn
	owner    string
	server   dbus.BusObject
	caps     []string
	signals  notificationSignals
	emit     func(Event)
	id       uint32
	revision uint64
	keys     map[string]int
	terminal bool
}

func (w *notificationWorker) serve(ctx context.Context, initial Request, updates <-chan Request) error {
	ownerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := w.connect(ownerCtx, cancel); err != nil {
		return err
	}
	request := initial
	for {
		if err := w.publish(ownerCtx, request); err != nil {
			return err
		}
		for {
			if ctx.Err() != nil {
				return nil
			}
			disconnected := !w.conn.Connected()
			events, err := w.signals.take()
			if err != nil {
				return err
			}
			for _, event := range events {
				if ctx.Err() != nil {
					return nil
				}
				if event.id != w.id {
					continue
				}
				if event.closed {
					w.finish(nil)
					return nil
				}
				if index, ok := w.keys[event.key]; ok {
					w.keys = nil
					w.emit(Event{Kind: Action, Revision: w.revision, Index: index})
				}
			}
			if disconnected {
				return ErrUnavailable
			}
			select {
			case <-ctx.Done():
				return nil
			case <-w.conn.Context().Done():
				continue // Drain signals received before the connection closed.
			case <-w.signals.wake:
				continue
			case request = <-updates:
				w.revision, w.keys = request.Revision, nil
			}
			break
		}
	}
}

func (w *notificationWorker) connect(ctx context.Context, ownerLost context.CancelFunc) error {
	startup, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	raw, err := sessionbus.Dial(startup)
	if err != nil {
		return w.classify(startup, err, ErrUnavailable)
	}
	w.socket = raw
	stop := context.AfterFunc(startup, func() { _ = raw.Close() })
	defer stop()

	// The connection has its own lifetime so cancellation can still withdraw
	// a known notification from the same owner.
	w.conn, err = dbus.NewConn(notificationSocket{raw}, dbus.WithSignalHandler(&w.signals))
	if err != nil {
		return w.classify(startup, err, ErrUnavailable)
	}
	if err := w.conn.Auth([]dbus.Auth{dbus.AuthExternal(strconv.Itoa(os.Geteuid()))}); err != nil {
		return w.classify(startup, err, ErrUnavailable)
	}
	if err := w.conn.Hello(); err != nil {
		return w.classify(startup, err, ErrUnavailable)
	}

	// Subscribe before resolving the name, so a change racing GetNameOwner
	// cannot install a stale owner or cause a replay to its successor.
	if err := w.conn.AddMatchSignalContext(startup,
		dbus.WithMatchSender(busName), dbus.WithMatchInterface(busName), dbus.WithMatchObjectPath(busPath),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, notificationName),
	); err != nil {
		return w.classify(startup, err, ErrFailed)
	}
	owner, sequence, err := w.getOwner(startup)
	if err != nil {
		return err
	}
	if !w.signals.bind(owner, sequence, ownerLost) {
		return ErrUnavailable
	}
	w.owner = owner
	w.server = w.conn.Object(owner, notificationPath)
	if err := w.conn.AddMatchSignalContext(startup,
		dbus.WithMatchSender(owner), dbus.WithMatchInterface(notificationName), dbus.WithMatchObjectPath(notificationPath),
	); err != nil {
		return w.classify(startup, err, ErrFailed)
	}
	capabilities := w.server.CallWithContext(startup, notificationName+".GetCapabilities", dbus.FlagNoAutoStart)
	if capabilities.Err != nil {
		return w.classify(startup, capabilities.Err, ErrFailed)
	}
	if len(capabilities.Body) != 1 {
		return ErrFailed
	}
	var ok bool
	if w.caps, ok = capabilities.Body[0].([]string); !ok {
		return ErrFailed
	}
	if !stop() || startup.Err() != nil || !w.conn.Connected() {
		return w.classify(startup, nil, ErrUnavailable)
	}
	return nil
}

func (w *notificationWorker) getOwner(ctx context.Context) (string, dbus.Sequence, error) {
	call := w.conn.BusObject().CallWithContext(ctx, busName+".GetNameOwner", dbus.FlagNoAutoStart, notificationName)
	if call.Err != nil {
		return "", call.ResponseSequence, w.classify(ctx, call.Err, ErrFailed)
	}
	if len(call.Body) != 1 {
		return "", call.ResponseSequence, ErrFailed
	}
	owner, ok := call.Body[0].(string)
	if !ok || !strings.HasPrefix(owner, ":") || len(owner) == 1 {
		return "", call.ResponseSequence, ErrFailed
	}
	return owner, call.ResponseSequence, nil
}

func (w *notificationWorker) publish(parent context.Context, request Request) error {
	if err := w.signals.health(); err != nil {
		return err
	}
	if parent.Err() != nil {
		return nil
	}
	if (request.Message != "" && !slices.Contains(w.caps, "body")) ||
		(len(request.Labels) != 0 && !slices.Contains(w.caps, "actions")) {
		return ErrUnsupported
	}
	body := request.Message
	if slices.Contains(w.caps, "body-markup") {
		body = html.EscapeString(body)
	}
	actions := make([]string, 0, len(request.Labels)*2)
	keys := make(map[string]int, len(request.Labels))
	for index, label := range request.Labels {
		key := uuid.New().String()
		keys[key] = index
		actions = append(actions, key, label)
	}
	hints := make(map[string]dbus.Variant)
	if request.AppID != "" {
		hints["desktop-entry"] = dbus.MakeVariant(request.AppID)
	}
	if !w.signals.arm(keys) {
		return nil // Process the already queued closure or failure instead.
	}

	ctx, cancel := context.WithTimeout(parent, operationTimeout)
	defer cancel()
	var id uint32
	err := w.writeBounded(ctx, func() error {
		call := w.server.CallWithContext(ctx, notificationName+".Notify", dbus.FlagNoAutoStart,
			cmp.Or(request.AppID, "Weld"), w.id, "", request.Title, body, actions, hints, int32(-1))
		if call.Err != nil {
			return call.Err
		}
		if len(call.Body) == 1 {
			id, _ = call.Body[0].(uint32)
		}
		return nil
	})
	if err != nil {
		return w.classify(ctx, err, ErrFailed)
	}
	if id == 0 || (w.id != 0 && w.id != id) {
		return ErrFailed
	}
	// Keep the known ID even if cancellation raced the reply, so withdrawal
	// can retire it. Buffered signals are only valid for this returned ID.
	w.id, w.keys = id, keys
	w.signals.confirm(id)
	if ctx.Err() != nil || !w.conn.Connected() {
		return w.classify(ctx, nil, ErrUnavailable)
	}
	if err := w.signals.health(); err != nil {
		return err
	}
	w.emit(Event{Kind: Accepted, Revision: request.Revision})
	return nil
}

func (w *notificationWorker) withdraw() error {
	if w.id == 0 || w.signals.isClosed() {
		return nil
	}
	if !w.conn.Connected() || errors.Is(w.signals.health(), ErrUnavailable) {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), withdrawTimeout)
	defer cancel()
	err := w.writeBounded(ctx, func() error {
		owner, _, err := w.getOwner(ctx)
		if err != nil {
			return err
		}
		if owner != w.owner || errors.Is(w.signals.health(), ErrUnavailable) {
			return ErrUnavailable
		}
		if w.signals.isClosed() {
			return nil
		}
		return w.server.CallWithContext(ctx, notificationName+".CloseNotification", dbus.FlagNoAutoStart, w.id).Store()
	})
	if w.signals.isClosed() {
		return nil // A verified close can race the CloseNotification reply.
	}
	if err != nil {
		return w.classify(ctx, err, ErrFailed)
	}
	if errors.Is(w.signals.health(), ErrUnavailable) {
		return ErrUnavailable
	}
	return nil
}

// A godbus context bounds reply waiting but not the synchronous socket write.
// Interrupt a blocked write on cancellation without tearing down the reader:
// a canceled replacement may still have a known ID worth withdrawing.
func (w *notificationWorker) writeBounded(ctx context.Context, call func() error) error {
	deadline, _ := ctx.Deadline()
	if err := w.socket.SetWriteDeadline(deadline); err != nil {
		return err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = w.socket.SetWriteDeadline(time.Now())
		close(done)
	})
	defer func() {
		if !stop() {
			<-done // Do not let this call's cancellation interrupt the next write.
		}
	}()
	return call()
}

func (w *notificationWorker) classify(ctx context.Context, err, fallback error) error {
	if errors.Is(w.signals.health(), ErrUnavailable) {
		return ErrUnavailable
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, ErrTimeout) {
		return ErrTimeout
	}
	if dbusErr, ok := errors.AsType[dbus.Error](err); ok {
		switch dbusErr.Name {
		case busName + ".Error.NameHasNoOwner", busName + ".Error.ServiceUnknown", busName + ".Error.Disconnected":
			return ErrUnavailable
		case busName + ".Error.Timeout", busName + ".Error.NoReply", busName + ".Error.TimedOut":
			return ErrTimeout
		}
	}
	if (w.conn != nil && !w.conn.Connected()) || errors.Is(err, ErrUnavailable) {
		return ErrUnavailable
	}
	return fallback
}

func (w *notificationWorker) finish(err error) {
	w.terminal = true
	kind := Closed
	if err != nil {
		kind = Failed
	}
	w.emit(Event{Kind: kind, Revision: w.revision, Err: err})
}

func (w *notificationWorker) disconnect() {
	if w.socket != nil {
		_ = w.socket.Close()
	}
	if w.conn != nil {
		_ = w.conn.Close()
	}
}

// A partial message invalidates the wire stream. A write interrupted before
// sending any bytes leaves the connection usable for withdrawal.
type notificationSocket struct{ net.Conn }

func (s notificationSocket) Write(data []byte) (int, error) {
	n, err := s.Conn.Write(data)
	if err != nil && n > 0 {
		_ = s.Close()
	}
	return n, err
}
