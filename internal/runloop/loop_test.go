package runloop

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

type idleSource struct {
	wait  func() (sdl3.EventResult, error)
	timed func(time.Duration) (sdl3.EventResult, bool, error)
}

func (idleSource) PollEventResult() (sdl3.EventResult, bool) { return sdl3.EventResult{}, false }
func (s idleSource) WaitEvent() (sdl3.EventResult, error)    { return s.wait() }
func (s idleSource) WaitEventTimeout(d time.Duration) (sdl3.EventResult, bool, error) {
	return s.timed(d)
}

func TestRetryKeepsDeadlineAcrossWake(t *testing.T) {
	for _, expireWhileRouting := range []bool{false, true} {
		name := "timeout"
		if expireWhileRouting {
			name = "deadline reached during routing"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const delay = 16 * time.Millisecond
				const elapsedAtWake = 5 * time.Millisecond
				start := time.Now()
				dirty := true
				attempts, wakes, timedWaits := 0, 0, 0
				source := idleSource{
					wait: func() (sdl3.EventResult, error) {
						if dirty || attempts != 2 || wakes != 1 {
							t.Fatalf("blocked with dirty=%v after %d attempts and %d wakes", dirty, attempts, wakes)
						}
						return sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}, nil
					},
					timed: func(remaining time.Duration) (sdl3.EventResult, bool, error) {
						timedWaits++
						switch {
						case timedWaits == 1 && remaining == delay:
							time.Sleep(elapsedAtWake)
							return sdl3.EventResult{Wake: true}, true, nil
						case !expireWhileRouting && timedWaits == 2 && remaining == delay-elapsedAtWake:
							time.Sleep(remaining)
							return sdl3.EventResult{}, false, nil
						default:
							t.Fatalf("unexpected timed wait %d for %s", timedWaits, remaining)
							return sdl3.EventResult{}, false, nil
						}
					},
				}
				loop := New(source, func(event sdl3.EventResult) error {
					if !event.Wake {
						t.Fatalf("unexpected routed event: %+v", event)
					}
					wakes++
					dirty = true
					if expireWhileRouting {
						time.Sleep(delay - elapsedAtWake)
					}
					return nil
				})
				err := loop.Run("test", Frame{
					Dirty: &dirty,
					Size:  func() (ui.Size, error) { return ui.Size{Width: 1, Height: 1}, nil },
					Draw: func(ui.Size) (bool, error) {
						attempts++
						switch elapsed := time.Since(start); {
						case attempts == 1 && elapsed == 0:
							return false, nil
						case attempts == 2 && elapsed == delay:
							return true, nil
						default:
							t.Fatalf("unexpected draw %d at %s", attempts, elapsed)
							return false, nil
						}
					},
				})
				if err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestWaitErrorsPreserveDiagnosticAndCause(t *testing.T) {
	cause := errors.New("test event source failed")
	for _, tc := range []struct {
		name string
		want string
	}{
		{"idle", "test: wait for event: test event source failed"},
		{"retry", "test: wait to retry frame: test event source failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dirty := tc.name == "retry"
				loop := New(idleSource{
					wait:  func() (sdl3.EventResult, error) { return sdl3.EventResult{}, cause },
					timed: func(time.Duration) (sdl3.EventResult, bool, error) { return sdl3.EventResult{}, false, cause },
				}, nil)
				err := loop.Run("test", Frame{
					Dirty: &dirty,
					Size:  func() (ui.Size, error) { return ui.Size{Width: 1, Height: 1}, nil },
					Draw:  func(ui.Size) (bool, error) { return false, nil },
				})
				if !errors.Is(err, cause) || err.Error() != tc.want {
					t.Fatalf("got %v, want %q wrapping %v", err, tc.want, cause)
				}
			})
		})
	}
}
