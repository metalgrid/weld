package window

import (
	"errors"
	"time"

	"github.com/metalgrid/weld/internal/tray"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Application tray", func() {
	var f *dispatcherFixture
	var app *application
	var options *TrayOptions
	var host *traySession
	var activate int
	var idle int
	BeforeEach(func() {
		f = &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
		app = f.dispatcher.app
		app.startTray = func(s *traySession, c *tray.Config) { host = s }
		options = &TrayOptions{Config: tray.Config{ID: "org.weld.Test", Items: []tray.Item{{ID: tray.OpenID}, {ID: tray.QuitID}}}, KeepAlive: true, Activate: func() { activate++ }}
		activate, idle = 0, 0
	})
	setup := func() error {
		h := f.openWindow(false, nil)
		Expect(app.setTray(options)).To(Succeed())
		host.host(true)
		return h.Close()
	}
	wake := func() (applicationEvent, error) {
		e, ok := f.source.poll()
		Expect(ok).To(BeTrue())
		return e, nil
	}
	It("blocks without polling, reopens and quits unconditionally", func() {
		options.Activate = func() { activate++; f.openWindow(false, nil) }
		f.source.idle = func() (applicationEvent, error) {
			idle++
			switch idle {
			case 1:
				Expect(f.platforms[0].closed).To(Equal(1))
				Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeTrue())
			case 2:
				Expect(f.platforms).To(HaveLen(2))
				Expect(f.platforms[1].frames).To(Equal(1))
				Expect(host.send(tray.Action{Revision: 1, ID: tray.QuitID})).To(BeTrue())
			default:
				Fail("did not exit")
			}
			return wake()
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(activate).To(Equal(1))
		Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeFalse())
		Expect(f.platforms[1].closed).To(Equal(1))
	})
	It("ends on the loss deadline even without another wake", func() {
		f.source.idle = func() (applicationEvent, error) { idle++; host.host(false); return wake() }
		f.source.timed = func(d time.Duration) (applicationEvent, bool, error) {
			Expect(d).To(Equal(5 * time.Second))
			f.now = f.now.Add(d)
			return applicationEvent{}, false, nil
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(idle).To(Equal(1))
	})
	It("recovers before expiry and can remove the tray without a window", func() {
		options.Activate = func() { Expect(app.setTray(nil)).To(Succeed()) }
		f.source.idle = func() (applicationEvent, error) {
			idle++
			if idle == 1 {
				host.host(false)
			} else {
				Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeTrue())
			}
			return wake()
		}
		f.source.timed = func(d time.Duration) (applicationEvent, bool, error) {
			f.now = f.now.Add(4 * time.Second)
			host.host(true)
			e, err := wake()
			return e, true, err
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(idle).To(Equal(2))
	})
	DescribeTable("does not keep an unreachable process alive", func(primary, connected, keep bool) {
		Expect(f.dispatcher.run(func() error {
			h := f.openWindow(primary, nil)
			options.KeepAlive = keep
			Expect(app.setTray(options)).To(Succeed())
			if connected {
				host.host(true)
			}
			return h.Close()
		})).To(Succeed())
		Expect(f.platforms[0].closed).To(Equal(1))
	}, Entry("primary", true, true, true), Entry("unconfirmed", false, false, true), Entry("ordinary lifetime", false, true, false))
	It("rejects stale updates and drops work from replaced menus", func() {
		f.source.idle = func() (applicationEvent, error) {
			Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeFalse())
			Expect(host.send(tray.Action{Revision: 2, ID: tray.QuitID})).To(BeTrue())
			return wake()
		}
		Expect(f.dispatcher.run(func() error {
			Expect(setup()).To(Succeed())
			Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeTrue())
			return app.setTray(options)
		})).To(Succeed())
		Expect(activate).To(BeZero())
	})
	It("updates a live menu without invoking a retired callback", func() {
		var ids []int32
		var oldID int32
		options.Config.Items = append(options.Config.Items, tray.Item{Label: "Change"})
		options.Actions = []func(){nil, nil, func() {
			ids = append(ids, oldID)
			replacement := *options
			replacement.Actions = []func(){nil, nil, func() { ids = append(ids, host.options.Config.Items[2].ID); Expect(app.setTray(nil)).To(Succeed()) }}
			Expect(app.setTray(&replacement)).To(Succeed())
		}}
		f.source.idle = func() (applicationEvent, error) {
			idle++
			switch idle {
			case 1:
				oldID = host.options.Config.Items[2].ID
				for range 2 {
					Expect(host.send(tray.Action{Revision: 1, ID: oldID})).To(BeTrue())
				}
			case 2:
				update := <-host.updates
				Expect(update.Revision).To(Equal(uint32(2)))
				Expect(update.Items[2].ID).NotTo(Equal(oldID))
				Expect(host.send(tray.Action{Revision: 2, ID: update.Items[2].ID})).To(BeTrue())
			default:
				Fail("did not exit after tray removal")
			}
			return wake()
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(ids).To(Equal([]int32{3, 4}))
	})
	It("requires a committed window even if registration finishes during setup", func() {
		Expect(f.dispatcher.run(func() error {
			Expect(app.setTray(options)).To(Succeed())
			host.host(true)
			return nil
		})).To(Succeed())
		Expect(host.active).To(BeFalse())
	})
	It("invalidates the rest of a batch on host replacement", func() {
		options.Activate = func() { activate++; host.host(false); host.host(true) }
		f.source.idle = func() (applicationEvent, error) {
			idle++
			if idle == 1 {
				for range 2 {
					Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeTrue())
				}
				return wake()
			}
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(activate).To(Equal(1))
	})
	It("does not grant a late recovery during a long UI callback", func() {
		options.Activate = func() { host.host(false); f.now = f.now.Add(6 * time.Second); host.host(true) }
		f.source.idle = func() (applicationEvent, error) {
			idle++
			if idle > 1 {
				return applicationEvent{quit: true}, nil
			}
			Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeTrue())
			return wake()
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(idle).To(Equal(1))
	})
	It("joins the tray worker during shutdown", func() {
		stopped := make(chan struct{})
		app.startTray = func(s *traySession, _ *tray.Config) {
			host = s
			app.trayWorkers.Go(func() {
				defer close(stopped)
				<-s.ctx.Done()
				s.host(true)
			})
		}
		Expect(f.dispatcher.run(func() error {
			Expect(app.setTray(options)).To(Succeed())
			return app.Quit()
		})).To(Succeed())
		Expect(stopped).To(BeClosed())
		Expect(host.connected).To(BeFalse())
	})
	It("gives Quit priority when actions fill the queue", func() {
		f.source.idle = func() (applicationEvent, error) {
			for range 32 {
				Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeTrue())
			}
			Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeFalse())
			Expect(host.send(tray.Action{Revision: 1, ID: tray.QuitID})).To(BeTrue())
			return wake()
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(activate).To(BeZero())
	})
	It("rejects off-thread and late changes", func() {
		Expect(f.dispatcher.run(func() error {
			app.onThread = func() bool { return false }
			Expect(app.setTray(options)).To(HaveOccurred())
			app.onThread = func() bool { return true }
			return nil
		})).To(Succeed())
		Expect(app.setTray(nil)).To(HaveOccurred())
	})
	It("rejects an action on failed wake without executing it", func() {
		f.source.idle = func() (applicationEvent, error) {
			f.source.wakeErr = errors.New("wake failed")
			Expect(host.send(tray.Action{Revision: 1, ID: tray.OpenID})).To(BeFalse())
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(setup)).To(Succeed())
		Expect(activate).To(BeZero())
	})
})
