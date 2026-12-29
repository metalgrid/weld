package window

import (
	"context"
	"strings"
	"time"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Model the committed root replacement at the accessibility hook boundary.
func (w *window) replaceAccessibilityTestRoot(root ui.Element) error {
	w.router.Stop()
	w.router = ui.Router{}
	if err := w.attachRoot(root); err != nil {
		return err
	}
	return w.retireTreeAccessibility()
}

var _ = Describe("Accessibility after a root replacement", func() {
	local := ui.ID(strings.Repeat("é", semantics.MaxIDBytes/2-1) + "/a")
	button := func(count *int) ui.Element {
		return widget.NewButton(local, "Act", widget.DefaultStyle(), func() { (*count)++ })
	}

	It("refuses an old standalone wake after queued removal and reinsertion with the same ID", func(spec SpecContext) {
		ctx, cancel := context.WithTimeout(spec, 5*time.Second)
		defer cancel()
		p := &accessibilityPlatform{fakePlatform: fakePlatform{size: testViewport, focus: true}}
		probe := &accessibilityProbe{}
		var handle *Handle
		var oldCalls, newCalls int
		var stale, fresh <-chan bool
		var oldRoot, intermediateRoot ui.ID
		p.idle = []func(){func() {
			oldRoot = probe.snapshot.Root()
			Expect(probe.snapshot.Children(oldRoot)).To(Equal([]ui.ID{local}))
			stale = p.request(probe.dispatch, local, semantics.ActionActivate)
			Expect(handle.Post(func() error {
				w := handle.core.Load()
				Expect(w.replaceAccessibilityTestRoot(&testElement{id: "empty"})).To(Succeed())
				intermediateRoot = probe.snapshot.Root()
				Expect(intermediateRoot).NotTo(Equal(oldRoot))
				Expect(probe.snapshot.Children(intermediateRoot)).To(BeEmpty())
				return nil
			})).To(Succeed())
			Expect(handle.Post(func() error {
				Expect(handle.core.Load().replaceAccessibilityTestRoot(button(&newCalls))).To(Succeed())
				root := probe.snapshot.Root()
				Expect(root).NotTo(Equal(intermediateRoot))
				Expect(probe.node(root).Bounds).To(BeZero())
				Expect(probe.snapshot.Children(root)).To(BeEmpty())
				return nil
			})).To(Succeed())
		}, func() {
			Eventually(stale).Should(Receive(BeFalse()))
			Expect(oldCalls).To(BeZero())
			Expect(newCalls).To(BeZero())
			Expect(probe.dispatch(ctx, local, semantics.ActionActivate)).To(BeFalse())
			root := probe.snapshot.Root()
			children := probe.snapshot.Children(root)
			Expect(children).To(HaveLen(1))
			Expect(children[0]).NotTo(Equal(local))
			Expect(probe.node(children[0]).Parent).To(Equal(root))
			fresh = p.request(probe.dispatch, children[0], semantics.ActionActivate)
		}, func() {
			Eventually(fresh).Should(Receive(BeTrue()))
			Expect(newCalls).To(Equal(1))
			p.quit()
		}}
		Expect(runWindow(p, ui.Color{A: 255}, probe.options(), func(h *Handle) (ui.Element, error) {
			handle = h
			return button(&oldCalls), nil
		})).To(Succeed())
	})

	It("retires only the replaced application tree and refuses producers holding its old publication", func(spec SpecContext) {
		ctx, cancel := context.WithTimeout(spec, 5*time.Second)
		defer cancel()
		probe := &applicationAccessibilityProbe{
			closeStarted: make(chan struct{}), closeRelease: make(chan struct{}), closeDone: make(chan struct{}),
		}
		DeferCleanup(func() { close(probe.closeRelease) })
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		d.app.accessibility.open = probe.open
		var first, sibling *Handle
		var oldCalls, newCalls, siblingCalls int
		var pending <-chan bool
		var oldRoot, oldID, siblingRoot, siblingID ui.ID
		steps := 0
		f.source.idle = func() (applicationEvent, error) {
			steps++
			switch steps {
			case 1:
				roots := probe.snapshot.Roots()
				Expect(roots).To(HaveLen(2))
				oldRoot, siblingRoot = roots[0], roots[1]
				oldID, siblingID = probe.snapshot.Children(oldRoot)[0], probe.snapshot.Children(siblingRoot)[0]
				result := make(chan bool, 1)
				pending = result
				go func() { result <- probe.dispatch(ctx, oldID, semantics.ActionActivate) }()
				entry := d.app.windows[first]
				Eventually(entry.core.a11y.handoff.CapturePending).ShouldNot(BeZero())
				// Simulate a producer paused between the application's lookup
				// and calling the handoff with its old local publication ID.
				previous := d.app.accessibility.current.Load()
				scope, published, ok := semantics.SplitScopedID(oldID)
				Expect(ok).To(BeTrue())
				Expect(first.Post(func() error {
					Expect(entry.core.replaceAccessibilityTestRoot(button(&newCalls))).To(Succeed())
					roots := probe.snapshot.Roots()
					Expect(roots).To(HaveLen(2))
					Expect(roots[0]).NotTo(Equal(oldRoot))
					Expect(roots[1]).To(Equal(siblingRoot))
					Expect(probe.snapshot.Children(roots[0])).To(BeEmpty())
					Expect(previous.handoffs[scope].Request(ctx, published, semantics.ActionActivate)).To(BeFalse())
					return nil
				})).To(Succeed())
			case 2:
				Eventually(pending).Should(Receive(BeFalse()))
				Expect(probe.dispatch(ctx, oldID, semantics.ActionActivate)).To(BeFalse())
				Expect(oldCalls).To(BeZero())
				Expect(newCalls).To(BeZero())
				roots := probe.snapshot.Roots()
				Expect(probe.snapshot.Children(siblingRoot)).To(Equal([]ui.ID{siblingID}))
				children := probe.snapshot.Children(roots[0])
				Expect(children).To(HaveLen(1))
				Expect(children[0]).NotTo(Equal(oldID))
				result := make(chan bool, 1)
				pending = result
				go func() { result <- probe.dispatch(ctx, children[0], semantics.ActionActivate) }()
				Eventually(first.core.Load().a11y.handoff.CapturePending).ShouldNot(BeZero())
			case 3:
				Eventually(pending).Should(Receive(BeTrue()))
				Expect(newCalls).To(Equal(1))
				result := make(chan bool, 1)
				pending = result
				go func() { result <- probe.dispatch(ctx, siblingID, semantics.ActionActivate) }()
				Eventually(sibling.core.Load().a11y.handoff.CapturePending).ShouldNot(BeZero())
			case 4:
				Eventually(pending).Should(Receive(BeTrue()))
				Expect(siblingCalls).To(Equal(1))
				return applicationEvent{quit: true}, nil
			default:
				Fail("unexpected dispatcher step")
			}
			wake, ok := f.source.poll()
			Expect(ok).To(BeTrue())
			return wake, nil
		}
		Expect(d.run(func() error {
			var err error
			first, err = d.app.newWindow(applicationWindowOptions{accessibilityName: "App"}, func(*Handle) (ui.Element, error) {
				return button(&oldCalls), nil
			})
			Expect(err).NotTo(HaveOccurred())
			sibling, err = d.app.newWindow(applicationWindowOptions{accessibilityName: "App"}, func(*Handle) (ui.Element, error) {
				return button(&siblingCalls), nil
			})
			return err
		})).To(Succeed())
	})
})
