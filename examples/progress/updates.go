package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/metalgrid/weld"
)

type update struct {
	fraction float32
	status   string
	terminal bool
}

// An operation coalesces one worker's reports for the window thread.
type operation struct {
	post  func(func() error) error
	apply func(update)

	mu      sync.Mutex
	latest  update
	pending bool // A callback is being posted or has not yet taken the latest update.

	postErr error // Only the worker accesses this.
}

// newOperation wires the worker to Window.Post and a window-thread update.
func newOperation(post func(func() error) error, apply func(update)) *operation {
	return &operation{post: post, apply: apply}
}

// report takes the same operation context on every call. The window thread
// cancels it before replacing the operation or reflecting an explicit cancel.
func (o *operation) report(ctx context.Context, next update) error {
	if o.postErr != nil {
		return o.postErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	o.mu.Lock()
	if o.latest.terminal {
		o.mu.Unlock()
		return nil
	}
	o.latest = next
	if o.pending {
		o.mu.Unlock()
		return nil
	}
	o.pending = true
	o.mu.Unlock()

	if err := o.postLatest(ctx, next.terminal); err != nil {
		// No callback was accepted. An ordinary update can wait for the next report.
		o.mu.Lock()
		o.pending = false
		o.mu.Unlock()
		if errors.Is(err, weld.ErrQueueFull) {
			return nil
		}
		o.postErr = err
		return err
	}
	return nil
}

func (o *operation) postLatest(ctx context.Context, terminal bool) error {
	applyLatest := func() error {
		o.mu.Lock()
		latest := o.latest
		o.pending = false
		o.mu.Unlock()

		// Cancellation and apply both happen on the window thread, so a stale
		// callback cannot overwrite a replacement or explicit cancellation.
		if ctx.Err() == nil {
			o.apply(latest)
		}
		return nil
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := o.post(applyLatest)
		if !terminal || !errors.Is(err, weld.ErrQueueFull) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}
