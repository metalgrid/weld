package window

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/notify"
)

var (
	ErrNotificationBusy    = errors.New("notification: operation pending")
	ErrNotificationExpired = errors.New("notification: handle expired")
	ErrNotificationLimit   = errors.New("notification: too many active handles")
)

type NotificationOptions struct {
	Request notify.Request
	Receive func(notify.Event)
}

// A retired handle keeps neither callbacks nor window resources alive.
type Notification struct{ group *notificationGroup }

type notificationGroup struct {
	mu      sync.Mutex
	id      string
	live    map[*Notification]*notice
	workers sync.WaitGroup
	run     func(context.Context, notify.Request, <-chan notify.Request, func(notify.Event))
}

type notice struct {
	owner                                  *window
	box                                    windowMailbox
	cancel                                 context.CancelCauseFunc
	updates                                chan notify.Request
	receive                                func(notify.Event)
	revision                               uint64
	accepted, dismissing, terminal, failed bool
}

func (h *Handle) Notify(o NotificationOptions) (*Notification, error) {
	w := h.core.Load()
	if w == nil {
		return nil, mailbox.ErrClosed
	}
	return w.notifications.start(w, w.mailbox, o)
}

func (app *Application) Notify(o NotificationOptions) (*Notification, error) {
	a := app.active.Load()
	if a == nil || !a.running() {
		return nil, mailbox.ErrClosed
	}
	return a.notifications.start(nil, a.notificationQueue, o)
}

func (g *notificationGroup) start(owner *window, box windowMailbox, o NotificationOptions) (*Notification, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !box.Claim() {
		return nil, mailbox.ErrClosed
	}
	if len(g.live) >= 32 {
		return nil, ErrNotificationLimit
	}
	if g.live == nil {
		g.live = make(map[*Notification]*notice)
	}
	n := &Notification{group: g}
	ctx, cancel := context.WithCancelCause(context.Background())
	s := &notice{owner: owner, box: box, cancel: cancel, updates: make(chan notify.Request, 1), receive: o.Receive, revision: 1}
	g.live[n] = s
	o.Request.AppID, o.Request.Revision = g.id, 1
	run := g.run
	if run == nil {
		run = notify.Run
	}
	// Do not publish from a provisional window whose build might fail.
	err := box.Post(func() error {
		g.workers.Go(func() {
			run(ctx, o.Request, s.updates, func(e notify.Event) { n.publish(ctx, s, e) })
		})
		return nil
	})
	if err != nil {
		delete(g.live, n)
		cancel(nil)
		return nil, err
	}
	return n, nil
}

func (n *Notification) Replace(o NotificationOptions) error {
	g := n.group
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.live[n]
	if s == nil || s.terminal || s.dismissing || !s.box.Claim() {
		return ErrNotificationExpired
	}
	if !s.accepted {
		return ErrNotificationBusy
	}
	s.accepted = false
	s.revision++
	s.receive = o.Receive
	o.Request.AppID, o.Request.Revision = g.id, s.revision
	// Acceptance means the worker consumed the previous request.
	s.updates <- o.Request
	return nil
}

func (n *Notification) Dismiss() error {
	g := n.group
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.live[n]
	if s == nil || s.terminal || s.dismissing || !s.box.Claim() {
		return ErrNotificationExpired
	}
	s.dismissing = true
	s.cancel(notify.ErrDismiss)
	return nil
}

func (n *Notification) publish(ctx context.Context, s *notice, e notify.Event) {
	done := ctx.Done()
	if e.Kind == notify.Closed || e.Kind == notify.Failed {
		// Dismiss cancels transport work, not the terminal UI result.
		done = nil
		n.group.mu.Lock()
		s.terminal = true
		s.failed = e.Kind == notify.Failed
		n.group.mu.Unlock()
	}
	// Retry queue admission only. Never resend the notification.
	for {
		err := s.box.Post(func() error { return n.deliver(e) })
		if err == nil || errors.Is(err, mailbox.ErrClosed) {
			return
		}
		select {
		case <-done:
			return
		case <-time.After(applicationRetryDelay):
		}
	}
}

func (n *Notification) deliver(e notify.Event) error {
	g := n.group
	g.mu.Lock()
	s := g.live[n]
	if s == nil {
		g.mu.Unlock()
		return nil
	}
	switch e.Kind {
	case notify.Closed, notify.Failed:
		// Closure ends the handle even if a replacement crossed it in flight.
		delete(g.live, n)
		s.cancel(nil)
	default:
		if s.dismissing || e.Revision != s.revision || s.failed {
			g.mu.Unlock()
			return nil
		}
		if e.Kind == notify.Accepted {
			s.accepted = true
		}
	}
	receive := s.receive
	g.mu.Unlock()
	receive(e)
	if w := s.owner; w != nil && w.mailbox.Claim() {
		w.invalidate()
		return w.syncTextInput()
	}
	return nil
}

// Stop the mailbox before canceling its workers. The shared dispatcher
// joins them once at shutdown, not during individual window closes.
func (g *notificationGroup) stop(owner *window) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for n, s := range g.live {
		if owner == nil || s.owner == owner {
			delete(g.live, n)
			s.cancel(nil)
		}
	}
}
