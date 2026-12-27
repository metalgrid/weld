package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld"
)

func TestOperationCoalescesBursts(t *testing.T) {
	var queue []func() error
	var applied []update
	op := newOperation(func(fn func() error) error {
		queue = append(queue, fn)
		return nil
	}, func(u update) { applied = append(applied, u) })
	ctx := t.Context()

	var latest update
	for i := range 100 {
		latest = update{fraction: float32(i) / 100, status: "Working"}
		if err := op.report(ctx, latest); err != nil {
			t.Fatal(err)
		}
	}
	if len(queue) != 1 || len(applied) != 0 {
		t.Fatalf("before running callbacks: %d queued, %v applied", len(queue), applied)
	}
	if err := queue[0](); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(applied, []update{latest}) {
		t.Fatalf("applied %v, want only %v", applied, latest)
	}

	finished := update{fraction: 1, status: "Done", terminal: true}
	for _, next := range []update{{status: "Finishing"}, finished, {status: "Late", terminal: true}} {
		if err := op.report(ctx, next); err != nil {
			t.Fatal(err)
		}
	}
	if len(queue) != 2 {
		t.Fatalf("second burst posted %d callbacks, want 1", len(queue)-1)
	}
	if err := queue[1](); err != nil {
		t.Fatal(err)
	}
	if err := op.report(ctx, update{status: "Late progress"}); err != nil {
		t.Fatal(err)
	}
	if len(queue) != 2 || !slices.Equal(applied, []update{latest, finished}) {
		t.Fatalf("after completion: %d total posts, %v applied", len(queue), applied)
	}
}

func TestOperationDefersProgressAndRetriesTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		var attempts []time.Time
		var queued func() error
		var applied []update
		op := newOperation(func(fn func() error) error {
			attempts = append(attempts, time.Now())
			if len(attempts) <= 3 {
				return fmt.Errorf("post: %w", weld.ErrQueueFull)
			}
			queued = fn
			return nil
		}, func(u update) { applied = append(applied, u) })

		if err := op.report(ctx, update{status: "Working"}); err != nil {
			t.Fatal(err)
		}
		if len(attempts) != 1 || queued != nil {
			t.Fatalf("progress tried a full queue %d times, want one attempt", len(attempts))
		}
		failed := update{fraction: 0.4, status: "Failed", terminal: true}
		if err := op.report(ctx, failed); err != nil {
			t.Fatal(err)
		}
		if len(attempts) != 4 || queued == nil {
			t.Fatalf("terminal update made %d attempts, want 3 additional attempts and a callback", len(attempts))
		}
		for i := 2; i < len(attempts); i++ {
			if delay := attempts[i].Sub(attempts[i-1]); delay <= 0 || delay > time.Second {
				t.Fatalf("terminal retry delay %v, want a short positive delay", delay)
			}
		}
		if err := queued(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(applied, []update{failed}) {
			t.Fatalf("applied %v, want only %v", applied, failed)
		}
	})
}

func TestOperationCancelsTerminalRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		attempts := 0
		op := newOperation(func(func() error) error {
			attempts++
			return weld.ErrQueueFull
		}, func(u update) { t.Errorf("unexpected update: %v", u) })
		done := make(chan error, 1)
		go func() { done <- op.report(ctx, update{terminal: true}) }()

		synctest.Wait()
		if attempts != 1 {
			t.Fatalf("before cancel: %d attempts, want 1", attempts)
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("report returned %v, want context.Canceled", err)
		}
		if attempts != 1 {
			t.Fatalf("after cancel: %d attempts, want 1", attempts)
		}
	})
}

func TestOperationSkipsStaleCallbacks(t *testing.T) {
	var queue []func() error
	post := func(fn func() error) error {
		queue = append(queue, fn)
		return nil
	}
	var applied []update
	apply := func(u update) { applied = append(applied, u) }
	staleCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stale := newOperation(post, apply)
	if err := stale.report(staleCtx, update{status: "Old result", terminal: true}); err != nil {
		t.Fatal(err)
	}
	cancel()

	freshCtx, cancelFresh := context.WithCancel(t.Context())
	defer cancelFresh()
	fresh := newOperation(post, apply)
	latest := update{fraction: 0.2, status: "Current progress"}
	if err := fresh.report(freshCtx, latest); err != nil {
		t.Fatal(err)
	}
	if len(queue) != 2 {
		t.Fatalf("queued %d callbacks, want one per operation", len(queue))
	}
	// The canceled callback must not overwrite the current operation's progress.
	for _, fn := range []func() error{queue[1], queue[0]} {
		if err := fn(); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(applied, []update{latest}) {
		t.Fatalf("applied %v, want only %v", applied, latest)
	}
}

func TestOperationAllowsReportsDuringCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		queue := make(chan func() error, 2)
		started := make(chan update)
		resume := make(chan struct{})
		first := update{status: "First"}
		last := update{status: "Done", terminal: true}
		var applied []update
		op := newOperation(func(fn func() error) error {
			queue <- fn
			return nil
		}, func(u update) {
			if u == first {
				started <- u
				<-resume
			}
			applied = append(applied, u)
		})
		if err := op.report(ctx, first); err != nil {
			t.Fatal(err)
		}
		fn := <-queue
		finished := make(chan error, 1)
		go func() { finished <- fn() }()
		<-started
		for _, next := range []update{{status: "Next"}, last} {
			if err := op.report(ctx, next); err != nil {
				t.Fatal(err)
			}
		}
		close(resume)
		if err := <-finished; err != nil {
			t.Fatal(err)
		}
		if len(queue) != 1 {
			t.Fatalf("while applying: %d callbacks queued, want 1", len(queue))
		}
		if err := (<-queue)(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(applied, []update{first, last}) {
			t.Fatalf("applied %v, want %v then %v", applied, first, last)
		}
	})
}

func TestOperationCallbackCanRunBeforePostReturns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := make(chan func() error)
		posted := make(chan struct{})
		var applied []update
		op := newOperation(func(fn func() error) error {
			queue <- fn
			<-posted
			return nil
		}, func(u update) { applied = append(applied, u) })
		first := update{status: "First"}
		last := update{status: "Done", terminal: true}
		done := make(chan error, 2)
		go func() {
			done <- op.report(t.Context(), first)
			done <- op.report(t.Context(), last)
		}()
		for range 2 {
			if err := (<-queue)(); err != nil {
				t.Error(err)
			}
			posted <- struct{}{}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(applied, []update{first, last}) {
			t.Fatalf("applied %v, want %v then %v", applied, first, last)
		}
	})
}

func TestOperationStopsAfterPostFailure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		postErr  error
		fullOnce bool
	}{
		{name: "closed window after a full queue", postErr: weld.ErrWindowClosed, fullOnce: true},
		{name: "other post error", postErr: errors.New("wake failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				attempts := 0
				op := newOperation(func(func() error) error {
					attempts++
					if tc.fullOnce && attempts == 1 {
						return weld.ErrQueueFull
					}
					return tc.postErr
				}, func(u update) { t.Errorf("unexpected update: %v", u) })

				if err := op.report(t.Context(), update{terminal: tc.fullOnce}); !errors.Is(err, tc.postErr) {
					t.Fatalf("report returned %v, want %v", err, tc.postErr)
				}
				before := attempts
				_ = op.report(t.Context(), update{status: "Late"})
				if attempts != before {
					t.Fatalf("after post failure: %d extra attempts, want none", attempts-before)
				}
			})
		})
	}
}
