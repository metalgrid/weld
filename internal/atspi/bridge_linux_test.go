package atspi

import (
	"context"
	"fmt"
	"math"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestATSPi(t *testing.T) {
	RegisterFailHandler(ginkgo.Fail)
	ginkgo.RunSpecs(t, "AT-SPI Suite")
}

var _ = ginkgo.Describe("Snapshot bridge", func() {
	ginkgo.It("keeps canonical paths stable across reorder, and rejects aliases and removals", func(ctx ginkgo.SpecContext) {
		b := &Bridge{ctx: ctx, self: reference{":1.9", rootPath}}
		root := semantics.Node{ID: "根/1", Role: semantics.RoleGroup}
		a := semantics.Node{ID: "a/b", Parent: root.ID, Role: semantics.RoleButton}
		z := semantics.Node{ID: "a_2fb", Parent: root.ID, Role: semantics.RoleCheckbox, Disabled: true, Checked: true}
		first, err := semantics.NewSnapshot([]semantics.Node{root, a, z})
		Expect(err).NotTo(HaveOccurred())
		second, err := semantics.NewSnapshot([]semantics.Node{root, z, a})
		Expect(err).NotTo(HaveOccurred())
		b.Publish(first)
		rootView, ok := b.view(b.ref(root.ID).Path)
		Expect(ok).To(BeTrue())
		Expect(rootView.children()).To(Equal([]ui.ID{a.ID, z.ID}))
		Expect(rootView.parent()).To(Equal(b.self))
		aPath, zPath := b.ref(a.ID).Path, b.ref(z.ID).Path
		Expect(aPath.IsValid()).To(BeTrue())
		Expect(aPath).NotTo(Equal(zPath))
		b.Publish(second)
		_, ok = b.view(dbus.ObjectPath(string(nodeBase) + "/612F62"))
		Expect(ok).To(BeFalse())
		v, ok := b.view(aPath)
		Expect(ok).To(BeTrue())
		Expect(v.node).To(Equal(a))
		Expect(v.tree.Children(root.ID)).To(Equal([]ui.ID{z.ID, a.ID}))
		v, ok = b.view(zPath)
		Expect(ok).To(BeTrue())
		Expect(v.states()).To(Equal([]uint32{1<<4 | 1<<25 | 1<<30, 1 << 9}))
		b.Publish(semantics.Snapshot{})
		_, ok = b.view(aPath)
		Expect(ok).To(BeFalse())
	})

	ginkgo.It("exposes a static label without focus, action, checked, text, or value support", func(ctx ginkgo.SpecContext) {
		b := &Bridge{ctx: ctx, dispatch: func(context.Context, ui.ID, semantics.Action) bool {
			ginkgo.Fail("label request reached the window")
			return true
		}}
		b.ready.Store(true)
		result := semantics.Node{ID: "result", Parent: "group", Role: semantics.RoleLabel, Label: "Result: 42", Bounds: ui.Rect{X: 2, Y: 3, Width: 12, Height: 6}}
		snapshot, err := semantics.NewSnapshot([]semantics.Node{{ID: "group", Role: semantics.RoleGroup}, result})
		Expect(err).NotTo(HaveOccurred())
		b.Publish(snapshot)
		msg := dbus.Message{Headers: map[dbus.HeaderField]dbus.Variant{dbus.FieldPath: dbus.MakeVariant(b.ref(result.ID).Path)}}

		accessible := accessible{b}
		Expect(accessible.GetRole(msg)).To(Equal(uint32(29))) // ATSPI_ROLE_LABEL from atspi-constants.h.
		Expect(accessible.GetRoleName(msg)).To(Equal("label"))
		Expect(accessible.GetInterfaces(msg)).To(Equal([]string{accessibleInterface, componentInterface}))
		Expect(accessible.GetState(msg)).To(Equal([]uint32{1<<8 | 1<<24 | 1<<25 | 1<<30, 0}))
		name, propErr := (properties{b}).Get(msg, accessibleInterface, "Name")
		Expect(propErr).To(BeNil())
		Expect(name.Value()).To(Equal(result.Label))
		Expect((component{b}).GetExtents(msg, windowCoordinates)).To(Equal(extents{2, 3, 12, 6}))
		Expect((component{b}).GrabFocus(msg)).To(BeFalse())
		Expect((actionMethods{b}).DoAction(msg, 0)).To(BeFalse())
	})

	ginkgo.It("checks the current permission and refuses stale focus and activation", func(ctx ginkgo.SpecContext) {
		var calls []semantics.Action
		b := &Bridge{ctx: ctx, dispatch: func(_ context.Context, id ui.ID, operation semantics.Action) bool {
			if id != "button" {
				return false
			}
			calls = append(calls, operation)
			return operation == semantics.ActionFocus
		}}
		b.ready.Store(true)
		n := semantics.Node{ID: "button", Role: semantics.RoleButton, Actions: semantics.ActionFocus | semantics.ActionActivate}
		valid, err := semantics.NewSnapshot([]semantics.Node{n})
		Expect(err).NotTo(HaveOccurred())
		n.Disabled, n.Actions = true, 0
		disabled, err := semantics.NewSnapshot([]semantics.Node{n})
		Expect(err).NotTo(HaveOccurred())
		path := b.ref(n.ID).Path
		b.Publish(valid)
		previous, ok := b.view(path)
		Expect(ok).To(BeTrue())
		Expect(previous.actionCount()).To(Equal(int32(1)))
		Expect(b.forward(path, semantics.ActionFocus)).To(BeTrue())
		Expect(b.forward(path, semantics.ActionActivate)).To(BeFalse())
		b.Publish(disabled)
		Expect(b.forward(path, semantics.ActionFocus)).To(BeFalse())
		Expect(b.forward(path, semantics.ActionActivate)).To(BeFalse())
		b.Publish(semantics.Snapshot{})
		Expect(b.forward(path, semantics.ActionActivate)).To(BeFalse())
		Expect(calls).To(Equal([]semantics.Action{semantics.ActionFocus, semantics.ActionActivate}))
	})

	ginkgo.It("bounds replies and prevents an uncooperative callback from spawning more work", func(parent ginkgo.SpecContext) {
		ctx, cancel := context.WithCancel(parent)
		defer cancel()
		started, release, callbackDone := make(chan context.Context, 1), make(chan struct{}), make(chan struct{})
		b := &Bridge{ctx: ctx, dispatch: func(actionCtx context.Context, _ ui.ID, _ semantics.Action) bool {
			defer close(callbackDone)
			started <- actionCtx
			<-release
			return true
		}}
		b.ready.Store(true)
		b.Publish(proofSnapshot(true, false))
		result := make(chan bool, 1)
		path := b.ref("button").Path
		go func() { result <- b.forward(path, semantics.ActionFocus) }()
		var actionCtx context.Context
		ginkgo.DeferCleanup(func() {
			close(release)
			Eventually(callbackDone).Should(BeClosed())
		})
		Eventually(started).Should(Receive(&actionCtx))
		deadline, hasDeadline := actionCtx.Deadline()
		Expect(hasDeadline).To(BeTrue())
		Expect(deadline.IsZero()).To(BeFalse())
		Expect(b.forward(path, semantics.ActionActivate)).To(BeFalse())
		Eventually(result).Should(Receive(BeFalse()))
		Expect(actionCtx.Err()).To(MatchError(context.DeadlineExceeded))
		Expect(b.busy.Load()).To(BeTrue())
		Expect(b.forward(path, semantics.ActionActivate)).To(BeFalse())
		cancel()
		Expect(b.forward(path, semantics.ActionActivate)).To(BeFalse())
	})

	ginkgo.It("publishes whole immutable generations under concurrent reads", func() {
		b := &Bridge{}
		makeTree := func(i int) semantics.Snapshot {
			label := fmt.Sprint(i)
			snapshot, err := semantics.NewSnapshot([]semantics.Node{
				{ID: "root", Role: semantics.RoleGroup, Label: label},
				{ID: "child", Parent: "root", Role: semantics.RoleButton, Label: label},
			})
			Expect(err).NotTo(HaveOccurred())
			return snapshot
		}
		trees := []semantics.Snapshot{makeTree(1), makeTree(2)}
		b.Publish(trees[0])
		var wg sync.WaitGroup
		start := make(chan struct{})
		mismatch := make(chan struct{}, 4)
		for range 4 {
			wg.Go(func() {
				<-start
				for range 1000 {
					v, ok := b.view(b.ref("root").Path)
					child, found := v.tree.Node("child")
					if !ok || !found || child.Label != v.node.Label {
						mismatch <- struct{}{}
						return
					}
				}
			})
		}
		close(start)
		for i := range 1000 {
			b.Publish(trees[i%2])
		}
		wg.Wait()
		Expect(mismatch).To(BeEmpty())
	})

	ginkgo.It("preserves fractional and degenerate bounds and saturates oversized extents", func() {
		Expect(windowExtents(ui.Rect{X: -2.5, Y: 7.25, Width: 50, Height: 20})).To(Equal(extents{-3, 7, 51, 21}))
		Expect(windowExtents(ui.Rect{X: 2.5, Y: 7.25})).To(Equal(extents{2, 7, 0, 0}))
		Expect(windowExtents(ui.Rect{X: -math.MaxFloat32, Y: math.MaxFloat32, Width: 50, Height: math.MaxFloat32})).To(Equal(extents{math.MinInt32, math.MaxInt32, 50, math.MaxInt32}))
	})
})

func TestActionHandoffForward(t *testing.T) {
	for _, tc := range []struct {
		name     string
		started  bool
		shutdown bool
	}{
		{name: "timeout before dispatch"},
		{name: "shutdown before dispatch", shutdown: true},
		{name: "timeout after dispatch starts", started: true},
		{name: "shutdown after dispatch starts", started: true, shutdown: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Close uses a real connection object but never contacts a bus.
				local, peer := net.Pipe()
				defer peer.Close()
				conn, err := dbus.NewConn(local)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(conn.Context())
				woke := make(chan struct{}, 1)
				handoff := semantics.NewActionHandoff(func() error {
					woke <- struct{}{}
					return nil
				})
				b := &Bridge{ctx: ctx, cancel: cancel, conn: conn, transport: local, dispatch: handoff.Request, cooperative: true}
				defer b.Close()
				b.ready.Store(true)
				snapshot := proofSnapshot(true, false)
				b.Publish(snapshot)
				path := b.ref("button").Path
				result := make(chan bool, 1)
				go func() { result <- b.forward(path, semantics.ActionActivate) }()
				synctest.Wait()
				select {
				case <-woke:
				default:
					t.Fatal("forward did not queue the action")
				}

				current := func() (semantics.Snapshot, error) { return snapshot, nil }
				finish := make(chan struct{})
				release := sync.OnceFunc(func() { close(finish) })
				defer release()
				if tc.started {
					started := make(chan struct{})
					go func() {
						if err := handoff.Drain(current, func(ui.ID, semantics.Action) bool {
							close(started)
							<-finish
							return true
						}); err != nil {
							t.Error(err)
						}
					}()
					synctest.Wait()
					select {
					case <-started:
					default:
						t.Fatal("handoff did not start dispatch")
					}
				}

				if tc.shutdown {
					if err := b.Close(); err != nil {
						t.Fatal(err)
					}
				} else {
					// This advances the bubble's clock, not the wall clock.
					time.Sleep(requestTimeout + time.Millisecond)
				}
				synctest.Wait()
				if tc.started {
					select {
					case got := <-result:
						t.Fatalf("forward returned %t before dispatch finished", got)
					default:
					}
					if !b.busy.Load() || b.forward(path, semantics.ActionActivate) {
						t.Fatal("forward did not keep the slot busy during dispatch")
					}
					release()
					synctest.Wait()
				}
				select {
				case got := <-result:
					if got != tc.started {
						t.Fatalf("forward returned %t, want %t", got, tc.started)
					}
				default:
					t.Fatal("forward did not report the handoff result")
				}
				if b.busy.Load() {
					t.Fatal("forward did not release its slot")
				}
				if err := handoff.Drain(current, func(ui.ID, semantics.Action) bool {
					t.Error("no action should remain to dispatch")
					return false
				}); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestUnavailableBus(t *testing.T) {
	t.Setenv("AT_SPI_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "missing"))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	b, err := Open(t.Context(), "Offline", nil)
	if b != nil || err == nil {
		t.Fatalf("Open returned bridge %v, error %v for a missing Unix socket", b, err)
	}
}

func proofSnapshot(withButton, disabled bool) semantics.Snapshot {
	nodes := []semantics.Node{
		{ID: "group", Role: semantics.RoleGroup, Label: "Controls"},
		{ID: "password", Parent: "group", Role: semantics.RolePasswordField, Label: "Password label", Actions: semantics.ActionFocus},
		{ID: "entry", Parent: "group", Role: semantics.RoleTextField, Label: "Entry label", Actions: semantics.ActionFocus, Focused: true},
		{ID: "check", Parent: "group", Role: semantics.RoleCheckbox, Label: "Check label", Checked: true, Actions: semantics.ActionActivate},
		{ID: "switch", Parent: "group", Role: semantics.RoleSwitch, Label: "Switch label", Actions: semantics.ActionActivate},
	}
	if disabled {
		for i := range nodes {
			switch nodes[i].Role {
			case semantics.RoleCheckbox, semantics.RoleSwitch:
				nodes[i].Disabled, nodes[i].Actions = true, 0
			}
		}
	}
	if withButton {
		button := semantics.Node{ID: "button", Parent: "group", Role: semantics.RoleButton, Label: "Run label",
			Bounds: ui.Rect{X: -2.5, Y: 7.25, Width: 50, Height: 20}, Disabled: disabled}
		if !disabled {
			button.Actions = semantics.ActionFocus | semantics.ActionActivate
		}
		nodes = append(nodes, button)
	}
	snapshot, err := semantics.NewSnapshot(nodes)
	if err != nil {
		panic(err)
	}
	return snapshot
}
