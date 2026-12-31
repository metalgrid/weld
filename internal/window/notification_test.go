package window

import (
	"context"
	"time"

	"github.com/metalgrid/weld/internal/notify"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Notification ownership", func() {
	It("keeps the application owner live after one window closes and cancels both on Quit", func() {
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher = d
		app := &Application{}
		app.active.Store(d.app)
		var retired, live *Notification
		started := make(chan string, 2)
		stopped := make(chan string, 2)
		d.app.notifications.run = func(ctx context.Context, r notify.Request, _ <-chan notify.Request, emit func(notify.Event)) {
			started <- r.Title
			emit(notify.Event{Kind: notify.Accepted, Revision: 1})
			<-ctx.Done()
			stopped <- r.Title
			emit(notify.Event{Kind: notify.Action, Revision: 1})
		}
		f.source.idle = func() (applicationEvent, error) {
			Eventually(func() bool { f.source.mu.Lock(); defer f.source.mu.Unlock(); return len(f.source.events) > 0 }, time.Second).Should(BeTrue())
			e, _ := f.source.poll()
			return e, nil
		}
		Expect(d.run(func() error {
			first := f.openWindow(false, nil)
			f.openWindow(false, nil)
			var err error
			retired, err = first.Notify(NotificationOptions{Receive: func(notify.Event) { Fail("retired owner") }})
			Expect(err).NotTo(HaveOccurred())
			Expect(first.Close()).To(Succeed())
			live, err = app.Notify(NotificationOptions{Request: notify.Request{Title: "app"}, Receive: func(e notify.Event) {
				Expect(e.Kind).To(Equal(notify.Accepted))
				Expect(retired.Dismiss()).To(MatchError(ErrNotificationExpired))
				Expect(app.Quit()).To(Succeed())
			}})
			return err
		})).To(Succeed())
		Expect(started).To(Receive(Equal("app")))
		Expect(started).NotTo(Receive())
		Expect(stopped).To(Receive(Equal("app")))
		Expect(live.Dismiss()).To(MatchError(ErrNotificationExpired))
	})
	It("withdraws despite a full callback queue on dismissal", func() {
		w := newWindowCore(&fakePlatform{})
		g := &notificationGroup{}
		gate := make(chan struct{})
		withdrawing := make(chan struct{})
		g.run = func(ctx context.Context, _ notify.Request, _ <-chan notify.Request, emit func(notify.Event)) {
			<-gate
			emit(notify.Event{Kind: notify.Accepted, Revision: 1})
			<-ctx.Done()
			close(withdrawing)
			emit(notify.Event{Kind: notify.Closed, Revision: 1})
		}
		n, err := g.start(nil, w.mailbox, NotificationOptions{Receive: func(e notify.Event) {}})
		Expect(err).NotTo(HaveOccurred())
		_, err = w.mailbox.Drain()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { w.mailbox.Stop(); g.stop(nil); g.workers.Wait() })
		for range 256 {
			Expect(w.mailbox.Post(func() error { return nil })).To(Succeed())
		}
		close(gate)
		Expect(n.Dismiss()).To(Succeed())
		Eventually(withdrawing, time.Second).Should(BeClosed())
	})

	It("suppresses pending actions if the service fails before UI dispatch", func() {
		w := newWindowCore(&fakePlatform{})
		g := &notificationGroup{}
		var events []notify.Kind
		gate := make(chan struct{})
		g.run = func(_ context.Context, _ notify.Request, _ <-chan notify.Request, emit func(notify.Event)) {
			<-gate
			for _, k := range []notify.Kind{notify.Accepted, notify.Action, notify.Failed} {
				emit(notify.Event{Kind: k, Revision: 1})
			}
		}
		_, err := g.start(nil, w.mailbox, NotificationOptions{Receive: func(e notify.Event) { events = append(events, e.Kind) }})
		Expect(err).NotTo(HaveOccurred())
		_, err = w.mailbox.Drain()
		Expect(err).NotTo(HaveOccurred())
		close(gate)
		g.workers.Wait()
		_, err = w.mailbox.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(events).NotTo(ContainElement(notify.Action))
		Expect(events).To(ContainElement(notify.Failed))
	})
	It("retires queued actions on replacement and allows dismissal from acceptance", func() {
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		var got []string
		var n *Notification
		d.app.notifications.run = func(ctx context.Context, r notify.Request, updates <-chan notify.Request, emit func(notify.Event)) {
			emit(notify.Event{Kind: notify.Accepted, Revision: 1})
			emit(notify.Event{Kind: notify.Action, Revision: 1})
			select {
			case <-updates:
			case <-ctx.Done():
				return
			}
			emit(notify.Event{Kind: notify.Accepted, Revision: 2})
			<-ctx.Done()
			emit(notify.Event{Kind: notify.Closed, Revision: 2})
		}
		f.dispatcher = d
		f.source.idle = func() (applicationEvent, error) {
			Eventually(func() bool { f.source.mu.Lock(); defer f.source.mu.Unlock(); return len(f.source.events) > 0 }, time.Second).Should(BeTrue())
			e, _ := f.source.poll()
			return e, nil
		}
		Expect(d.run(func() error {
			h := f.openWindow(false, nil)
			var err error
			n, err = h.Notify(NotificationOptions{Receive: func(e notify.Event) {
				if e.Kind != notify.Accepted {
					Fail("stale action")
					return
				}
				got = append(got, "first")
				Expect(n.Replace(NotificationOptions{Receive: func(e notify.Event) {
					switch e.Kind {
					case notify.Accepted:
						got = append(got, "second")
						Expect(n.Dismiss()).To(Succeed())
					case notify.Closed:
						got = append(got, "closed")
						Expect(h.Close()).To(Succeed())
					}
				}})).To(Succeed())
			}})
			return err
		})).To(Succeed())
		Expect(got).To(Equal([]string{"first", "second", "closed"}))
		Expect(n.Dismiss()).To(MatchError(ErrNotificationExpired))
	})
})
