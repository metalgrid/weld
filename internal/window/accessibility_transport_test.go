package window

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type fakeAccessibilityTransport struct {
	snapshot semantics.Snapshot
	closeErr error
}

func (f *fakeAccessibilityTransport) Publish(snapshot semantics.Snapshot) {
	f.snapshot = snapshot
}

func (f *fakeAccessibilityTransport) Close() error {
	return f.closeErr
}

var _ = Describe("Opening an accessibility transport", func() {
	noOpen := accessibilityTransportOpener(func(context.Context, string, accessibilityDispatch) (accessibilityTransport, error) {
		Fail("must not try to open a transport")
		return nil, nil
	})

	It("does not connect without an explicit application name", func() {
		transport, err := noOpen.open("", nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(transport).To(BeNil())
	})

	DescribeTable("refuses an invalid application name before opening",
		func(name string) {
			transport, err := noOpen.open(name, nil)
			Expect(err).To(MatchError(ContainSubstring("invalid accessibility application name")))
			Expect(transport).To(BeNil())
		},
		Entry("invalid UTF-8", "\xff"),
		Entry("embedded NUL", "a\x00b"),
		Entry("more than the byte limit", strings.Repeat("é", semantics.MaxLabelBytes/2)+"a"),
	)

	It("passes the exact name and handoff-compatible dispatcher with a startup-only deadline", func() {
		name := " " + strings.Repeat("é", (semantics.MaxLabelBytes-2)/2) + " "
		closeErr := errors.New("close failed")
		fake := &fakeAccessibilityTransport{closeErr: closeErr}
		var startup context.Context
		dispatched := false
		dispatch := func(_ context.Context, id ui.ID, action semantics.Action) bool {
			Expect(id).To(Equal(ui.ID("control")))
			Expect(action).To(Equal(semantics.ActionActivate))
			dispatched = true
			return true
		}
		opener := accessibilityTransportOpener(func(ctx context.Context, gotName string, gotDispatch accessibilityDispatch) (accessibilityTransport, error) {
			startup = ctx
			deadline, ok := ctx.Deadline()
			Expect(ok).To(BeTrue())
			Expect(time.Until(deadline)).To(BeNumerically("<=", accessibilityStartupTimeout))
			Expect(ctx.Err()).NotTo(HaveOccurred())
			Expect(gotName).To(Equal(name))
			Expect(gotDispatch(ctx, "control", semantics.ActionActivate)).To(BeTrue())
			return fake, nil
		})
		transport, err := opener.open(name, dispatch)
		Expect(err).NotTo(HaveOccurred())
		Expect(dispatched).To(BeTrue())
		Expect(startup.Err()).To(MatchError(context.Canceled))
		Expect(transport).To(BeIdenticalTo(fake))

		snapshot, err := semantics.NewSnapshot([]semantics.Node{{ID: "root", Role: semantics.RoleGroup}})
		Expect(err).NotTo(HaveOccurred())
		transport.Publish(snapshot)
		Expect(fake.snapshot).To(Equal(snapshot))
		Expect(transport.Close()).To(MatchError(closeErr))
	})

	It("refuses an opener that reports success without a transport", func() {
		opener := accessibilityTransportOpener(func(context.Context, string, accessibilityDispatch) (accessibilityTransport, error) {
			return nil, nil
		})
		transport, err := opener.open("Application", nil)
		Expect(err).To(MatchError(ContainSubstring("returned no transport")))
		Expect(transport).To(BeNil())
	})

	It("preserves the underlying startup error without returning a transport", func() {
		startupErr := errors.New("offline")
		opener := accessibilityTransportOpener(func(_ context.Context, _ string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
			Expect(dispatch).To(BeNil())
			return nil, startupErr
		})
		transport, err := opener.open("Application", nil)
		Expect(err).To(MatchError(startupErr))
		Expect(transport).To(BeNil())
	})
})
