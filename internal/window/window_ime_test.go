package window

import (
	"errors"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Window IME lifecycle", func() {
	var f *dispatcherFixture

	BeforeEach(func() {
		f = &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
	})

	It("cancels shared dropdown preedit when hiding before native focus loss", func() {
		state := widget.NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		dropdown := widget.NewDropdown("dropdown", []string{"Alpha", "Alpine"}, state, widget.DefaultStyle(), nil, true)
		search := dropdown.SearchInput().ID()
		p := &fakePlatform{size: testViewport, focus: true}
		w, err := newWindow(p, dropdown)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(dropdown.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{
			Event: ui.Event{Type: ui.EventTextEditing, Text: "変", EditStart: -1, EditLength: -1},
		})).To(Succeed())
		Expect(w.router.Focus(search)).To(Succeed())
		backspace := sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Backspace"}}
		Expect(w.routeNative(backspace)).To(Succeed())
		Expect(p.intent.Owner).To(Equal(dropdown.ID()))
		Expect(state.SearchText()).To(Equal("Al"), "preedit survives focus changes within its native owner")

		p.size = ui.Size{Height: testViewport.Height}
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true, CancelPointer: true})).To(Succeed())
		size, err := w.frameSize()
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(BeZero())
		Expect(w.draw(size)).To(BeFalse())
		Expect(p.intent).To(BeZero())

		// SDL sends no editing cancellation once the native session is stopped.
		p.focus = false
		Expect(w.routeNative(sdl3.EventResult{FocusLost: true, Redraw: true})).To(Succeed())
		p.size, p.focus = testViewport, true
		Expect(w.frameSize()).To(Equal(testViewport))
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true, Redraw: true})).To(Succeed())
		Expect(w.router.Focused()).To(Equal(search))
		Expect(p.intent.Owner).To(Equal(dropdown.ID()))
		Expect(w.routeNative(backspace)).To(Succeed())
		Expect(state.SearchText()).To(Equal("A"), "stale preedit must not swallow Backspace")
	})

	DescribeTable("does not cancel preedit at hide after it has already ended", func(end ui.Event) {
		p := &fakePlatform{size: testViewport, focus: true}
		first := &testElement{id: "first", intent: ui.TextInputIntent{Owner: "first", Mode: ui.TextInputText}}
		second := &testElement{id: "second", intent: ui.TextInputIntent{Owner: "second", Mode: ui.TextInputText}}
		cancellations := 0
		record := func(_ *ui.EventContext, event ui.Event) bool {
			if event.Type == ui.EventTextEditing && event.Text == "" {
				cancellations++
			}
			return true
		}
		first.event, second.event = record, record
		w, err := newWindow(p, ui.NewColumn("root", first, second))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(first.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "変"}})).To(Succeed())
		if end.Type == ui.EventNone {
			Expect(w.router.Focus(second.ID())).To(Succeed())
			Expect(w.syncTextInput()).To(Succeed())
			Expect(p.intent).To(Equal(second.intent))
			Expect(w.router.Focus(first.ID())).To(Succeed())
			Expect(w.syncTextInput()).To(Succeed())
		} else {
			Expect(w.routeNative(sdl3.EventResult{Event: end})).To(Succeed())
		}
		beforeHide := cancellations
		p.size = ui.Size{}
		Expect(w.frameSize()).To(BeZero())
		Expect(w.draw(ui.Size{})).To(BeFalse())
		Expect(p.intent).To(BeZero())
		Expect(cancellations).To(Equal(beforeHide))
	}, Entry("after committed text", ui.Event{Type: ui.EventTextInput, Text: "変"}),
		Entry("after an empty editing event", ui.Event{Type: ui.EventTextEditing}),
		Entry("after switching owners and then switching back", ui.Event{}))

	DescribeTable("synchronizes timed focus transfers before repaint while a frame retry is pending", func(returnToFirst bool) {
		first := &testElement{id: "first", intent: ui.TextInputIntent{Owner: "first", Mode: ui.TextInputText}}
		second := &testElement{id: "second", intent: ui.TextInputIntent{Owner: "second", Mode: ui.TextInputText}}
		const delay = 4 * time.Millisecond
		at := f.now.Add(delay)
		waits := 0
		f.source.timed = func(wait time.Duration) (applicationEvent, bool, error) {
			p := f.platforms[0]
			Expect(p.frames).To(Equal(1))
			waits++
			switch waits {
			case 1:
				Expect(wait).To(Equal(delay))
				Expect(p.intent).To(Equal(first.intent))
				f.now = at
				return applicationEvent{}, false, nil
			case 2:
				Expect(wait).To(Equal(applicationRetryDelay - delay))
				if returnToFirst {
					Expect(p.intent).To(Equal(first.intent))
				} else {
					Expect(p.intent).To(Equal(second.intent))
				}
				return applicationEvent{quit: true}, true, nil
			default:
				return applicationEvent{}, false, errors.New("unexpected retry wait")
			}
		}
		Expect(f.dispatcher.run(func() error {
			h, err := f.dispatcher.app.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) {
				return ui.NewColumn("root", first, second), nil
			})
			if err != nil {
				return err
			}
			w, p := h.core.Load(), f.platforms[0]
			p.focus, p.skips = true, 1
			Expect(w.router.Focus(first.ID())).To(Succeed())
			Expect(w.schedule("transfer", at, func(time.Time) error { return w.router.Focus(second.ID()) })).To(BeTrue())
			if returnToFirst {
				Expect(w.schedule("return", at, func(time.Time) error {
					Expect(p.intent).To(Equal(second.intent), "the previous callback must reconcile before this one starts")
					return w.router.Focus(first.ID())
				})).To(BeTrue())
			}
			return nil
		})).To(Succeed())
		Expect(waits).To(Equal(2))
	}, Entry("for one transfer", false), Entry("between callbacks in the same batch", true))

	DescribeTable("only reconciles a successful timed callback while the window is still open", func(closing, fails bool) {
		p := &fakePlatform{size: testViewport, focus: true}
		root := &testElement{id: "root", intent: ui.TextInputIntent{Owner: "root", Mode: ui.TextInputText}}
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(root.ID())).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())

		callbackErr := errors.New("callback failed")
		syncErr := errors.New("text input failed")
		p.ownerErr = syncErr
		Expect(w.schedule("mutate", f.now, func(time.Time) error {
			w.router.Blur()
			if closing {
				return w.Close()
			}
			if fails {
				return callbackErr
			}
			return nil
		})).To(BeTrue())
		err = w.deadlines.RunDue(f.now)
		switch {
		case closing:
			Expect(err).NotTo(HaveOccurred())
			Expect(p.intent).To(Equal(root.intent), "close cleanup owns stopping the session")
		case fails:
			Expect(err).To(MatchError(callbackErr))
			Expect(err).To(MatchError(ContainSubstring("window: timed callback")))
			Expect(p.intent).To(Equal(root.intent))
		default:
			Expect(err).To(MatchError(syncErr))
			Expect(err).To(MatchError(ContainSubstring("window: sync text input")))
		}
	}, Entry("skips synchronization after accepted close", true, false), Entry("preserves callback errors", false, true), Entry("propagates synchronization errors", false, false))
})
