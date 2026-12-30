package wltransfer

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metalgrid/weld/ui"
	"golang.org/x/sys/unix"
)

// A reader that stops draining its pipe cannot block a drag writer indefinitely.
const outgoingTimeout = time.Second

// Do not queue descriptors or let abandoned gestures accumulate writers.
var outgoingSlots = make(chan struct{}, 4)

// These errors never retain provider errors, panic values, or transfer contents.
var (
	errOutgoingLimit  = errors.New("wltransfer: too many outbound drag writers")
	errOutgoingWrite  = errors.New("wltransfer: outbound drag send failed")
	errOutgoingEmpty  = errors.New("wltransfer: no outbound drag send")
	errOutgoingAction = errors.New("wltransfer: invalid outbound drag action")
	errOutgoingClosed = errors.New("wltransfer: outbound drag is closed")
)

// outgoing tracks the external pipe sends for one gesture. Use it by pointer;
// the zero value is ready to use. It never accesses the display connection.
type outgoing struct {
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	closed  bool
	started bool
	pending int
	written uint64
	err     error
}

// send always takes ownership of fd. The provider must honor cancellation for
// work outside pipe I/O and must not retain its writer. If non-nil, notify must
// be safe to call from a worker and only wake the consumer, not use the display.
func (o *outgoing) send(fd int, provider func(context.Context, io.Writer) error, notify func()) {
	ctx := o.begin(provider != nil)
	if ctx == nil {
		_ = unix.Close(fd)
		if notify != nil {
			notify()
		}
		return
	}
	go o.write(ctx, fd, provider, notify)
}

func (o *outgoing) begin(hasProvider bool) context.Context {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return nil
	}
	if !hasProvider {
		if o.err == nil {
			o.err = errOutgoingWrite
		}
		return nil
	}
	select {
	case outgoingSlots <- struct{}{}:
	default:
		if o.err == nil {
			o.err = errOutgoingLimit
		}
		return nil
	}
	if o.ctx == nil {
		o.ctx, o.cancel = context.WithCancel(context.Background())
	}
	o.started = true
	o.pending++
	return o.ctx
}

func (o *outgoing) write(parent context.Context, fd int, provider func(context.Context, io.Writer) error, notify func()) {
	ctx, cancel := context.WithTimeout(parent, outgoingTimeout)
	var counted outgoingWriter
	success := false
	defer func() {
		// An application callback may panic with a value that must not be logged.
		_ = recover()
		cancel()
		<-outgoingSlots
		o.mu.Lock()
		o.written += counted.written.Load()
		o.pending--
		if !success && o.err == nil {
			o.err = errOutgoingWrite
		}
		o.mu.Unlock()
		if notify != nil {
			notify()
		}
	}()

	err := writePipe(ctx, fd, func(ctx context.Context, w io.Writer) error {
		counted.writer = w
		return provider(ctx, &counted)
	})
	success = err == nil && !counted.failed.Load()
}

type outgoingWriter struct {
	writer  io.Writer
	written atomic.Uint64
	failed  atomic.Bool
}

func (w *outgoingWriter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	w.written.Add(uint64(n))
	if err != nil {
		w.failed.Store(true)
	}
	return n, err
}

// result reports whether a final result is available without blocking. When
// unconfirmed, an in-flight writer may already have delivered data.
func (o *outgoing) result(confirmed bool, action ui.DragAction) (ui.DragResult, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !confirmed {
		o.stop()
		if o.written != 0 || o.pending != 0 {
			return ui.DragResult{Status: ui.DragUnconfirmed}, true
		}
		return ui.DragResult{Status: ui.DragCancelled}, true
	}
	if o.pending != 0 {
		return ui.DragResult{}, false
	}
	err := o.err
	switch {
	case err != nil:
	case o.closed:
		err = errOutgoingClosed
	case !o.started:
		err = errOutgoingEmpty
	case action != ui.DragCopy && action != ui.DragMove:
		err = errOutgoingAction
	default:
		return ui.DragResult{Status: ui.DragCompleted, Action: action}, true
	}
	return ui.DragResult{Status: ui.DragFailed, Err: err}, true
}

func (o *outgoing) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stop()
}

// stop prevents new sends and cancels existing writers. The caller holds mu.
func (o *outgoing) stop() {
	o.closed = true
	if o.cancel != nil {
		o.cancel()
		o.ctx, o.cancel = nil, nil
	}
}
