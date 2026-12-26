package window

import (
	"context"
	"errors"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type accessibilityPlatform struct {
	fakePlatform
	requestWake chan struct{}
	beforeDraw  func()
}

func (p *accessibilityPlatform) Wake() error {
	err := p.fakePlatform.Wake()
	if p.requestWake != nil {
		wake := p.requestWake
		p.requestWake = nil
		close(wake)
	}
	return err
}

func (p *accessibilityPlatform) WaitEvent() (sdl3.EventResult, error) {
	if event, ok := p.PollEventResult(); ok {
		return event, nil
	}
	return p.fakePlatform.WaitEvent()
}

func (p *accessibilityPlatform) DrawFrame(color ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	if p.beforeDraw != nil {
		p.beforeDraw()
	}
	return p.fakePlatform.DrawFrame(color, commands, capture)
}

func (p *accessibilityPlatform) request(dispatch accessibilityDispatch, id ui.ID, action semantics.Action) <-chan bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	DeferCleanup(cancel)
	return p.requestWithContext(ctx, dispatch, id, action)
}

func (p *accessibilityPlatform) requestWithContext(ctx context.Context, dispatch accessibilityDispatch, id ui.ID, action semantics.Action) <-chan bool {
	wake := make(chan struct{})
	p.requestWake = wake
	result := make(chan bool, 1)
	go func() { result <- dispatch(ctx, id, action) }()
	// Do not touch the fake event queue until the producer has finished
	// writing to it. The application still handles the wake on this thread.
	Eventually(wake).Should(BeClosed())
	return result
}

type accessibilityProbe struct {
	fakeAccessibilityTransport
	dispatch accessibilityDispatch
	onClose  func() error
}

func (p *accessibilityProbe) open(name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
	Expect(name).To(Equal("Test application"))
	p.dispatch = dispatch
	return p, nil
}

func (p *accessibilityProbe) options() accessibilityOptions {
	return accessibilityOptions{name: "Test application", title: "Test window", open: p.open}
}

func (p *accessibilityProbe) Close() error {
	if p.onClose != nil {
		return p.onClose()
	}
	return nil
}

func (p *accessibilityProbe) node(id ui.ID) semantics.Node {
	node, found := p.snapshot.Node(id)
	Expect(found).To(BeTrue(), "missing node %q", id)
	return node
}

var _ = Describe("Window accessibility runtime", func() {
	var p *accessibilityPlatform
	var probe *accessibilityProbe
	var style widget.Style
	var background ui.Color

	BeforeEach(func() {
		p = &accessibilityPlatform{fakePlatform: fakePlatform{size: ui.Size{Width: 250, Height: 250}, focus: true, shapeErr: ui.ErrTextShapeUnsupported}}
		probe = &accessibilityProbe{}
		style = widget.DefaultStyle()
		background = ui.Color{A: 255}
	})

	It("publishes only named visible labels and refuses focus and activation", func() {
		label := widget.NewLabel("result", "private visible result", style)
		label.SetAccessibleName("Result: 42")
		unnamed := widget.NewLabel("decoration", "private decoration", style)
		tab := widget.NewTabState()
		tabs := widget.NewTabs("tabs", []widget.TabItem{
			{ID: "result-panel", Label: "Result", Content: label},
			{ID: "other-panel", Label: "Other", Content: unnamed},
		}, tab, style, nil)
		var handle *Handle
		var result <-chan bool
		var first semantics.Snapshot
		p.idle = []func(){func() {
			first = probe.snapshot
			Expect(first.Children(first.Root())).To(Equal([]ui.ID{label.ID()}))
			Expect(probe.node(label.ID())).To(Equal(semantics.Node{
				ID: label.ID(), Parent: first.Root(), Role: semantics.RoleLabel, Label: "Result: 42",
				Bounds: probe.node(label.ID()).Bounds,
			}))
			Expect(probe.node(label.ID()).Bounds.Width).To(BeNumerically(">", 0))
			result = p.request(probe.dispatch, label.ID(), semantics.ActionFocus)
		}, func() {
			Eventually(result).Should(Receive(BeFalse()))
			Expect(probe.snapshot.Focused()).To(BeEmpty())
			result = p.request(probe.dispatch, label.ID(), semantics.ActionActivate)
		}, func() {
			Eventually(result).Should(Receive(BeFalse()))
			Expect(handle.Post(func() error {
				label.SetText("changed private visible result")
				label.SetAccessibleName("Result: 43")
				return nil
			})).To(Succeed())
		}, func() {
			Expect(probe.node(label.ID()).Label).To(Equal("Result: 43"))
			previous, _ := first.Node(label.ID())
			Expect(previous.Label).To(Equal("Result: 42"))
			Expect(handle.Post(func() error {
				tab.Select("other-panel")
				return nil
			})).To(Succeed())
		}, func() {
			Expect(probe.snapshot.Children(probe.snapshot.Root())).To(BeEmpty())
			Expect(handle.Post(func() error {
				tab.Select("result-panel")
				label.SetAccessibleName("")
				return nil
			})).To(Succeed())
		}, func() {
			Expect(probe.snapshot.Children(probe.snapshot.Root())).To(BeEmpty())
			p.quit()
		}}
		Expect(runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
			handle = h
			return tabs, nil
		})).To(Succeed())
	})

	It("opens only after attaching the tree and publishes real router changes before the repaint", func() {
		calls := 0
		button := widget.NewButton("button", "Save", style, func() { calls++ })
		check := widget.NewCheckbox("check", "Enable", widget.NewCheckboxState(), style, nil)
		toggle := widget.NewSwitch("switch", "Show", widget.NewSwitchState(), style, nil)
		password := widget.NewPasswordBox("password", widget.NewTextState(), style, nil)
		root := ui.NewColumn("root", button, check, toggle, password)
		var handle *Handle
		options := probe.options()
		options.open = func(name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
			Expect(handle.core.Load().root).To(BeIdenticalTo(root))
			Expect(handle.core.Load().targetEligible(button.ID())).To(BeTrue())
			return probe.open(name, dispatch)
		}
		steps := []struct {
			id     ui.ID
			action semantics.Action
			check  func()
		}{
			{password.ID(), semantics.ActionFocus, func() {
				Expect(probe.snapshot.Focused()).To(Equal(password.ID()))
				Expect(p.intent).To(Equal(ui.TextInputIntent{Owner: password.ID(), Mode: ui.TextInputPassword}))
			}},
			{button.ID(), semantics.ActionActivate, func() { Expect(calls).To(Equal(1)) }},
			{check.ID(), semantics.ActionActivate, func() { Expect(probe.node(check.ID()).Checked).To(BeTrue()) }},
			{toggle.ID(), semantics.ActionActivate, func() { Expect(probe.node(toggle.ID()).Checked).To(BeTrue()) }},
		}
		for _, step := range steps {
			p.idle = append(p.idle, func() {
				Expect(probe.node(step.id).Bounds.Width).To(BeNumerically(">", 0))
				result := p.request(probe.dispatch, step.id, step.action)
				p.beforeDraw = func() {
					p.beforeDraw = nil
					Eventually(result).Should(Receive(BeTrue()))
					step.check()
					Expect(probe.snapshot.Focused()).To(Equal(password.ID()), "targeted activation must not move focus")
				}
			})
		}
		p.idle = append(p.idle, p.quit)
		Expect(runWindow(p, background, options, func(h *Handle) (ui.Element, error) {
			handle = h
			return root, nil
		})).To(Succeed())
		Expect(p.frames).To(Equal(5))
	})

	DescribeTable("rejects permissions or geometry that changed before dispatch",
		func(change string) {
			button := widget.NewButton("button", "Act", style, func() { Fail("stale action reached the button") })
			state := widget.NewTabState()
			tabs := widget.NewTabs("tabs", []widget.TabItem{
				{ID: "a", Label: "A", Content: button},
				{ID: "b", Label: "B", Content: &testElement{id: "other"}},
			}, state, style, nil)
			var handle *Handle
			var result <-chan bool
			p.idle = []func(){func() {
				Expect(probe.node(button.ID()).Allows(semantics.ActionActivate)).To(BeTrue())
				switch change {
				case "hidden by callback":
					Expect(handle.Post(func() error { state.Select("b"); return nil })).To(Succeed())
				case "disabled parent":
					Expect(handle.Post(func() error { return handle.core.Load().router.SetDisabled(tabs.ID(), true) })).To(Succeed())
				case "hidden drawable":
					p.size = ui.Size{}
				case "resized drawable":
					p.size.Width++ // SDL may not have delivered a resize notification yet.
				case "scale change":
					p.events = append(p.events, sdl3.EventResult{GeometryChanged: true})
				}
				result = p.request(probe.dispatch, button.ID(), semantics.ActionActivate)
			}, func() {
				Eventually(result).Should(Receive(BeFalse()))
				p.quit()
			}}
			Expect(runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
				handle = h
				return tabs, nil
			})).To(Succeed())
		},
		Entry("tab visibility changed in the mailbox before the action", "hidden by callback"),
		Entry("an ancestor was disabled in the mailbox before the action", "disabled parent"),
		Entry("the drawable is no longer visible", "hidden drawable"),
		Entry("the size changed before its native event", "resized drawable"),
		Entry("geometry changed at the same logical size", "scale change"),
	)

	DescribeTable("leaves a request queued during a mailbox callback for the next wake", func(replace bool) {
		calls := 0
		button := widget.NewButton("button", "Act", style, func() { calls++ })
		var handle *Handle
		var original, result <-chan bool
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		p.idle = []func(){func() {
			Expect(probe.node(button.ID()).Allows(semantics.ActionActivate)).To(BeTrue())
			Expect(handle.Post(func() error {
				if replace {
					cancel()
					Eventually(original).Should(Receive(BeFalse()))
				}
				Expect(handle.Post(func() error {
					Expect(calls).To(BeZero(), "activation overtook the callback that withdraws permission")
					button.SetStateMetadata(ui.StateMetadata{Disabled: true})
					return nil
				})).To(Succeed())
				result = p.request(probe.dispatch, button.ID(), semantics.ActionActivate)
				return nil
			})).To(Succeed())
			if replace {
				original = p.requestWithContext(ctx, probe.dispatch, button.ID(), semantics.ActionActivate)
			}
		}, func() {
			Eventually(result).Should(Receive(BeFalse()))
			Expect(calls).To(BeZero())
			p.quit()
		}}
		Expect(runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
			handle = h
			return button, nil
		})).To(Succeed())
	},
		Entry("when the wake started without an action", false),
		Entry("when the action at wake entry was canceled and replaced", true),
	)

	DescribeTable("does not activate a button clipped by a post at the same viewport size", func(relayout bool) {
		calls := 0
		button := widget.NewButton("button", "Act", style, func() { calls++ })
		var clipX float32
		root := &inputParent{testElement: &testElement{id: "clip"}, children: []ui.Element{button}}
		root.layout = button.Layout
		root.paint = func(ctx *ui.PaintContext) {
			view := ctx.Child(ui.Point{})
			view.SetClip(ui.Rect{X: clipX, Width: p.size.Width, Height: p.size.Height})
			button.Paint(view)
			ctx.Append(view.Commands())
		}
		var handle *Handle
		var result <-chan bool
		p.idle = []func(){func() {
			Expect(probe.node(button.ID()).Allows(semantics.ActionActivate)).To(BeTrue())
			w := handle.core.Load()
			Expect(handle.Post(func() error { clipX = p.size.Width; return nil })).To(Succeed())
			if relayout {
				// Consume the post's wake, then do a same-batch hit layout
				// without dispatching the out-of-viewport wheel event.
				wake, ok := p.PollEventResult()
				Expect(ok && wake.Wake).To(BeTrue())
				Expect(w.routeNative(wake)).To(Succeed())
				Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{
					Type: ui.EventMouseWheel, Pointer: ui.Point{X: p.size.Width},
				}})).To(Succeed())
				Expect(w.layoutDirty).To(BeFalse())
				Expect(p.frames).To(Equal(1), "hit layout did not present a frame")
			}
			Expect(w.targetEligible(button.ID())).To(BeTrue(), "clipping does not change input eligibility")
			result = p.request(probe.dispatch, button.ID(), semantics.ActionActivate)
		}, func() {
			Expect(calls).To(BeZero(), "activation used geometry from before the post")
			Eventually(result).Should(Receive(BeFalse()))
			Expect(probe.snapshot.Children(probe.snapshot.Root())).To(BeEmpty())
			p.quit()
		}}
		Expect(runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
			handle = h
			return root, nil
		})).To(Succeed())
	},
		Entry("while layout is dirty", false),
		Entry("after a hit-test relayout but before a fresh presentation", true),
	)

	DescribeTable("handles a sequential activation that arrives before the previous action is repainted", func(retryWakeErr error) {
		state := widget.NewCheckboxState()
		check := widget.NewCheckbox("check", "Enable", state, style, nil)
		var handle *Handle
		var second <-chan bool
		p.idle = []func(){func() {
			first := p.request(probe.dispatch, check.ID(), semantics.ActionActivate)
			wake, ok := p.PollEventResult()
			Expect(ok && wake.Wake).To(BeTrue())
			Expect(handle.core.Load().routeNative(wake)).To(Succeed())
			Eventually(first).Should(Receive(BeTrue()))
			Expect(p.frames).To(Equal(1))
			Expect(probe.node(check.ID()).Checked).To(BeTrue(), "live state must be published before the first reply")
			second = p.request(probe.dispatch, check.ID(), semantics.ActionActivate)
			p.beforeDraw = func() {
				if p.frames == 1 {
					Expect(state.Checked()).To(BeTrue(), "the second action must wait for presentation")
					p.wakeErr = retryWakeErr
				} else {
					p.beforeDraw = nil
					Eventually(second).Should(Receive(BeTrue()))
					Expect(probe.node(check.ID()).Checked).To(BeFalse(), "the second reply must also follow live publication")
				}
			}
		}, func() {
			if retryWakeErr != nil {
				Eventually(second).Should(Receive(BeFalse()))
				Expect(probe.node(check.ID()).Checked).To(BeTrue())
			}
			p.quit()
		}}
		Expect(runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
			handle = h
			return check, nil
		})).To(Succeed())
		if retryWakeErr != nil {
			Expect(p.frames).To(Equal(2))
		} else {
			Expect(p.frames).To(Equal(3))
		}
	},
		Entry("by resuming after fresh presentation", nil),
		Entry("by refusing only the deferred action if its new wake fails", errors.New("test wake failure")),
	)

	It("withdraws previously presented bounds on a skipped frame", func() {
		button := widget.NewButton("button", "Act", style, func() { Fail("stale action reached the button") })
		var handle *Handle
		p.idle = []func(){func() {
			Expect(probe.node(button.ID()).Allows(semantics.ActionActivate)).To(BeTrue())
			w := handle.core.Load()
			p.skips = 2
			Expect(w.draw(p.size)).To(BeFalse())
			Expect(probe.snapshot.Children(probe.snapshot.Root())).To(BeEmpty())
			result := p.request(probe.dispatch, button.ID(), semantics.ActionActivate)
			Expect(w.routeNative(sdl3.EventResult{Wake: true})).To(Succeed())
			Eventually(result).Should(Receive(BeFalse()))
			p.quit()
		}}
		Expect(runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
			handle = h
			return button, nil
		})).To(Succeed())
	})

	DescribeTable("closes the handoff before the transport and router on shutdown",
		func(exit string) {
			callbackErr := errors.New("test callback error")
			closeErr := errors.New("test transport close error")
			button := widget.NewButton("button", "Act", style, func() { Fail("action ran after close or error") })
			var handle *Handle
			var result <-chan bool
			closed := false
			probe.onClose = func() error {
				closed = true
				if result != nil {
					Eventually(result).Should(Receive(BeFalse()))
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				Expect(probe.dispatch(ctx, button.ID(), semantics.ActionActivate)).To(BeFalse())
				Expect(ctx.Err()).NotTo(HaveOccurred(), "the closed handoff refuses immediately")
				Expect(handle.core.Load().router.Focused()).To(Equal(button.ID()), "the router is still live during transport cleanup")
				return closeErr
			}
			p.idle = []func(){func() {
				Expect(handle.core.Load().router.Focus(button.ID())).To(Succeed())
				Expect(handle.Post(func() error {
					switch exit {
					case "close":
						return handle.Close()
					case "panic":
						panic(callbackErr)
					default:
						return callbackErr
					}
				})).To(Succeed())
				result = p.request(probe.dispatch, button.ID(), semantics.ActionActivate)
			}}
			run := func() error {
				return runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
					handle = h
					return button, nil
				})
			}
			if exit == "panic" {
				Expect(func() { _ = run() }).To(PanicWith(callbackErr))
			} else {
				err := run()
				Expect(err).To(MatchError(closeErr))
				if exit == "error" {
					Expect(err).To(MatchError(callbackErr))
				}
			}
			Expect(closed).To(BeTrue())
			Expect(handle.core.Load()).To(BeNil())
			Expect(button.StateMetadata().Focus).To(BeFalse())
		},
		Entry("close cancels the queued action", "close"),
		Entry("callback failure cancels the queued action", "error"),
		Entry("callback panic cancels the queued action", "panic"),
	)

	It("releases a waiter when its activation handler panics", func() {
		const failure = "activation panic"
		button := widget.NewButton("button", "Act", style, func() { panic(failure) })
		var result <-chan bool
		probe.onClose = func() error {
			Eventually(result).Should(Receive(BeFalse()))
			return nil
		}
		p.idle = []func(){func() { result = p.request(probe.dispatch, button.ID(), semantics.ActionActivate) }}
		Expect(func() {
			_ = runWindow(p, background, probe.options(), func(*Handle) (ui.Element, error) {
				return button, nil
			})
		}).To(PanicWith(failure))
	})

	It("does not activate a formerly actionable leaf that withdrew permission in a posted callback", func() {
		leaf := &snapshotLeaf{testElement: &testElement{id: "custom"}, metadata: ui.Accessibility{Role: ui.RoleButton, Activatable: true}}
		leaf.event = func(*ui.EventContext, ui.Event) bool { Fail("activation is no longer permitted"); return false }
		leaf.paint = func(ctx *ui.PaintContext) {
			ctx.ReportAccessibilityBounds(leaf.ID(), ui.Rect{Width: 10, Height: 10})
		}
		var handle *Handle
		var result <-chan bool
		p.idle = []func(){func() {
			Expect(probe.node(leaf.ID()).Allows(semantics.ActionActivate)).To(BeTrue())
			Expect(handle.Post(func() error { leaf.metadata.Activatable = false; return nil })).To(Succeed())
			result = p.request(probe.dispatch, leaf.ID(), semantics.ActionActivate)
		}, func() {
			Eventually(result).Should(Receive(BeFalse()))
			Expect(probe.node(leaf.ID()).Actions).To(BeZero())
			p.quit()
		}}
		Expect(runWindow(p, background, probe.options(), func(h *Handle) (ui.Element, error) {
			handle = h
			return leaf, nil
		})).To(Succeed())
	})

	It("returns a publication error after activation instead of acknowledging success", func() {
		var button *widget.Button
		button = widget.NewButton("button", "Act", style, func() { button.SetAccessibleName("invalid\x00name") })
		var result <-chan bool
		p.idle = []func(){func() { result = p.request(probe.dispatch, button.ID(), semantics.ActionActivate) }}
		Expect(runWindow(p, background, probe.options(), func(*Handle) (ui.Element, error) {
			return button, nil
		})).To(MatchError(ContainSubstring("invalid label")))
		Eventually(result).Should(Receive(BeFalse()))
		Expect(probe.snapshot.Root()).To(BeEmpty())
	})

	It("does not open a transport or read providers without opt-in or after build failure", func() {
		leaf := &snapshotLeaf{testElement: &testElement{id: "leaf"}, metadata: ui.Accessibility{Role: ui.RoleButton}}
		leaf.paint = func(ctx *ui.PaintContext) {
			ctx.ReportAccessibilityBounds(leaf.ID(), ui.Rect{Width: 10, Height: 10})
			_, collected := ctx.AccessibilityBounds(leaf.ID())
			Expect(collected).To(BeFalse())
		}
		options := probe.options()
		options.name = ""
		p.idle = []func(){p.quit}
		Expect(runWindow(p, background, options, func(*Handle) (ui.Element, error) { return leaf, nil })).To(Succeed())
		Expect(probe.dispatch).To(BeNil())
		Expect(leaf.reads).To(BeZero())

		buildErr := errors.New("build failed")
		Expect(runWindow(p, background, probe.options(), func(*Handle) (ui.Element, error) {
			return nil, buildErr
		})).To(MatchError(buildErr))
		Expect(probe.dispatch).To(BeNil())
	})
})
