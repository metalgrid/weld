package window

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/metalgrid/weld/internal/tray"
)

const trayRecovery = 5 * time.Second

// TrayOptions separates the immutable native snapshot from UI callbacks.
type TrayOptions struct {
	Config    tray.Config
	KeepAlive bool
	Activate  func()
	Actions   []func() // Matches Config.Items, including nil entries for built-in commands.
}

type traySession struct {
	ctx      context.Context
	cancel   context.CancelFunc
	updates  chan *tray.Config
	options  *TrayOptions // UI thread only
	now      func() time.Time
	deadline time.Time // UI thread copy of the recovery deadline.

	// The shared wake mutex protects these fields. No callback runs under it.
	wake                          *applicationWake
	active, connected, background bool
	generation                    uint64
	expires                       time.Time
	revision                      uint32
	pending                       []tray.Action
}

func (app *Application) SetTray(options *TrayOptions) error {
	a := app.active.Load()
	if a == nil {
		return errors.New("window: application is not running")
	}
	return a.setTray(options)
}

func (a *application) setTray(options *TrayOptions) error {
	a.mu.Lock()
	ok := a.state == applicationActive && a.onThread()
	a.mu.Unlock()
	if !ok || !a.inTurn {
		return errors.New("window: SetTray requires an application UI callback")
	}
	if options == nil {
		a.removeTray()
		return nil
	}
	if a.trayRevision == math.MaxUint32 || int64(a.trayLastID)+int64(len(options.Config.Items)) > math.MaxInt32 {
		return errors.New("window: tray revision limit reached")
	}
	snapshot := *options
	snapshot.Config.Items = append([]tray.Item(nil), options.Config.Items...)
	a.trayRevision++
	snapshot.Config.Revision = a.trayRevision
	for i := range snapshot.Config.Items {
		item := &snapshot.Config.Items[i]
		if item.ID == 0 {
			a.trayLastID++
			item.ID = a.trayLastID
		}
	}
	s := a.tray
	if s == nil {
		ctx, cancel := context.WithCancel(context.Background())
		s = &traySession{
			ctx: ctx, cancel: cancel, updates: make(chan *tray.Config, 1),
			options: &snapshot, wake: a.sharedWake, now: a.trayNow,
			active: true, revision: a.trayRevision,
		}
		a.tray = s
		a.startTray(s, &snapshot.Config)
		return nil
	}
	s.options = &snapshot
	s.wake.mu.Lock()
	s.revision = a.trayRevision
	s.pending = nil
	s.wake.mu.Unlock()
	// There is one producer. Replace any update that the worker has not read.
	select {
	case <-s.updates:
	default:
	}
	s.updates <- &snapshot.Config
	return nil
}

func (a *application) serveTray(s *traySession, initial *tray.Config) {
	a.trayWorkers.Go(func() {
		defer s.host(false)
		tray.Run(s.ctx, initial, s.updates, s.host, s.send)
	})
}

func (a *application) removeTray() {
	s := a.tray
	if s == nil {
		return
	}
	a.tray = nil
	s.wake.mu.Lock()
	s.active = false
	s.pending = nil
	s.wake.mu.Unlock()
	s.cancel()
}

// host publishes availability before waking. Retry only failed notifications:
// losing the final host-loss wake could leave an invisible process asleep.
func (s *traySession) host(connected bool) {
	s.wake.mu.Lock()
	if !s.active || s.connected == connected {
		s.wake.mu.Unlock()
		return
	}
	s.connected = connected
	s.generation++
	if !connected {
		s.pending = nil
		if s.background && s.expires.IsZero() {
			s.expires = s.now().Add(trayRecovery)
		}
	} else if !s.expires.IsZero() && s.now().Before(s.expires) {
		s.expires = time.Time{}
	}
	for s.active {
		err := s.wake.notifyLocked()
		s.wake.mu.Unlock()
		if err == nil {
			return
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(applicationRetryDelay):
		}
		s.wake.mu.Lock()
	}
	s.wake.mu.Unlock()
}

func (s *traySession) send(action tray.Action) bool {
	s.wake.mu.Lock()
	defer s.wake.mu.Unlock()
	if !s.active || !s.connected || action.Revision != s.revision {
		return false
	}
	if action.ID != tray.QuitID && len(s.pending) >= 32 {
		return false
	}
	if err := s.wake.notifyLocked(); err != nil {
		return false
	}
	if action.ID == tray.QuitID {
		s.pending = s.pending[:0]
	}
	s.pending = append(s.pending, action)
	return true
}

func (s *traySession) take() ([]tray.Action, uint64) {
	s.wake.mu.Lock()
	defer s.wake.mu.Unlock()
	actions := s.pending
	s.pending = nil
	return actions, s.generation
}

func (s *traySession) current(generation uint64) bool {
	s.wake.mu.Lock()
	defer s.wake.mu.Unlock()
	return s.active && s.connected && s.generation == generation && s.expires.IsZero()
}

func (a *application) dispatchTray() error {
	s := a.tray
	if s == nil {
		return nil
	}
	actions, generation := s.take()
	for _, action := range actions {
		if s != a.tray || !a.running() || !s.current(generation) {
			break
		}
		opts := s.options
		if action.Revision != opts.Config.Revision {
			continue
		}
		if action.ID == tray.QuitID {
			return a.Quit()
		}
		fn := opts.Activate
		if action.ID != tray.OpenID {
			fn = nil
			for i, item := range opts.Config.Items {
				if item.ID == action.ID && !item.Separator {
					fn = opts.Actions[i]
					break
				}
			}
		}
		if fn != nil {
			if err := a.turn(func() error { fn(); return nil }); err != nil {
				return err
			}
		}
	}
	return nil
}

// keepTray runs on the UI thread after each turn. The grace period applies
// only to applications that already reached a confirmed zero-window state.
func (a *application) keepTray() bool {
	s := a.tray
	if s == nil {
		return false
	}
	s.wake.mu.Lock()
	defer s.wake.mu.Unlock()
	if !a.hadWindow || len(a.windows) != 0 || !s.options.KeepAlive {
		s.background = false
		s.deadline = time.Time{}
		s.expires = time.Time{}
		return false
	}
	s.deadline = s.expires
	if !s.deadline.IsZero() {
		return s.now().Before(s.deadline)
	}
	s.background = s.connected
	return s.connected
}
