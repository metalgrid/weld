package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	semanticRootID     ui.ID = "semantic-fixture"
	semanticButtonID   ui.ID = "semantic-apply"
	semanticDisabledID ui.ID = "semantic-disabled"
	semanticPasswordID ui.ID = "semantic-password"
	semanticSecret           = "weld-action-private-7fd591b2"
)

// semanticFixturePlatform lets the driver start only when the real loop first
// reaches an idle native wait, after the initial frame has been presented.
type semanticFixturePlatform struct {
	*sdl3.Platform
	ready chan struct{}
}

func (p *semanticFixturePlatform) WaitEvent() (sdl3.EventResult, error) {
	if p.ready != nil {
		close(p.ready)
		p.ready = nil
	}
	return p.Platform.WaitEvent()
}

type semanticFixture struct {
	demo         demo
	password     *widget.TextState
	activations  int
	offUIThread  bool
	viewport     ui.Size
	bounds       [3]ui.Rect
	focusedPaint chan struct{}
	paintedFocus bool
	paintedMask  bool
	paintLeaked  bool
	elements     [3]interface {
		ui.Element
		ui.StateMetadataProvider
	}
	published       atomic.Pointer[semantics.Snapshot]
	publishSnapshot func(semantics.Snapshot)
}

func newSemanticFixture() *semanticFixture {
	f := &semanticFixture{password: widget.NewTextState(), focusedPaint: make(chan struct{})}
	f.password.SetText(semanticSecret)
	activate := func() {
		f.activations++
		f.offUIThread = f.offUIThread || !sdl.IsMainThread()
	}
	style := widget.DefaultStyle()
	f.elements[0] = widget.NewButton(semanticButtonID, "Apply", style, activate)
	f.elements[1] = widget.NewButton(semanticDisabledID, "Unavailable", style, activate)
	f.elements[2] = widget.NewPasswordBox(semanticPasswordID, f.password, style, nil)
	f.demo.content = f
	f.demo.themeState = widget.NewThemeState()
	return f
}

func (f *semanticFixture) ID() ui.ID { return semanticRootID }

func (f *semanticFixture) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	f.viewport = c.Max
	for i, element := range f.elements {
		size := ui.Size{Width: 180, Height: 32}
		size, err := element.Layout(ctx, ui.Constraints{Min: size, Max: size})
		if err != nil {
			return ui.Size{}, err
		}
		f.bounds[i] = ui.Rect{X: 8, Y: 8 + 40*float32(i), Width: size.Width, Height: size.Height}
	}
	return f.viewport, f.publish()
}

func (f *semanticFixture) Paint(ctx *ui.PaintContext) {
	passwordFocused := f.demo.router.Focused() == semanticPasswordID
	mask := strings.Repeat("•", len(semanticSecret))
	for i, element := range f.elements {
		bounds := f.bounds[i]
		child := ctx.Child(ui.Point{X: bounds.X, Y: bounds.Y})
		child.SetClip(ui.Rect{Width: bounds.Width, Height: bounds.Height})
		element.Paint(child)
		for _, command := range child.Commands() {
			f.paintLeaked = f.paintLeaked || strings.Contains(command.Text, semanticSecret)
			if passwordFocused && element.ID() == semanticPasswordID && command.Type == ui.PaintText && command.Text == mask {
				f.paintedMask = true
			}
		}
		ctx.Append(child.Commands())
	}
	if !f.paintedFocus && passwordFocused {
		f.paintedFocus = true
		close(f.focusedPaint)
	}
}

func (f *semanticFixture) HandleEvent(*ui.EventContext, ui.Event) bool { return false }

func (f *semanticFixture) snapshot() (semantics.Snapshot, error) {
	nodes := []semantics.Node{{ID: f.ID(), Role: semantics.RoleGroup, Label: "Action fixture",
		Bounds: ui.Rect{Width: f.viewport.Width, Height: f.viewport.Height}}}
	labels := [...]string{"Apply changes", "Unavailable action", "Account password"}
	for i, element := range f.elements {
		node := semantics.Node{ID: element.ID(), Parent: f.ID(), Role: semantics.RoleButton,
			Label: labels[i], Bounds: f.bounds[i], Disabled: element.StateMetadata().Disabled,
			Focused: f.demo.router.Focused() == element.ID()}
		if !node.Disabled {
			node.Actions = semantics.ActionFocus | semantics.ActionActivate
		}
		if element.ID() == semanticPasswordID {
			node.Role = semantics.RolePasswordField
			node.Actions &= semantics.ActionFocus
		}
		nodes = append(nodes, node)
	}
	return semantics.NewSnapshot(nodes)
}

func (f *semanticFixture) publish() error {
	snapshot, err := f.snapshot()
	if err == nil {
		f.published.Store(&snapshot)
		if f.publishSnapshot != nil {
			f.publishSnapshot(snapshot)
		}
	}
	return err
}

func (f *semanticFixture) dispatch(id ui.ID, action semantics.Action) bool {
	switch action {
	case semantics.ActionFocus:
		return f.demo.router.Focus(id) == nil
	case semantics.ActionActivate:
		handled, err := f.demo.router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter", Target: id})
		return err == nil && handled
	default:
		return false
	}
}

func pushSemanticFixtureQuit() bool {
	var quit sdl.Event
	(*sdl.QuitEvent)(unsafe.Pointer(&quit)).Type = sdl.EventQuit
	return sdl.PushEvent(&quit)
}

// run gives an off-thread driver only the callback and immutable snapshot
// reader. SDL initialization, action handling, rendering, and teardown stay on
// the caller's locked OS thread. The watchdog posts the same native quit used
// for normal shutdown if the driver fails to finish before the deadline.
func (f *semanticFixture) run(ctx context.Context, drive func(context.Context, func(context.Context, ui.ID, semantics.Action) bool, func() semantics.Snapshot) error) (runErr error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	platform, err := sdl3.NewPlatform("semantic actions", 240, 160)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, platform.Close()) }()
	ready := make(chan struct{})
	f.demo.platform = &semanticFixturePlatform{Platform: platform, ready: ready}
	for _, element := range f.elements {
		if err := f.demo.router.Register(element); err != nil {
			return err
		}
	}
	if err := f.demo.router.SetDisabled(semanticDisabledID, true); err != nil {
		return err
	}
	handoff := semantics.NewActionHandoff(platform.Wake)
	defer handoff.Close()
	ctx, cancel := context.WithTimeout(ctx, frameTimeout)
	defer cancel()
	f.demo.onWake = func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var publishErr error
		err := handoff.Drain(f.snapshot, func(id ui.ID, action semantics.Action) bool {
			if !f.dispatch(id, action) {
				return false
			}
			// Publish the live focus change before Drain acknowledges the request.
			publishErr = f.publish()
			return publishErr == nil
		})
		return errors.Join(err, publishErr)
	}

	stopped := make(chan error, 1)
	context.AfterFunc(ctx, func() {
		if pushSemanticFixtureQuit() {
			stopped <- nil
		} else {
			stopped <- errors.Join(errors.New("semantic fixture: could not queue SDL quit"), platform.Wake())
		}
	})
	result := make(chan error, 1)
	var driver sync.WaitGroup
	driver.Go(func() {
		defer cancel()
		select {
		case <-ready:
			result <- drive(ctx, handoff.Request, func() semantics.Snapshot {
				if snapshot := f.published.Load(); snapshot != nil {
					return *snapshot
				}
				return semantics.Snapshot{}
			})
		case <-ctx.Done():
			result <- ctx.Err()
		}
	})

	loopErr := f.demo.runEventLoop()
	var driverErr, stopErr error
	select {
	case driverErr = <-result:
	default:
		stopErr = ctx.Err()
		if stopErr == nil {
			stopErr = errors.New("semantic fixture: SDL loop exited before the driver finished")
		}
		cancel()
		handoff.Close()
		driverErr = <-result
	}
	// Both the driver and the watchdog may use SDL until they stop.
	driver.Wait()
	return errors.Join(loopErr, stopErr, driverErr, <-stopped)
}

var _ = Describe("Demo semantic action handoff", func() {
	It("cancels and joins the driver when SDL quits early", func(ctx SpecContext) {
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		joined := errors.New("driver observed cancellation and returned")
		err := newSemanticFixture().run(ctx, func(ctx context.Context, _ func(context.Context, ui.ID, semantics.Action) bool, _ func() semantics.Snapshot) error {
			if !pushSemanticFixtureQuit() {
				return errors.New("could not post early quit")
			}
			<-ctx.Done()
			return joined
		})
		Expect(err).To(MatchError(ContainSubstring("SDL loop exited before the driver finished")))
		Expect(errors.Is(err, joined)).To(BeTrue())
	})

	It("activates a real button and focuses a password editor from SDL wake events", func(ctx SpecContext) {
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		fixture := newSemanticFixture()
		err := fixture.run(ctx, func(ctx context.Context, request func(context.Context, ui.ID, semantics.Action) bool, read func() semantics.Snapshot) error {
			initial := read()
			password, ok := initial.Node(semanticPasswordID)
			if !ok || password.Role != semantics.RolePasswordField || password.Label != "Account password" ||
				password.Bounds != (ui.Rect{X: 8, Y: 88, Width: 180, Height: 32}) || password.Focused {
				return errors.New("semantic fixture: incorrect initial password description")
			}
			disabled, ok := initial.Node(semanticDisabledID)
			if !ok || !disabled.Disabled || disabled.Actions != 0 {
				return errors.New("semantic fixture: disabled state was not reflected in the snapshot")
			}
			if request(ctx, semanticDisabledID, semantics.ActionActivate) || request(ctx, semanticPasswordID, semantics.ActionActivate) ||
				request(ctx, "missing", semantics.ActionFocus) {
				return errors.New("semantic fixture: invalid action was handled")
			}
			if !request(ctx, semanticButtonID, semantics.ActionActivate) || !request(ctx, semanticPasswordID, semantics.ActionFocus) {
				return errors.New("semantic fixture: enabled action was refused")
			}
			focused := read()
			if focused.Focused() != semanticPasswordID || initial.Focused() != "" {
				return errors.New("semantic fixture: router focus was not published as a new snapshot")
			}
			if strings.Contains(fmt.Sprint(initial.Nodes(), focused.Nodes()), semanticSecret) {
				return errors.New("semantic fixture: private value reached a snapshot")
			}
			select {
			case <-fixture.focusedPaint:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		Expect(err != nil && strings.Contains(err.Error(), semanticSecret)).To(BeFalse(), "private value reached an error")
		Expect(err).NotTo(HaveOccurred())
		Expect(fixture.activations).To(Equal(1))
		Expect(fixture.offUIThread).To(BeFalse(), "button activated off the SDL UI thread")
		Expect(fixture.demo.router.TextInput()).To(Equal(ui.TextInputIntent{Owner: semanticPasswordID, Mode: ui.TextInputPassword}))
		Expect(fixture.password.Text() == semanticSecret).To(BeTrue(), "password value changed")
		Expect(fixture.paintedMask).To(BeTrue(), "password masking did not reach paint commands")
		Expect(fixture.paintLeaked).To(BeFalse(), "private value reached paint commands")
	})
})
