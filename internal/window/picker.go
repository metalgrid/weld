package window

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/picker"
)

// Only admission crosses threads. The UI thread owns the parent and cancel function.
type pickerState struct {
	busy   atomic.Bool
	cancel context.CancelFunc
	open   func(context.Context, string, bool) (string, error)
}

func (s *pickerState) stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

// Pick queues parent lookup on the window thread. A queued start also counts
// as pending so two concurrent callers cannot both open a dialog.
func (h *Handle) Pick(directory bool, done func(string, error)) error {
	w := h.core.Load()
	if w == nil || !w.mailbox.Claim() {
		return mailbox.ErrClosed
	}
	if done == nil {
		return mailbox.ErrNilCallback
	}
	if !w.picker.busy.CompareAndSwap(false, true) {
		return picker.ErrBusy
	}
	err := w.mailbox.Post(func() error {
		p, ok := w.platform.(interface{ PickerParent() string })
		var parent string
		if ok {
			parent = p.PickerParent()
		}
		if parent == "" {
			return w.finishPicker(done, "", picker.ErrUnavailable)
		}
		open := w.picker.open
		if open == nil {
			open = picker.Pick
		}
		ctx, cancel := context.WithCancel(context.Background())
		w.picker.cancel = cancel
		go func() {
			path, err := open(ctx, parent, directory)
			w.publishPicker(ctx, func() error { return w.finishPicker(done, path, err) })
		}()
		return nil
	})
	if err != nil {
		w.picker.busy.Store(false)
	}
	return err
}

// An SDL wake can fail when its native queue is full. Retry only the
// notification and admission, never the dialog. Stop interrupts the delay.
func (w *window) publishPicker(ctx context.Context, fn func() error) {
	for ctx.Err() == nil {
		err := w.mailbox.PostCompletion(fn)
		if err == nil || err == mailbox.ErrClosed {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(16 * time.Millisecond):
		}
	}
}

func (w *window) finishPicker(done func(string, error), path string, err error) error {
	w.picker.stop()
	w.picker.busy.Store(false)
	done(path, err)
	if !w.mailbox.Claim() {
		return nil
	}
	w.invalidate()
	return w.syncTextInput()
}
