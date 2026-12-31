package runloop

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

type idleSource struct {
	poll  func() (sdl3.EventResult, bool)
	wait  func() (sdl3.EventResult, error)
	timed func(time.Duration) (sdl3.EventResult, bool, error)
}

func (s idleSource) PollEventResult() (sdl3.EventResult, bool) {
	if s.poll != nil {
		return s.poll()
	}
	return sdl3.EventResult{}, false
}

func (s idleSource) WaitEvent() (sdl3.EventResult, error) { return s.wait() }
func (s idleSource) WaitEventTimeout(d time.Duration) (sdl3.EventResult, bool, error) {
	return s.timed(d)
}

type loopScript struct {
	t     *testing.T
	now   time.Time
	trace []string
	waits []scriptWait
}

type scriptWait struct {
	forTime time.Duration // Zero means an indefinite wait.
	elapsed time.Duration
	event   sdl3.EventResult
}

func (s *loopScript) wait(d time.Duration) sdl3.EventResult {
	s.t.Helper()
	if len(s.waits) == 0 {
		s.t.Fatalf("unexpected wait for %s after the script ended", d)
	}
	if want := s.waits[0].forTime; d != want {
		s.t.Fatalf("waited for %s, want %s", d, want)
	}
	step := s.waits[0]
	s.waits = s.waits[1:]
	s.now = s.now.Add(step.elapsed)
	return step.event
}

func (s *loopScript) run(source idleSource, route func(sdl3.EventResult) error, frame Frame, want ...string) {
	s.t.Helper()
	source.wait = func() (sdl3.EventResult, error) { return s.wait(0), nil }
	source.timed = func(d time.Duration) (sdl3.EventResult, bool, error) {
		event := s.wait(d)
		return event, event != (sdl3.EventResult{}), nil
	}
	loop := New(source, route)
	loop.now = func() time.Time { return s.now }
	if err := loop.Run("test", frame); err != nil {
		s.t.Fatal(err)
	}
	if !slices.Equal(s.trace, want) || len(s.waits) != 0 {
		s.t.Fatalf("got trace %v, want %v; unconsumed waits: %+v", s.trace, want, s.waits)
	}
}

func (s *loopScript) mark(event string) {
	s.trace = append(s.trace, event)
}

func TestLongDeadlineRechecksAfterCappedWaits(t *testing.T) {
	const nativeLimit = math.MaxInt32 * time.Millisecond
	const tail = 7 * time.Nanosecond
	start := time.Unix(1, 0)
	at := start.Add(2*nativeLimit + tail)
	s := loopScript{t: t, now: start, waits: []scriptWait{
		{nativeLimit, nativeLimit, sdl3.EventResult{}},
		{nativeLimit, nativeLimit, sdl3.EventResult{}},
		{tail, tail, sdl3.EventResult{}},
		{0, 0, sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}},
	}}
	var timers Deadlines
	timers.Schedule("long deadline", at, func(now time.Time) error {
		if now != at {
			t.Fatalf("callback ran at %v, want %v", now, at)
		}
		s.mark("callback")
		return nil
	})
	// Each poll must follow a wait, except for the initial event drain.
	var lastPoll time.Time
	s.run(idleSource{poll: func() (sdl3.EventResult, bool) {
		if lastPoll.Equal(s.now) {
			t.Fatal("clean window polled twice without waiting for its deadline")
		}
		lastPoll = s.now
		return sdl3.EventResult{}, false
	}}, nil, Frame{
		Dirty: new(false), Deadlines: &timers,
		Size: func() (ui.Size, error) { return ui.Size{Width: 1, Height: 1}, nil },
		Draw: func(ui.Size) (bool, error) { t.Fatal("callback did not request a draw"); return false, nil },
	}, "callback")
}

func TestDeadlinesFollowNativeEventsAndCoalescePaint(t *testing.T) {
	const tick = time.Millisecond
	wake := sdl3.EventResult{Wake: true}
	quit := sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}
	s := loopScript{t: t, now: time.Unix(1, 0), waits: []scriptWait{
		{10 * tick, 10 * tick, wake}, // Timed wait read a native event as the timers became due.
		{20 * tick, 5 * tick, wake},  // Cancel the last timer before it is due.
		{0, 0, quit},
	}}
	var timers Deadlines
	dirty := false
	for _, key := range []string{"first", "second"} {
		timers.Schedule(key, s.now.Add(10*tick), func(now time.Time) error {
			if now != s.now {
				t.Fatalf("callback time %v, clock %v", now, s.now)
			}
			s.mark(key)
			dirty = true
			return nil
		})
	}
	timers.Schedule("cancel", s.now.Add(30*tick), func(time.Time) error {
		t.Fatal("canceled timer ran")
		return nil
	})
	pendingPoll := true
	s.run(idleSource{poll: func() (sdl3.EventResult, bool) {
		if pendingPoll && len(s.waits) == 2 {
			pendingPoll = false
			return sdl3.EventResult{Redraw: true}, true
		}
		return sdl3.EventResult{}, false
	}}, func(event sdl3.EventResult) error {
		switch {
		case event.Redraw:
			s.mark("poll")
		case len(s.waits) == 2:
			s.mark("wake")
		default:
			s.mark("cancel")
			timers.Cancel("cancel")
		}
		return nil
	}, Frame{
		Dirty: &dirty, Deadlines: &timers,
		Size: func() (ui.Size, error) { s.mark("size"); return ui.Size{Width: 1, Height: 1}, nil },
		Draw: func(ui.Size) (bool, error) { s.mark("draw"); return true, nil },
	}, "wake", "poll", "size", "first", "second", "draw", "cancel")
}

func TestDeadlinesYieldBetweenBatchesEvenWhenNativeBatchIsFull(t *testing.T) {
	s := loopScript{t: t, now: time.Unix(1, 0)}
	var timers Deadlines
	routed := 0
	mark := func(label string, count int) {
		if routed != count {
			t.Fatalf("%s ran after %d events, want %d", label, routed, count)
		}
		s.mark(label)
	}
	for i := range deadlineBatch + 1 {
		timers.Schedule(fmt.Sprint(i), s.now, func(time.Time) error {
			switch i {
			case 0:
				mark("first", maxEventBatch)
			case deadlineBatch - 1:
				mark("batch end", maxEventBatch)
			case deadlineBatch:
				mark("overflow", 2*maxEventBatch)
			}
			return nil
		})
	}
	s.run(idleSource{poll: func() (sdl3.EventResult, bool) {
		if routed == 2*maxEventBatch {
			return sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}, true
		}
		return sdl3.EventResult{Wake: true}, true
	}}, func(sdl3.EventResult) error { routed++; return nil }, Frame{
		Dirty: new(false), Deadlines: &timers,
		Size: func() (ui.Size, error) { s.mark("size"); return ui.Size{Width: 1, Height: 1}, nil },
		Draw: func(ui.Size) (bool, error) { t.Fatal("callback did not request a draw"); return false, nil },
	}, "size", "first", "batch end", "size", "overflow")
}

func TestDeadlinesDeferLateWorkToAnotherTurn(t *testing.T) {
	start := time.Unix(1, 0)
	s := loopScript{t: t, now: start, waits: []scriptWait{
		{0, 0, sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}},
	}}
	var timers Deadlines
	polls := 0
	timers.Schedule("first", start, func(now time.Time) error {
		s.mark("first")
		s.now = now.Add(time.Second)
		timers.Schedule("late", now, func(now time.Time) error {
			if polls != 2 || now != s.now {
				t.Fatalf("late callback ran after %d polls at %v, want 2 polls at %v", polls, now, s.now)
			}
			s.mark("late")
			return nil
		})
		return nil
	})
	s.run(idleSource{poll: func() (sdl3.EventResult, bool) {
		polls++
		return sdl3.EventResult{}, false
	}}, nil, Frame{
		Dirty: new(false), Deadlines: &timers,
		Size: func() (ui.Size, error) { return ui.Size{Width: 1, Height: 1}, nil },
		Draw: func(ui.Size) (bool, error) { t.Fatal("callback did not request a draw"); return false, nil },
	}, "first", "late")
}

func TestDeadlinesSuspendAtZeroSizeUntilInvalidation(t *testing.T) {
	const tick = time.Millisecond
	wake := sdl3.EventResult{Wake: true}
	quit := sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}
	for _, retry := range []bool{false, true} {
		t.Run(fmt.Sprintf("retry=%v", retry), func(t *testing.T) {
			first := scriptWait{5 * tick, 5 * tick, sdl3.EventResult{}}
			if retry {
				first = scriptWait{5 * tick, 2 * tick, sdl3.EventResult{Redraw: true}}
			}
			s := loopScript{t: t, now: time.Unix(1, 0), waits: []scriptWait{
				first, {0, 8 * tick, wake}, {0, 0, sdl3.EventResult{Redraw: true}}, {0, 0, quit},
			}}
			var timers Deadlines
			dirty := retry
			timers.Schedule("resume", s.now.Add(5*tick), func(time.Time) error {
				s.mark("callback")
				return nil
			})
			want := []string{"cleanup", "wake", "callback", "draw"}
			if retry {
				want = append([]string{"retry"}, want...)
			}
			s.run(idleSource{}, func(event sdl3.EventResult) error {
				if event.Wake {
					s.mark("wake") // An ordinary wake does not resume deadlines.
				}
				if event.Redraw {
					dirty = true
				}
				return nil
			}, Frame{
				Dirty: &dirty, Deadlines: &timers,
				Size: func() (ui.Size, error) {
					if len(s.waits) == 3 {
						return ui.Size{}, nil
					}
					return ui.Size{Width: 1, Height: 1}, nil
				},
				Draw: func(size ui.Size) (bool, error) {
					switch {
					case len(s.waits) == 4:
						s.mark("retry")
						return false, nil
					case size == (ui.Size{}):
						s.mark("cleanup")
					default:
						s.mark("draw")
					}
					return true, nil
				},
			}, want...)
		})
	}
}

func TestDeadlineAndRetryWakeIndependently(t *testing.T) {
	const tick = time.Millisecond
	quit := sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}
	for _, tc := range []struct {
		name  string
		at    time.Duration
		waits []scriptWait
		want  []string
	}{
		{"timer first", 8 * tick, []scriptWait{{8 * tick, 2 * tick, sdl3.EventResult{}}, {6 * tick, 6 * tick, sdl3.EventResult{}}, {8 * tick, 8 * tick, sdl3.EventResult{}}}, []string{"draw at 0s", "timer at 8ms", "draw at 16ms"}},
		{"retry first", 24 * tick, []scriptWait{{16 * tick, 2 * tick, sdl3.EventResult{}}, {14 * tick, 14 * tick, sdl3.EventResult{}}, {8 * tick, 8 * tick, sdl3.EventResult{}}}, []string{"draw at 0s", "draw at 16ms", "timer at 24ms"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Unix(1, 0)
			s := loopScript{t: t, now: start, waits: append(tc.waits, scriptWait{0, 0, quit})}
			var timers Deadlines
			dirty := true
			timers.Schedule("timer", start.Add(tc.at), func(now time.Time) error {
				s.mark("timer at " + now.Sub(start).String())
				return nil
			})
			s.run(idleSource{}, nil, Frame{
				Dirty: &dirty, Deadlines: &timers,
				Size: func() (ui.Size, error) { return ui.Size{Width: 1, Height: 1}, nil },
				Draw: func(ui.Size) (bool, error) {
					s.mark("draw at " + s.now.Sub(start).String())
					return s.now.After(start), nil
				},
			}, tc.want...)
		})
	}
}

func TestLoopInterceptsQuitBeforeRouting(t *testing.T) {
	stop := errors.New("stop after global quit")
	quit := sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}
	polled := []sdl3.EventResult{quit, {Wake: true}}
	var trace []string
	source := idleSource{
		poll: func() (sdl3.EventResult, bool) {
			if len(polled) == 0 {
				return sdl3.EventResult{}, false
			}
			result := polled[0]
			polled = polled[1:]
			return result, true
		},
		wait: func() (sdl3.EventResult, error) {
			trace = append(trace, "wait")
			quit.NativeQuit = true
			return quit, nil
		},
	}
	loop := New(source, func(event sdl3.EventResult) error {
		if !event.Wake {
			t.Fatalf("unexpected routed event: %+v", event)
		}
		trace = append(trace, "wake")
		return nil
	})
	err := loop.Run("test", Frame{
		Dirty: new(false),
		OnQuit: func(nativeQuit bool) error {
			if nativeQuit {
				trace = append(trace, "global quit")
				return stop
			}
			trace = append(trace, "window close")
			return nil
		},
	})
	if err != stop {
		t.Fatalf("Run returned %v, want the unchanged handler error %v", err, stop)
	}
	if want := []string{"window close", "wake", "wait", "global quit"}; !slices.Equal(trace, want) {
		t.Fatalf("got trace %v, want %v", trace, want)
	}
}

func TestLoopClosesDeadlinesOnExit(t *testing.T) {
	cause := errors.New("test loop failure")
	at := time.Unix(1, 0)
	for _, exit := range []string{"quit", "route", "size", "callback", "draw", "wait", "panic"} {
		t.Run(exit, func(t *testing.T) {
			var timers Deadlines
			if exit != "wait" {
				timers.Schedule("due", at, func(time.Time) error {
					switch exit {
					case "quit", "route", "size":
						t.Fatalf("callback must not run before %s", exit)
					case "callback":
						return cause
					case "panic":
						panic(cause)
					}
					return nil
				})
			}
			timers.Schedule("pending", at.Add(time.Hour), func(time.Time) error { return nil })
			loop := New(idleSource{
				poll: func() (sdl3.EventResult, bool) {
					switch exit {
					case "quit":
						return sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}, true
					case "route":
						return sdl3.EventResult{Wake: true}, true
					default:
						return sdl3.EventResult{}, false
					}
				},
				wait: func() (sdl3.EventResult, error) {
					t.Fatal("unexpected indefinite wait")
					return sdl3.EventResult{}, nil
				},
				timed: func(time.Duration) (sdl3.EventResult, bool, error) { return sdl3.EventResult{}, false, cause },
			}, func(sdl3.EventResult) error {
				if exit != "route" {
					t.Fatal("quit was routed")
				}
				return cause
			})
			loop.now = func() time.Time { return at }
			defer func() {
				if exit == "panic" && recover() != cause {
					t.Error("callback panic did not propagate")
				}
				if !timers.Next().IsZero() || timers.Schedule("new", at, func(time.Time) error { return nil }) {
					t.Error("deadline set did not close")
				}
			}()
			err := loop.Run("test", Frame{
				Dirty: new(exit != "wait"), Deadlines: &timers,
				Size: func() (ui.Size, error) {
					if exit == "size" {
						return ui.Size{}, cause
					}
					return ui.Size{Width: 1, Height: 1}, nil
				},
				Draw: func(ui.Size) (bool, error) {
					if exit != "draw" {
						t.Fatalf("drew before %s", exit)
					}
					return false, cause
				},
			})
			switch exit {
			case "quit":
				if err != nil {
					t.Fatalf("quit returned %v", err)
				}
			case "wait":
				if !errors.Is(err, cause) || err.Error() != "test: wait for deadline: test loop failure" {
					t.Fatalf("deadline wait returned %v", err)
				}
			default:
				if err != cause {
					t.Fatalf("%s returned %v instead of the original error", exit, err)
				}
			}
		})
	}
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
