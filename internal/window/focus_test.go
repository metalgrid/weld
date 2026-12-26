package window

import (
	"errors"
	"sync"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Queued window focus", func() {
	It("runs build and callback requests in Post order and checks current eligibility", func() {
		p := &fakePlatform{size: testViewport, focus: true}
		style := widget.DefaultStyle()
		first := widget.NewInputBox("first", widget.NewTextState(), style, nil)
		second := widget.NewInputBox("second", widget.NewTextState(), style, nil)
		disabled := widget.NewButton("disabled", "Disabled", style, nil)
		disabled.SetStateMetadata(ui.StateMetadata{Disabled: true})
		branch := &inputParent{testElement: &testElement{id: "branch"}, children: []ui.Element{second}, hidden: true}
		var handle *Handle
		Expect(runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			handle = h
			Expect(h.RequestFocus(first.ID())).To(Succeed())
			Expect(first.StateMetadata().Focus).To(BeFalse(), "build requests must not run inline")
			Expect(h.Post(func() error {
				Expect(p.intent.Owner).To(Equal(first.ID()))
				branch.hidden = false
				return nil
			})).To(Succeed())
			Expect(h.RequestFocus(second.ID())).To(Succeed())
			Expect(h.Post(func() error {
				Expect(first.StateMetadata().Focus).To(BeFalse())
				Expect(second.StateMetadata().Focus).To(BeTrue())
				Expect(p.intent.Owner).To(Equal(second.ID()))
				return nil
			})).To(Succeed())
			Expect(h.RequestBlur()).To(Succeed())
			Expect(h.Post(func() error {
				Expect(second.StateMetadata().Focus).To(BeFalse())
				Expect(p.intent).To(BeZero())
				return nil
			})).To(Succeed())
			Expect(h.RequestFocus(first.ID())).To(Succeed())
			Expect(h.Post(func() error {
				Expect(p.intent.Owner).To(Equal(first.ID()))
				branch.hidden = true
				return nil
			})).To(Succeed())
			Expect(h.RequestFocus(second.ID())).To(Succeed())
			Expect(h.Post(func() error {
				Expect(p.intent.Owner).To(Equal(first.ID()), "hidden target must not steal focus")
				branch.hidden = false
				branch.state.Disabled = true
				return nil
			})).To(Succeed())
			for _, id := range []ui.ID{second.ID(), disabled.ID(), "missing", ""} {
				Expect(h.RequestFocus(id)).To(Succeed())
				Expect(h.Post(func() error {
					Expect(p.intent.Owner).To(Equal(first.ID()), "skipped target %q must not steal focus", id)
					return nil
				})).To(Succeed())
			}
			Expect(h.Post(h.Close)).To(Succeed())
			return ui.NewColumn("root", first, branch, disabled), nil
		})).To(Succeed())
		Expect(handle.RequestFocus(first.ID())).To(MatchError(mailbox.ErrClosed))
		Expect(handle.RequestBlur()).To(MatchError(mailbox.ErrClosed))
	})

	It("reconciles stale capture without synthesizing a button activation", func() {
		p := &fakePlatform{size: testViewport}
		clicks := 0
		old := &applicationInputButton{Button: widget.NewButton("old", "Old", widget.DefaultStyle(), func() { clicks++ })}
		target := widget.NewButton("target", "Target", widget.DefaultStyle(), func() { clicks++ })
		branch := &inputParent{testElement: &testElement{id: "branch"}, children: []ui.Element{old}}
		w, err := newWindow(p, ui.NewColumn("root", branch, target))
		Expect(err).NotTo(HaveOccurred())
		h := &Handle{}
		h.core.Store(w)
		Expect(w.route(ui.Event{Type: ui.EventPointerDown, Target: old.ID()})).To(Succeed())
		Expect(old.StateMetadata().Active).To(BeTrue())
		branch.hidden = true
		Expect(h.RequestFocus(target.ID())).To(Succeed())
		Expect(h.Post(func() error {
			Expect(w.router.Focused()).To(Equal(target.ID()))
			Expect(old.StateMetadata().Active).To(BeFalse())
			Expect(old.pointer).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerCancel}))
			branch.hidden = false
			return nil
		})).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Wake: true})).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventPointerUp, Target: old.ID()})).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventPointerUp, Target: target.ID()})).To(Succeed())
		Expect(old.pointer).To(HaveLen(2))
		Expect(clicks).To(BeZero())
	})

	It("shares capacity and wake errors with Post and rejects concurrent producers after close", func() {
		p := &fakePlatform{size: testViewport}
		wakeErr := errors.New("test wake failed")
		Expect(runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			p.wakeErr = wakeErr
			Expect(h.RequestFocus("root")).To(MatchError(wakeErr))
			Expect(h.RequestBlur()).To(MatchError(wakeErr))
			p.wakeErr = nil
			Expect(h.Post(func() error { return nil })).To(Succeed())
			var producers sync.WaitGroup
			results := make(chan error, applicationMailboxCapacity-1)
			for i := range cap(results) {
				producers.Go(func() {
					if i%2 == 0 {
						results <- h.RequestFocus("root")
					} else {
						results <- h.RequestBlur()
					}
				})
			}
			producers.Wait()
			close(results)
			for err := range results {
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(h.RequestFocus("root")).To(MatchError(mailbox.ErrFull))
			Expect(h.RequestBlur()).To(MatchError(mailbox.ErrFull))
			Expect(h.Post(func() error { return nil })).To(MatchError(mailbox.ErrFull))
			Expect(h.Close()).To(Succeed())
			Expect(h.RequestFocus("root")).To(MatchError(mailbox.ErrClosed))
			Expect(h.RequestBlur()).To(MatchError(mailbox.ErrClosed))
			return &testElement{id: "root"}, nil
		})).To(Succeed())
	})
})
