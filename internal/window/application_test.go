package window

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type lifecyclePlatform struct {
	fakePlatform
	wake     func() error
	closed   int
	closeErr error
}

func (p *lifecyclePlatform) Wake() error { return p.wake() }

func (p *lifecyclePlatform) Close() error {
	p.closed++
	return p.closeErr
}

type lifecycleFixture struct {
	platforms []*lifecyclePlatform
	onThread  atomic.Bool
	wakes     atomic.Int32
	failWake  atomic.Bool
	wakeErr   error
}

func (f *lifecycleFixture) wake() error {
	f.wakes.Add(1)
	if f.failWake.Load() {
		return f.wakeErr
	}
	return nil
}

func (f *lifecycleFixture) open(options applicationWindowOptions) (applicationPlatform, error) {
	p := &lifecyclePlatform{wake: f.wake}
	f.platforms = append(f.platforms, p)
	return p, nil
}

func (f *lifecycleFixture) openWindow(a *application, primary bool) *Handle {
	h, err := a.newWindow(applicationWindowOptions{primary: primary}, f.build)
	Expect(err).NotTo(HaveOccurred())
	Expect(h).NotTo(BeNil())
	return h
}

func (f *lifecycleFixture) build(*Handle) (ui.Element, error) {
	return &testElement{id: "root"}, nil
}

func (f *lifecycleFixture) service(a *application, h *Handle) error {
	return a.dispatchWindow(h, func(w *window) error {
		return w.routeNative(sdl3.EventResult{Wake: true})
	})
}

type closeMatchingCallbackError struct{}

func (closeMatchingCallbackError) Error() string { return "test callback failure with custom Is" }

func (closeMatchingCallbackError) Is(target error) bool { return target == errCloseRequested }

type openMatchingCallbackError struct{ openError error }

func (*openMatchingCallbackError) Error() string {
	return "test callback failure matching the open error"
}

func (e *openMatchingCallbackError) Is(target error) bool { return target == e.openError }

var _ = Describe("Application lifecycle", func() {
	var f *lifecycleFixture
	var a *application

	BeforeEach(func() {
		f = &lifecycleFixture{wakeErr: errors.New("test wake failed")}
		f.onThread.Store(true)
		a = newApplication(f.open, f.wake, f.onThread.Load)
	})

	It("leaves the first window ordinary and lets the last callback replace its window", func() {
		var first, other, replacement *Handle
		Expect(a.run(func() error {
			first = f.openWindow(a, false)
			other = f.openWindow(a, false)
			return nil
		}, func() error {
			Expect(a.nativeClose(first)).To(Succeed())
			Expect(a.running()).To(BeTrue())
			Expect(f.platforms[0].closed).To(Equal(1))
			Expect(other.Post(func() error {
				Expect(other.Close()).To(Succeed())
				Expect(f.platforms[1].closed).To(BeZero())
				replacement = f.openWindow(a, false)
				return nil
			})).To(Succeed())
			Expect(f.service(a, other)).To(Succeed())
			Expect(f.platforms[1].closed).To(Equal(1))
			Expect(a.running()).To(BeTrue())
			Expect(a.nativeClose(replacement)).To(Succeed())
			Expect(a.running()).To(BeFalse())
			return nil
		})).To(Succeed())
		for _, h := range []*Handle{first, other, replacement} {
			Expect(h.Close()).To(Succeed())
			Expect(h.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		}
		for _, p := range f.platforms {
			Expect(p.closed).To(Equal(1))
		}
	})

	It("does not exit at zero windows until setup returns", func() {
		Expect(a.run(func() error {
			h := f.openWindow(a, false)
			Expect(h.Close()).To(Succeed())
			Expect(f.platforms[0].closed).To(BeZero())
			Expect(f.openWindow(a, false).Close()).To(Succeed())
			return nil
		}, func() error {
			Fail("setup left no live windows")
			return nil
		})).To(Succeed())
		Expect(f.platforms[0].closed).To(Equal(1))
		Expect(f.platforms[1].closed).To(Equal(1))
	})

	DescribeTable("ends the whole app on explicit primary close",
		func(native bool) {
			var sibling, primary *Handle
			Expect(a.run(func() error {
				sibling = f.openWindow(a, false)
				primary = f.openWindow(a, true)
				_, err := a.newWindow(applicationWindowOptions{primary: true}, f.build)
				Expect(err).To(MatchError(ContainSubstring("primary already exists")))
				Expect(f.platforms).To(HaveLen(2))
				Expect(sibling.Post(func() error {
					Fail("pending sibling work survived primary close")
					return nil
				})).To(Succeed())
				return nil
			}, func() error {
				if native {
					Expect(a.nativeClose(primary)).To(Succeed())
				} else {
					Expect(a.dispatchWindow(sibling, func(*window) error {
						Expect(primary.Close()).To(Succeed())
						_, err := a.newWindow(applicationWindowOptions{}, f.build)
						Expect(err).To(MatchError(ContainSubstring("shutting down")))
						return nil
					})).To(Succeed())
				}
				Expect(f.service(a, sibling)).To(Succeed())
				Expect(a.running()).To(BeFalse())
				Expect(sibling.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
				return nil
			})).To(Succeed())
			Expect(f.platforms[0].closed).To(Equal(1))
			Expect(f.platforms[1].closed).To(Equal(1))
		},
		Entry("from a native window close", true),
		Entry("from the handle while dispatching a sibling callback", false),
	)

	It("rolls back failed primary builds without claiming the role or affecting siblings", func() {
		cause := errors.New("build rejected")
		var escaped, sibling, primary *Handle
		Expect(a.run(func() error {
			sibling = f.openWindow(a, false)
			h, err := a.newWindow(applicationWindowOptions{primary: true}, func(h *Handle) (ui.Element, error) {
				escaped = h
				_, err := a.newWindow(applicationWindowOptions{}, f.build)
				Expect(err).To(MatchError(ContainSubstring("recursive")))
				Expect(h.Post(func() error {
					Fail("failed build ran queued work")
					return nil
				})).To(Succeed())
				Expect(h.Close()).To(Succeed())
				Expect(f.platforms[1].closed).To(BeZero())
				return nil, cause
			})
			Expect(h).To(BeNil())
			Expect(err).To(MatchError(cause))
			Expect(f.platforms[0].closed).To(BeZero())
			Expect(f.platforms[1].closed).To(Equal(1))
			Expect(escaped.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			primary = f.openWindow(a, true)
			return nil
		}, func() error {
			Expect(a.nativeClose(escaped)).To(Succeed())
			Expect(escaped.Close()).To(Succeed())
			Expect(f.service(a, escaped)).To(Succeed())
			called := false
			Expect(sibling.Post(func() error { called = true; return nil })).To(Succeed())
			Expect(f.service(a, sibling)).To(Succeed())
			Expect(called).To(BeTrue())
			return a.nativeClose(primary)
		})).To(Succeed())
	})

	It("lets a primary retry after the platform opener fails", func() {
		cause := errors.New("test open failed")
		a.open = func(options applicationWindowOptions) (applicationPlatform, error) {
			a.open = f.open
			return nil, cause
		}
		Expect(a.run(func() error {
			h, err := a.newWindow(applicationWindowOptions{primary: true}, func(*Handle) (ui.Element, error) {
				Fail("build ran without a platform")
				return nil, nil
			})
			Expect(h).To(BeNil())
			Expect(err).To(MatchError(cause))
			return f.openWindow(a, true).Close()
		}, func() error {
			Fail("the only committed window closed during setup")
			return nil
		})).To(Succeed())
		Expect(f.platforms).To(HaveLen(1))
		Expect(f.platforms[0].closed).To(Equal(1))
	})

	It("does not commit a root that fails discovery", func() {
		var escaped *Handle
		Expect(a.run(func() error {
			h, err := a.newWindow(applicationWindowOptions{primary: true}, func(h *Handle) (ui.Element, error) {
				escaped = h
				return &testElement{}, nil
			})
			Expect(h).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring("register root")))
			Expect(escaped.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			return f.openWindow(a, true).Close()
		}, func() error {
			Fail("the only committed window closed during setup")
			return nil
		})).To(Succeed())
		Expect(f.platforms[0].closed).To(Equal(1))
		Expect(f.platforms[1].closed).To(Equal(1))
	})

	It("defers a build-time primary close until the build commits", func() {
		var sibling *Handle
		Expect(a.run(func() error {
			sibling = f.openWindow(a, false)
			h, err := a.newWindow(applicationWindowOptions{primary: true}, func(h *Handle) (ui.Element, error) {
				Expect(h.Close()).To(Succeed())
				Expect(h.Close()).To(Succeed())
				Expect(a.running()).To(BeTrue())
				Expect(f.platforms[1].closed).To(BeZero())
				Expect(sibling.Post(func() error {
					Fail("sibling ran after closing primary committed")
					return nil
				})).To(Succeed())
				return f.build(h)
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(h).NotTo(BeNil())
			Expect(a.running()).To(BeFalse())
			return nil
		}, func() error {
			Fail("a primary closed before setup finished")
			return nil
		})).To(Succeed())
		Expect(f.platforms[0].closed).To(Equal(1))
		Expect(f.platforms[1].closed).To(Equal(1))
	})

	DescribeTable("only starts accessibility for a build-time close if the app remains active at commit",
		func(primary bool, wantOpens int, wantName string) {
			opens := 0
			a.accessibility.open = func(string, accessibilityDispatch) (accessibilityTransport, error) {
				opens++
				return nil, errors.New("test registry unavailable")
			}
			Expect(a.run(func() error {
				h, err := a.newWindow(applicationWindowOptions{primary: primary, accessibilityName: "App"}, func(h *Handle) (ui.Element, error) {
					Expect(h.Close()).To(Succeed())
					return f.build(h)
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(h).NotTo(BeNil())
				Expect(opens).To(Equal(wantOpens))
				Expect(a.accessibility.name).To(Equal(wantName))
				return nil
			}, func() error {
				Fail("the only committed window closed during setup")
				return nil
			})).To(Succeed())
			Expect(f.platforms[0].closed).To(Equal(1))
		},
		Entry("ordinary window still pins the name despite unavailable services", false, 1, "App"),
		Entry("primary window stops the app without starting registration", true, 0, ""),
	)

	It("rolls back a provisional window if Quit succeeds during its build", func() {
		var escaped *Handle
		Expect(a.run(func() error {
			h, err := a.newWindow(applicationWindowOptions{}, func(h *Handle) (ui.Element, error) {
				escaped = h
				quit := make(chan error, 1)
				go func() { quit <- a.Quit() }()
				Expect(<-quit).To(Succeed())
				Expect(h.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
				return f.build(h)
			})
			Expect(h).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring("shutting down")))
			return nil
		}, func() error {
			Fail("quit ended the app during setup")
			return nil
		})).To(Succeed())
		Expect(escaped.Close()).To(Succeed())
		Expect(f.platforms[0].closed).To(Equal(1))
	})

	It("cancels the remainder of an ordinary window's own mailbox batch at close", func() {
		var closing, sibling *Handle
		Expect(a.run(func() error {
			closing = f.openWindow(a, false)
			sibling = f.openWindow(a, false)
			Expect(closing.Post(closing.Close)).To(Succeed())
			return closing.Post(func() error {
				Fail("the closing window ran an unstarted callback")
				return nil
			})
		}, func() error {
			Expect(f.service(a, closing)).To(Succeed())
			Expect(f.platforms[0].closed).To(Equal(1))
			Expect(f.platforms[1].closed).To(BeZero())
			return a.nativeClose(sibling)
		})).To(Succeed())
	})

	DescribeTable("ends the application even if a terminal platform open error is ignored",
		func(fromCallback, matchOpenError bool) {
			cause := errors.New("test device loss during open")
			a.open = func(options applicationWindowOptions) (applicationPlatform, error) {
				if options.title == "device failure" {
					return nil, fmt.Errorf("%w: %w", sdl3.ErrGPUDeviceFailed, cause)
				}
				return f.open(options)
			}
			var sibling *Handle
			var callbackErr *openMatchingCallbackError
			failOpen := func() error {
				before := f.wakes.Load()
				h, err := a.newWindow(applicationWindowOptions{title: "device failure"}, func(*Handle) (ui.Element, error) {
					Fail("build ran after a terminal open error")
					return nil, nil
				})
				Expect(h).To(BeNil())
				Expect(err).To(MatchError(sdl3.ErrGPUDeviceFailed))
				Expect(f.wakes.Load()).To(Equal(before))
				Expect(sibling.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
				_, nextErr := a.newWindow(applicationWindowOptions{}, f.build)
				Expect(nextErr).To(MatchError(ContainSubstring("shutting down")))
				if matchOpenError {
					callbackErr = &openMatchingCallbackError{openError: err}
					return callbackErr
				}
				return nil
			}
			err := a.run(func() error {
				sibling = f.openWindow(a, false)
				if fromCallback {
					return sibling.Post(failOpen)
				}
				return failOpen()
			}, func() error {
				Expect(fromCallback).To(BeTrue(), "dispatch must not start after a terminal setup error")
				return f.service(a, sibling)
			})
			Expect(err).To(MatchError(sdl3.ErrGPUDeviceFailed))
			Expect(err).To(MatchError(cause))
			if callbackErr != nil {
				Expect(err).To(MatchError(callbackErr))
			}
			Expect(f.platforms[0].closed).To(Equal(1))
		},
		Entry("during setup", false, false),
		Entry("during a posted callback", true, false),
		Entry("when a posted callback returns an unrelated error with a matching Is", true, true),
	)

	It("rejects off-thread, out-of-callback, and repeated use", func() {
		_, err := a.newWindow(applicationWindowOptions{}, f.build)
		Expect(err).To(MatchError(ContainSubstring("setup or callback")))
		Expect(a.run(func() error {
			f.onThread.Store(false)
			result := make(chan error, 1)
			go func() {
				_, err := a.newWindow(applicationWindowOptions{}, f.build)
				result <- err
			}()
			Expect(<-result).To(MatchError(ContainSubstring("UI thread")))
			f.onThread.Store(true)
			f.openWindow(a, false)
			return nil
		}, func() error {
			_, err := a.newWindow(applicationWindowOptions{}, f.build)
			Expect(err).To(MatchError(ContainSubstring("setup or callback")))
			return a.Quit()
		})).To(Succeed())
		Expect(a.run(func() error { return nil }, func() error { return nil })).To(MatchError(ContainSubstring("already run")))
	})

	It("leaves work live after rejected close and quit wakes, then coalesces concurrent quit", func() {
		var h *Handle
		Expect(a.run(func() error {
			h = f.openWindow(a, true)
			return nil
		}, func() error {
			called := false
			Expect(h.Post(func() error { called = true; return nil })).To(Succeed())
			f.failWake.Store(true)
			Expect(h.Close()).To(MatchError(f.wakeErr))
			Expect(a.Quit()).To(MatchError(f.wakeErr))
			Expect(a.running()).To(BeTrue())
			Expect(f.service(a, h)).To(Succeed())
			Expect(called).To(BeTrue())
			f.failWake.Store(false)
			before := f.wakes.Load()
			const workers = 32
			var wg sync.WaitGroup
			start := make(chan struct{})
			results := make(chan error, workers)
			for range workers {
				wg.Go(func() { <-start; results <- a.Quit() })
			}
			close(start)
			wg.Wait()
			close(results)
			for err := range results {
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(f.wakes.Load() - before).To(Equal(int32(1)))
			Expect(a.running()).To(BeFalse())
			Expect(h.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			return nil
		})).To(Succeed())
		before := f.wakes.Load()
		Expect(a.Quit()).To(Succeed())
		Expect(h.Close()).To(Succeed())
		Expect(f.wakes.Load()).To(Equal(before))
	})

	joinedCause := errors.New("test joined callback failure")
	DescribeTable("returns callback errors that match the close sentinel",
		func(callbackErr, cause error) {
			var h, sibling *Handle
			err := a.run(func() error {
				h = f.openWindow(a, false)
				sibling = f.openWindow(a, false)
				return h.Post(func() error { return callbackErr })
			}, func() error { return f.service(a, h) })
			Expect(err).To(MatchError(cause))
			Expect(err.Error()).To(ContainSubstring("callback failed"))
			Expect(h.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			Expect(sibling.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			Expect(f.platforms[0].closed).To(Equal(1))
			Expect(f.platforms[1].closed).To(Equal(1))
		},
		Entry("when joined with another error", errors.Join(errCloseRequested, joinedCause), joinedCause),
		Entry("when matched by a custom Is method", closeMatchingCallbackError{}, closeMatchingCallbackError{}),
	)

	DescribeTable("rejects dispatch and window creation from input cleanup",
		func(shutdown bool, openError string) {
			var closing, sibling *Handle
			cancelled := false
			called := false
			Expect(a.run(func() error {
				sibling = f.openWindow(a, false)
				Expect(sibling.Post(func() error { called = true; return nil })).To(Succeed())
				h, err := a.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) {
					return &testElement{id: "root", event: func(_ *ui.EventContext, event ui.Event) bool {
						if event.Type == ui.EventPointerCancel {
							cancelled = true
							Expect(f.service(a, sibling)).To(MatchError(ContainSubstring("recursive application dispatch")))
							Expect(called).To(BeFalse())
							_, err := a.newWindow(applicationWindowOptions{}, f.build)
							Expect(err).To(MatchError(ContainSubstring(openError)))
						}
						return true
					}}, nil
				})
				closing = h
				return err
			}, func() error {
				f.platforms[1].size = testViewport
				Expect(a.dispatchWindow(closing, func(w *window) error {
					return w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown}})
				})).To(Succeed())
				if shutdown {
					return nil
				}
				Expect(a.nativeClose(closing)).To(Succeed())
				Expect(cancelled).To(BeTrue())
				Expect(f.service(a, sibling)).To(Succeed())
				Expect(called).To(BeTrue())
				return nil
			})).To(Succeed())
			Expect(cancelled).To(BeTrue())
			Expect(f.platforms).To(HaveLen(2))
		},
		Entry("while reaping one window with a live sibling", false, "setup or callback"),
		Entry("while shutting down the app", true, "shutting down"),
	)

	It("accepts one wake when Quit races with primary Close", func() {
		var primary, sibling *Handle
		Expect(a.run(func() error {
			primary = f.openWindow(a, true)
			sibling = f.openWindow(a, false)
			for _, h := range []*Handle{primary, sibling} {
				Expect(h.Post(func() error {
					Fail("pending callback survived shutdown")
					return nil
				})).To(Succeed())
			}
			return nil
		}, func() error {
			before := f.wakes.Load()
			ready := make(chan struct{}, 2)
			start := make(chan struct{})
			results := make(chan error, 2)
			for _, request := range []func() error{a.Quit, primary.Close} {
				go func() {
					ready <- struct{}{}
					<-start
					results <- request()
				}()
			}
			<-ready
			<-ready
			close(start)
			for range 2 {
				Expect(<-results).To(Succeed())
			}
			Expect(f.wakes.Load() - before).To(Equal(int32(1)))
			Expect(a.running()).To(BeFalse())
			Expect(primary.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			Expect(sibling.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			Expect(f.service(a, primary)).To(Succeed())
			return f.service(a, sibling)
		})).To(Succeed())
		Expect(f.platforms[0].closed).To(Equal(1))
		Expect(f.platforms[1].closed).To(Equal(1))
	})

	It("ignores a stale handle during a later application and joins runtime and cleanup errors", func() {
		var stale *Handle
		Expect(a.run(func() error {
			stale = f.openWindow(a, true)
			return stale.Close()
		}, func() error {
			Fail("the only committed window closed during setup")
			return nil
		})).To(Succeed())

		a = newApplication(f.open, f.wake, f.onThread.Load)
		runtimeErr := errors.New("test dispatcher failed")
		cleanupErr := errors.New("test platform cleanup failed")
		var current *Handle
		err := a.run(func() error {
			current = f.openWindow(a, true)
			f.platforms[1].closeErr = cleanupErr
			return nil
		}, func() error {
			before := f.wakes.Load()
			Expect(a.nativeClose(stale)).To(Succeed())
			Expect(stale.Close()).To(Succeed())
			Expect(f.wakes.Load()).To(Equal(before))
			Expect(a.running()).To(BeTrue())
			return runtimeErr
		})
		Expect(err).To(MatchError(runtimeErr))
		Expect(err).To(MatchError(cleanupErr))
		Expect(current.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		Expect(f.platforms[0].closed).To(Equal(1))
		Expect(f.platforms[1].closed).To(Equal(1))
	})

	DescribeTable("unwinds all opens before propagating a user panic",
		func(inBuild bool) {
			var first, second *Handle
			panicValue := new("test panic")
			Expect(func() {
				_ = a.run(func() error {
					first = f.openWindow(a, false)
					if inBuild {
						_, _ = a.newWindow(applicationWindowOptions{}, func(h *Handle) (ui.Element, error) {
							second = h
							panic(panicValue)
						})
					}
					second = f.openWindow(a, false)
					return second.Post(func() error { panic(panicValue) })
				}, func() error { return f.service(a, second) })
			}).To(PanicWith(panicValue))
			Expect(first.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			Expect(second.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
			Expect(f.platforms[0].closed).To(Equal(1))
			Expect(f.platforms[1].closed).To(Equal(1))
		},
		Entry("during build", true),
		Entry("from a posted callback", false),
	)
})
