package window

import (
	"context"
	"errors"
	"strings"
	"time"
	"unsafe"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type applicationAccessibilityProbe struct {
	fakeAccessibilityTransport
	dispatch     accessibilityDispatch
	opens        []string
	openErr      error
	publishes    int
	onPublish    func()
	closeStarted chan struct{}
	closeRelease chan struct{}
	closeDone    chan struct{}
}

func (p *applicationAccessibilityProbe) open(name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
	p.opens = append(p.opens, name)
	p.dispatch = dispatch
	if p.openErr != nil {
		return nil, p.openErr
	}
	return p, nil
}

func (p *applicationAccessibilityProbe) Publish(snapshot semantics.Snapshot) {
	p.fakeAccessibilityTransport.Publish(snapshot)
	p.publishes++
	if p.onPublish != nil {
		p.onPublish()
	}
}

type accessibilityCleanupPlatform struct {
	applicationPlatform
	onTextCleanup func()
}

func (p *accessibilityCleanupPlatform) SetTextInput(intent ui.TextInputIntent) error {
	if p.onTextCleanup != nil {
		p.onTextCleanup()
	}
	return p.applicationPlatform.SetTextInput(intent)
}

func (p *applicationAccessibilityProbe) Close() error {
	close(p.closeStarted)
	<-p.closeRelease
	close(p.closeDone)
	return nil
}

var _ = Describe("Application accessibility", func() {
	var a *application
	var f *lifecycleFixture
	var probe *applicationAccessibilityProbe
	var wakes chan struct{}

	BeforeEach(func() {
		probe = &applicationAccessibilityProbe{
			closeStarted: make(chan struct{}), closeRelease: make(chan struct{}), closeDone: make(chan struct{}),
		}
		DeferCleanup(func() { close(probe.closeRelease) })
		wakes = make(chan struct{}, 10)
		f = &lifecycleFixture{}
		f.onThread.Store(true)
		a = newApplication(f.open, func() error {
			wakes <- struct{}{}
			return nil
		}, f.onThread.Load)
		a.accessibility.open = probe.open
	})

	It("pins the first committed named opt-in despite registration failure", func() {
		probe.openErr = errors.New("test registry unavailable")
		Expect(a.run(func() error {
			_, err := a.newWindow(applicationWindowOptions{accessibilityName: "failed"}, func(*Handle) (ui.Element, error) {
				return nil, errors.New("test build failed")
			})
			Expect(err).To(MatchError(ContainSubstring("test build failed")))
			Expect(probe.opens).To(BeEmpty())
			f.openWindow(a, false) // Unnamed windows never reserve a name.
			first, err := a.newWindow(applicationWindowOptions{accessibilityName: "actual"}, f.build)
			Expect(err).NotTo(HaveOccurred())
			Expect(first.Close()).To(Succeed())
			count := len(f.platforms)
			_, err = a.newWindow(applicationWindowOptions{accessibilityName: "failed"}, func(*Handle) (ui.Element, error) {
				Fail("conflict reached the builder")
				return nil, nil
			})
			Expect(err).To(MatchError(ContainSubstring("accessibility application name conflicts")))
			Expect(f.platforms).To(HaveLen(count))
			_, err = a.newWindow(applicationWindowOptions{accessibilityName: "actual"}, f.build)
			Expect(err).NotTo(HaveOccurred())
			return nil
		}, func() error { return nil })).To(Succeed())
		Expect(probe.opens).To(Equal([]string{"actual"}))
		Expect(probe.closeStarted).NotTo(BeClosed())
	})

	It("retires an entire close batch before the first cleanup callback", func() {
		var platforms []*accessibilityCleanupPlatform
		a.open = func(options applicationWindowOptions) (applicationPlatform, error) {
			p, err := f.open(options)
			wrapped := &accessibilityCleanupPlatform{applicationPlatform: p}
			platforms = append(platforms, wrapped)
			return wrapped, err
		}
		var handles []*Handle
		Expect(a.run(func() error {
			for range 3 {
				h, err := a.newWindow(applicationWindowOptions{accessibilityName: "App"}, f.build)
				Expect(err).NotTo(HaveOccurred())
				handles = append(handles, h)
			}
			return nil
		}, func() error {
			roots := probe.snapshot.Roots()
			Expect(roots).To(HaveLen(3))
			before := probe.publishes
			cleanups := 0
			probe.onPublish = func() {
				Expect(a.mu.TryLock()).To(BeTrue(), "transport called under application lock")
				a.mu.Unlock()
			}
			for _, p := range platforms[:2] {
				p.onTextCleanup = func() {
					cleanups++
					Expect(handles[0].core.Load()).To(BeNil())
					Expect(handles[1].core.Load()).To(BeNil())
					Expect(probe.snapshot.Roots()).To(Equal(roots[2:]))
					Expect(probe.publishes).To(Equal(before + 1))
				}
			}
			Expect(a.turn(func() error {
				Expect(handles[0].Close()).To(Succeed())
				return handles[1].Close()
			})).To(Succeed())
			Expect(cleanups).To(Equal(2))
			Expect(probe.closeStarted).NotTo(BeClosed())
			return nil
		})).To(Succeed())
	})

	It("does not retain backing storage for a window's accessibility name or title", func() {
		backing := "AppTitle" + strings.Repeat("x", 64<<10)
		name, title := backing[:3], backing[3:8]
		Expect(a.run(func() error {
			h, err := a.newWindow(applicationWindowOptions{accessibilityName: name, title: title}, f.build)
			Expect(err).NotTo(HaveOccurred())
			options := h.core.Load().a11y.options
			Expect(options.name).To(Equal(name))
			Expect(options.title).To(Equal(title))
			Expect(unsafe.StringData(options.name) == unsafe.StringData(name)).To(BeFalse(), "retained window name shares caller storage")
			Expect(unsafe.StringData(options.title) == unsafe.StringData(title)).To(BeFalse(), "retained title shares caller storage")
			Expect(unsafe.StringData(a.accessibility.name) == unsafe.StringData(name)).To(BeFalse(), "pinned name shares caller storage")
			return nil
		}, func() error { return nil })).To(Succeed())
	})

	It("does not capture an action admitted between wake consumption and capture", func(ctx SpecContext) {
		a.sharedWake = &applicationWake{signal: a.wake}
		a.wake = a.sharedWake.notify
		a.targets = make(map[applicationPlatform]*applicationWindow)
		var h *Handle
		Expect(a.run(func() error {
			var err error
			h, err = a.newWindow(applicationWindowOptions{accessibilityName: "App"}, func(*Handle) (ui.Element, error) {
				return widget.NewButton("button", "Act", widget.DefaultStyle(), func() {}), nil
			})
			return err
		}, func() error {
			entry := a.windows[h]
			size := ui.Size{Width: 250, Height: 125}
			entry.platform.(*lifecyclePlatform).size = size
			_, err := entry.core.draw(size)
			Expect(err).NotTo(HaveOccurred())
			Expect(a.wake()).To(Succeed())
			older := a.sharedWake.consume()
			id := probe.snapshot.Children(probe.snapshot.Roots()[0])[0]
			result := make(chan bool, 1)
			go func() { result <- probe.dispatch(ctx, id, semantics.ActionActivate) }()
			Eventually(entry.core.a11y.handoff.CapturePending).ShouldNot(BeZero())
			entry.captureAccessibility(older)
			Expect(entry.pendingAction).To(BeZero())
			entry.captureAccessibility(a.sharedWake.consume())
			Expect(entry.readyAccessibility()).To(BeTrue())
			Expect(entry.dispatchAccessibility()).To(Succeed())
			Eventually(result).Should(Receive(BeTrue()))
			return nil
		})).To(Succeed())
	})

	It("routes only to the scoped target and retires queued and stale targets without closing siblings", func(ctx SpecContext) {
		local := ui.ID(strings.Repeat("a", semantics.MaxIDBytes-1) + "/")
		var first, second *Handle
		var count1, count2 int
		add := func(title string, count *int) *Handle {
			h, err := a.newWindow(applicationWindowOptions{accessibilityName: "App", title: title}, func(*Handle) (ui.Element, error) {
				style := widget.DefaultStyle()
				button := widget.NewButton(local, title, style, func() { (*count)++ })
				state := widget.NewTextState()
				state.SetText("never expose this password")
				password := widget.NewPasswordBox("password", state, style, nil)
				password.SetAccessibleName("Explicit password label")
				return ui.NewColumn("root", button, password), nil
			})
			Expect(err).NotTo(HaveOccurred())
			return h
		}
		paint := func(h *Handle) {
			Expect(a.dispatchWindow(h, func(w *window) error {
				w.platform.(*lifecyclePlatform).size = ui.Size{Width: 250, Height: 125}
				_, err := w.draw(ui.Size{Width: 250, Height: 125})
				return err
			})).To(Succeed())
		}
		request := func(ctx context.Context, id ui.ID) <-chan bool {
			result := make(chan bool, 1)
			go func() { result <- probe.dispatch(ctx, id, semantics.ActionActivate) }()
			Eventually(wakes).Should(Receive())
			return result
		}
		drain := func(h *Handle) {
			Expect(a.dispatchWindow(h, func(w *window) error {
				return w.drainAccessibility(w.applicationAccessibilityPending())
			})).To(Succeed())
		}
		Expect(a.run(func() error {
			first = add("First", &count1)
			f.openWindow(a, false)
			second = add("Second", &count2)
			return nil
		}, func() error {
			Expect(probe.opens).To(Equal([]string{"App"}))
			roots := probe.snapshot.Roots()
			Expect(roots).To(HaveLen(2))
			for i, title := range []string{"First", "Second"} {
				root, ok := probe.snapshot.Node(roots[i])
				Expect(ok).To(BeTrue())
				Expect(root.Label).To(Equal(title))
			}
			paint(first)
			paint(second)
			one := probe.snapshot.Children(roots[0])[0]
			children := probe.snapshot.Children(roots[1])
			Expect(children).To(HaveLen(2))
			two := children[0]
			password, ok := probe.snapshot.Node(children[1])
			Expect(ok).To(BeTrue())
			Expect(password.Label).To(Equal("Explicit password label"))
			Expect(password.Role).To(Equal(semantics.RolePasswordField))
			Expect(probe.dispatch(ctx, password.ID, semantics.ActionActivate)).To(BeFalse())
			Expect(one).NotTo(Equal(two))
			_, id, ok := semantics.SplitScopedID(two)
			Expect(ok).To(BeTrue())
			Expect(id).To(Equal(local))
			result := request(ctx, two)
			Expect(a.dispatchWindow(first, func(w *window) error {
				Expect(w.applicationAccessibilityPending()).To(BeZero())
				return nil
			})).To(Succeed())
			drain(second)
			Eventually(result).Should(Receive(BeTrue()))
			Expect(count1).To(BeZero())
			Expect(count2).To(Equal(1))

			// Run a callback ahead of an already accepted action. The prior
			// frame cannot authorize dispatch after the callback changes state.
			queued := request(ctx, one)
			Expect(first.Post(func() error { return first.core.Load().router.SetDisabled(local, true) })).To(Succeed())
			Expect(a.dispatchWindow(first, func(w *window) error {
				Expect(w.serviceApplicationCallbacks()).To(Succeed())
				Expect(w.applicationAccessibilityPending()).To(BeZero())
				return nil
			})).To(Succeed())
			paint(first)
			drain(first)
			Eventually(queued).Should(Receive(BeFalse()))
			Expect(count1).To(BeZero())

			paint(second)
			expired, cancel := context.WithDeadline(ctx, time.Time{})
			defer cancel()
			Expect(probe.dispatch(expired, two, semantics.ActionActivate)).To(BeFalse())
			queued = request(ctx, two)
			var reopened *Handle
			Expect(a.turn(func() error {
				Expect(second.Close()).To(Succeed())
				reopened = add("Reopened", &count2)
				return nil
			})).To(Succeed())
			Eventually(queued).Should(Receive(BeFalse()))
			Expect(probe.closeStarted).NotTo(BeClosed())
			paint(reopened)
			remaining := probe.snapshot.Roots()
			Expect(remaining).To(HaveLen(2))
			Expect(remaining[0]).To(Equal(roots[0]))
			fresh := probe.snapshot.Children(remaining[1])[0]
			Expect(fresh).NotTo(Equal(two))
			Expect(probe.dispatch(ctx, two, semantics.ActionActivate)).To(BeFalse())
			result = request(ctx, fresh)
			drain(reopened)
			Eventually(result).Should(Receive(BeTrue()))
			Expect(count2).To(Equal(2))

			// The other original window is still actionable on its old path.
			Expect(a.dispatchWindow(first, func(w *window) error {
				return w.router.SetDisabled(local, false)
			})).To(Succeed())
			paint(first)
			result = request(ctx, one)
			drain(first)
			Eventually(result).Should(Receive(BeTrue()))
			Expect(count1).To(Equal(1))

			// Quit releases an accepted producer without a UI dispatch.
			paint(first)
			queued = request(ctx, one)
			Expect(a.Quit()).To(Succeed())
			Eventually(queued).Should(Receive(BeFalse()))
			Expect(count1).To(Equal(1))
			return nil
		})).To(Succeed())
		Expect(probe.snapshot.Roots()).To(BeEmpty())
		Eventually(probe.closeStarted).Should(BeClosed())
		Expect(probe.closeDone).NotTo(BeClosed(), "transport cannot delay application teardown")
		for _, p := range f.platforms {
			Expect(p.closed).To(Equal(1))
		}
	})
})
