package semantics_test

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSemantics(t *testing.T) {
	RegisterFailHandler(ginkgo.Fail)
	ginkgo.RunSpecs(t, "Semantics Suite")
}

var _ = ginkgo.Describe("Snapshot", func() {
	var root semantics.Node
	ginkgo.BeforeEach(func() {
		root = semantics.Node{ID: "root", Role: semantics.RoleGroup}
	})

	ginkgo.It("keeps stable IDs, logical bounds, and sibling order", func() {
		nodes := []semantics.Node{
			root,
			{ID: "settings", Parent: "root", Role: semantics.RoleGroup},
			{ID: "save", Parent: "root", Role: semantics.RoleButton, Label: "Save", Actions: semantics.ActionFocus | semantics.ActionActivate},
			{ID: "alerts", Parent: "settings", Role: semantics.RoleCheckbox, Label: "Alerts", Checked: true, Actions: semantics.ActionActivate},
			{ID: "sync", Parent: "settings", Role: semantics.RoleSwitch, Label: "Sync", Checked: true, Disabled: true},
			{ID: "user", Parent: "root", Role: semantics.RoleTextField, Label: "User", Focused: true, Actions: semantics.ActionFocus,
				Bounds: ui.Rect{X: -2.5, Y: 7.25, Width: 50, Height: 20}},
		}
		snapshot, err := semantics.NewSnapshot(nodes)
		Expect(err).NotTo(HaveOccurred())
		Expect(snapshot.Root()).To(Equal(ui.ID("root")))
		Expect(snapshot.Focused()).To(Equal(ui.ID("user")))
		Expect(snapshot.Nodes()).To(Equal(nodes))
		Expect(snapshot.Children("root")).To(Equal([]ui.ID{"settings", "save", "user"}))
		Expect(snapshot.Children("settings")).To(Equal([]ui.ID{"alerts", "sync"}))
		Expect(snapshot.Children("user")).To(BeNil())
		Expect(snapshot.Children("missing")).To(BeNil())
		_, ok := snapshot.Node("missing")
		Expect(ok).To(BeFalse())

		save, ok := snapshot.Node("save")
		Expect(ok).To(BeTrue())
		Expect(save.Allows(semantics.ActionFocus)).To(BeTrue())
		Expect(save.Allows(semantics.ActionActivate)).To(BeTrue())
		Expect(save.Allows(semantics.ActionFocus | semantics.ActionActivate)).To(BeFalse())
		Expect(save.Allows(0)).To(BeFalse())
		Expect(save.Allows(1 << 7)).To(BeFalse())
		alerts, _ := snapshot.Node("alerts")
		Expect(alerts.Allows(semantics.ActionFocus)).To(BeFalse())
		Expect(alerts.Allows(semantics.ActionActivate)).To(BeTrue())
		switchNode, _ := snapshot.Node("sync")
		Expect(switchNode.Allows(semantics.ActionActivate)).To(BeFalse())

		// Reordering siblings in a later snapshot does not change their IDs.
		nodes[3], nodes[4] = nodes[4], nodes[3]
		later, err := semantics.NewSnapshot(nodes)
		Expect(err).NotTo(HaveOccurred())
		Expect(later.Children("settings")).To(Equal([]ui.ID{"sync", "alerts"}))
		laterAlerts, ok := later.Node("alerts")
		Expect(ok).To(BeTrue())
		Expect(laterAlerts).To(Equal(alerts))
	})

	ginkgo.DescribeTable("rejects invalid label nodes", func(label semantics.Node, reason string) {
		label.ID, label.Parent, label.Role = "result", root.ID, semantics.RoleLabel
		_, err := semantics.NewSnapshot([]semantics.Node{root, label})
		Expect(err).To(MatchError(ContainSubstring(reason)))
	},
		ginkgo.Entry("checked", semantics.Node{Label: "Result", Checked: true}, "checked state"),
		ginkgo.Entry("focused", semantics.Node{Label: "Result", Focused: true}, "focused node must permit focus"),
		ginkgo.Entry("focus action", semantics.Node{Label: "Result", Actions: semantics.ActionFocus}, "actions not permitted"),
		ginkgo.Entry("activate action", semantics.Node{Label: "Result", Actions: semantics.ActionActivate}, "actions not permitted"),
		ginkgo.Entry("unnamed", semantics.Node{}, "label requires a name"),
	)

	ginkgo.It("allows no focused node and an empty accessible label", func() {
		snapshot, err := semantics.NewSnapshot([]semantics.Node{root})
		Expect(err).NotTo(HaveOccurred())
		Expect(snapshot.Focused()).To(BeEmpty())
	})

	ginkgo.It("does not retain backing storage for an empty root parent or label", func() {
		source := strings.Repeat("x", 64<<10)
		backing := unsafe.StringData(source)
		empty := unsafe.String(backing, 0)
		// Confirm this toolchain kept the source pointer despite the zero length.
		Expect(unsafe.StringData(empty) == backing).To(BeTrue())
		root.Parent, root.Label = ui.ID(empty), empty

		snapshot, err := semantics.NewSnapshot([]semantics.Node{root})
		Expect(err).NotTo(HaveOccurred())
		node, ok := snapshot.Node(root.ID)
		Expect(ok).To(BeTrue())
		Expect(node.Parent).To(BeEmpty())
		Expect(node.Label).To(BeEmpty())
		Expect(unsafe.StringData(string(node.Parent)) == backing).To(BeFalse(), "empty parent retains producer backing")
		Expect(unsafe.StringData(node.Label) == backing).To(BeFalse(), "empty label retains producer backing")
	})

	ginkgo.It("isolates the snapshot from input changes and concurrent readers' mutations", func() {
		button := semantics.Node{ID: "ok", Parent: "root", Role: semantics.RoleButton, Label: "OK", Actions: semantics.ActionActivate}
		nodes := []semantics.Node{root, button}
		snapshot, err := semantics.NewSnapshot(nodes)
		Expect(err).NotTo(HaveOccurred())

		var readers sync.WaitGroup
		for range 8 {
			readers.Go(func() {
				defer ginkgo.GinkgoRecover()
				for range 20 {
					listed := snapshot.Nodes()
					children := snapshot.Children("root")
					lookedUp, ok := snapshot.Node("ok")
					Expect(listed).To(Equal([]semantics.Node{root, button}))
					Expect(children).To(Equal([]ui.ID{"ok"}))
					Expect(ok).To(BeTrue())
					Expect(lookedUp).To(Equal(button))
					listed[0].ID = "changed"
					listed[1].Label = "changed"
					children[0] = "changed"
					lookedUp.Bounds.X = 42
					Expect(lookedUp).NotTo(Equal(button))
				}
			})
		}
		clear(nodes)
		readers.Wait()
		Expect(snapshot.Root()).To(Equal(root.ID))
		Expect(snapshot.Nodes()).To(Equal([]semantics.Node{root, button}))
		Expect(snapshot.Children("root")).To(Equal([]ui.ID{"ok"}))
	})

	ginkgo.It("retains only the explicit accessible label for a password editor", func() {
		const label = "Account password"
		const secret = "PASSWORD_SENTINEL"
		const preedit = "PREEDIT_SENTINEL"
		const masked = "••••••••"
		// Even when the producer's strings share storage with private text, only
		// the label substring is projected into the accessibility tree.
		source := strings.Join([]string{label, secret, preedit, masked}, "\n")
		rootSource := strings.Join([]string{"root", secret}, "\n")
		idSource := strings.Join([]string{"password", secret}, "\n")
		root.ID = ui.ID(rootSource[:len("root")])
		password := semantics.Node{ID: ui.ID(idSource[:len("password")]), Parent: root.ID, Role: semantics.RolePasswordField,
			Label: source[:len(label)], Actions: semantics.ActionFocus, Focused: true}
		snapshot, err := semantics.NewSnapshot([]semantics.Node{root, password})
		Expect(err).NotTo(HaveOccurred())
		node, ok := snapshot.Node("password")
		Expect(ok).To(BeTrue())
		Expect(node.Label).To(Equal(label))
		Expect(unsafe.StringData(node.Label) == unsafe.StringData(password.Label)).To(BeFalse(), "label retains producer backing")
		Expect(unsafe.StringData(string(node.ID)) == unsafe.StringData(string(password.ID))).To(BeFalse(), "ID retains producer backing")
		Expect(unsafe.StringData(string(node.Parent)) == unsafe.StringData(string(password.Parent))).To(BeFalse(), "parent ID retains producer backing")
		Expect(unsafe.StringData(string(node.Parent)) == unsafe.StringData(string(snapshot.Root()))).To(BeTrue(), "parent ID does not use the owned root ID")
		Expect(node.Allows(semantics.ActionFocus)).To(BeTrue())
		Expect(node.Allows(semantics.ActionActivate)).To(BeFalse())
		Expect(snapshot.Focused()).To(Equal(password.ID))
		exposed := fmt.Sprintf("%#v %#v", snapshot.Nodes(), snapshot)
		Expect(exposed).NotTo(ContainSubstring(secret))
		Expect(exposed).NotTo(ContainSubstring(preedit))
		Expect(exposed).NotTo(ContainSubstring(masked))
	})

	ginkgo.It("does not echo password node strings in validation errors", func() {
		const sentinel = "PASSWORD_ERROR_SENTINEL"
		// Use synthetic sensitive strings to verify diagnostics never echo input.
		password := semantics.Node{ID: sentinel, Parent: "root", Role: semantics.RolePasswordField}
		for _, tc := range []struct {
			node    semantics.Node
			message string
		}{
			{semantics.Node{ID: sentinel + "\x00", Parent: "root", Role: semantics.RolePasswordField}, "invalid ID"},
			{semantics.Node{ID: "password", Parent: "root", Role: semantics.RolePasswordField, Label: sentinel + "\x00"}, "invalid label"},
			{semantics.Node{ID: "password", Parent: sentinel, Role: semantics.RolePasswordField}, "parent must be an earlier group"},
		} {
			_, err := semantics.NewSnapshot([]semantics.Node{root, tc.node})
			Expect(err).To(MatchError(ContainSubstring(tc.message)))
			Expect(err.Error()).NotTo(ContainSubstring(sentinel))
		}
		root.Disabled = true
		password.Label = sentinel
		_, err := semantics.NewSnapshot([]semantics.Node{root, password})
		Expect(err).To(MatchError(ContainSubstring("enabled child of a disabled group")))
		Expect(err.Error()).NotTo(ContainSubstring(sentinel))
	})

	ginkgo.DescribeTable("enforces inherited disablement through nested groups",
		func(child semantics.Node, nested bool) {
			root.Disabled = true
			nodes := []semantics.Node{root}
			child.Parent = root.ID
			if nested {
				group := semantics.Node{ID: "nested", Parent: root.ID, Role: semantics.RoleGroup, Disabled: true}
				nodes = append(nodes, group)
				child.Parent = group.ID
			}
			snapshot, err := semantics.NewSnapshot(append(nodes, child))
			Expect(err).To(MatchError(ContainSubstring("enabled child of a disabled group")))
			Expect(snapshot.Nodes()).To(BeNil())
		},
		ginkgo.Entry("actionable child", semantics.Node{ID: "button", Role: semantics.RoleButton, Actions: semantics.ActionActivate}, false),
		ginkgo.Entry("focused descendant", semantics.Node{ID: "field", Role: semantics.RoleTextField, Actions: semantics.ActionFocus, Focused: true}, true),
		ginkgo.Entry("inert descendant", semantics.Node{ID: "button", Role: semantics.RoleButton}, true),
		ginkgo.Entry("enabled nested group", semantics.Node{ID: "inner", Role: semantics.RoleGroup}, true),
	)

	ginkgo.It("accepts disabled groups and controls beneath a disabled group", func() {
		root.Disabled = true
		nodes := []semantics.Node{
			root,
			{ID: "nested", Parent: "root", Role: semantics.RoleGroup, Disabled: true},
			{ID: "button", Parent: "root", Role: semantics.RoleButton, Disabled: true},
			{ID: "checkbox", Parent: "nested", Role: semantics.RoleCheckbox, Disabled: true, Checked: true},
		}
		snapshot, err := semantics.NewSnapshot(nodes)
		Expect(err).NotTo(HaveOccurred())
		Expect(snapshot.Nodes()).To(Equal(nodes))
		Expect(snapshot.Focused()).To(BeEmpty())
	})

	ginkgo.DescribeTable("rejects malformed nodes without returning a partial snapshot",
		func(node semantics.Node, message string) {
			snapshot, err := semantics.NewSnapshot([]semantics.Node{root, node})
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(snapshot.Root()).To(BeEmpty())
			Expect(snapshot.Focused()).To(BeEmpty())
			Expect(snapshot.Nodes()).To(BeNil())
		},
		ginkgo.Entry("empty ID", semantics.Node{Role: semantics.RoleButton, Parent: "root"}, "invalid ID"),
		ginkgo.Entry("oversize ID", semantics.Node{ID: ui.ID(strings.Repeat("x", semantics.MaxIDBytes+1)), Role: semantics.RoleButton, Parent: "root"}, "invalid ID"),
		ginkgo.Entry("non-UTF-8 ID", semantics.Node{ID: "\xff", Role: semantics.RoleButton, Parent: "root"}, "invalid ID"),
		ginkgo.Entry("NUL in ID", semantics.Node{ID: "a\x00b", Role: semantics.RoleButton, Parent: "root"}, "invalid ID"),
		ginkgo.Entry("duplicate ID", semantics.Node{ID: "root", Role: semantics.RoleButton, Parent: "root"}, "duplicate ID"),
		ginkgo.Entry("second root", semantics.Node{ID: "child", Role: semantics.RoleButton}, "more than one root"),
		ginkgo.Entry("orphan", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "missing"}, "parent must be an earlier group"),
		ginkgo.Entry("self-cycle", semantics.Node{ID: "child", Role: semantics.RoleGroup, Parent: "child"}, "parent must be an earlier group"),
		ginkgo.Entry("oversize parent ID", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: ui.ID(strings.Repeat("x", semantics.MaxIDBytes+1))}, "parent ID exceeds"),
		ginkgo.Entry("unknown role", semantics.Node{ID: "child", Parent: "root"}, "unknown role"),
		ginkgo.Entry("oversize label", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Label: strings.Repeat("x", semantics.MaxLabelBytes+1)}, "invalid label"),
		ginkgo.Entry("invalid UTF-8 label", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Label: "\xff"}, "invalid label"),
		ginkgo.Entry("NUL label", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Label: "\x00"}, "invalid label"),
		ginkgo.Entry("negative size", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Bounds: ui.Rect{Width: -1}}, "negative bounds size"),
		ginkgo.Entry("NaN coordinate", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Bounds: ui.Rect{Y: float32(math.NaN())}}, "non-finite bounds"),
		ginkgo.Entry("infinite size", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Bounds: ui.Rect{Height: float32(math.Inf(1))}}, "non-finite bounds"),
		ginkgo.Entry("overflowing edge", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Bounds: ui.Rect{X: math.MaxFloat32, Width: math.MaxFloat32}}, "non-finite bounds"),
		ginkgo.Entry("checked button", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Checked: true}, "checked state requires a checkbox or switch"),
		ginkgo.Entry("disabled node advertising actions", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Disabled: true, Actions: semantics.ActionActivate}, "disabled node has actions"),
		ginkgo.Entry("enabled group advertising focus", semantics.Node{ID: "child", Role: semantics.RoleGroup, Parent: "root", Actions: semantics.ActionFocus}, "actions not permitted for this role"),
		ginkgo.Entry("text field advertising activation", semantics.Node{ID: "child", Role: semantics.RoleTextField, Parent: "root", Actions: semantics.ActionActivate}, "actions not permitted for this role"),
		ginkgo.Entry("password field advertising activation", semantics.Node{ID: "child", Role: semantics.RolePasswordField, Parent: "root", Actions: semantics.ActionActivate}, "actions not permitted for this role"),
		ginkgo.Entry("unknown action", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Actions: 1 << 7}, "actions not permitted for this role"),
		ginkgo.Entry("focused without focus permission", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Focused: true}, "focused node must permit focus"),
		ginkgo.Entry("focused disabled node", semantics.Node{ID: "child", Role: semantics.RoleButton, Parent: "root", Focused: true, Disabled: true}, "focused node must permit focus"),
	)

	ginkgo.It("rejects a root with a parent", func() {
		root.Parent = root.ID
		_, err := semantics.NewSnapshot([]semantics.Node{root})
		Expect(err).To(MatchError(ContainSubstring("root has a parent")))
	})

	ginkgo.It("rejects forward parents, cycles, and children of controls", func() {
		parent := semantics.Node{ID: "parent", Parent: "root", Role: semantics.RoleGroup}
		child := semantics.Node{ID: "child", Parent: "parent", Role: semantics.RoleGroup}
		_, err := semantics.NewSnapshot([]semantics.Node{root, child, parent})
		Expect(err).To(MatchError(ContainSubstring("parent must be an earlier group")))
		parent.Parent = "child"
		_, err = semantics.NewSnapshot([]semantics.Node{root, parent, child})
		Expect(err).To(MatchError(ContainSubstring("parent must be an earlier group")))
		parent.Parent, parent.Role = "root", semantics.RoleButton
		_, err = semantics.NewSnapshot([]semantics.Node{root, parent, child})
		Expect(err).To(MatchError(ContainSubstring("parent must be an earlier group")))
	})

	ginkgo.It("rejects more than one focused node", func() {
		first := semantics.Node{ID: "first", Parent: "root", Role: semantics.RoleButton, Focused: true, Actions: semantics.ActionFocus}
		second := semantics.Node{ID: "second", Parent: "root", Role: semantics.RoleTextField, Focused: true, Actions: semantics.ActionFocus}
		_, err := semantics.NewSnapshot([]semantics.Node{root, first, second})
		Expect(err).To(MatchError(ContainSubstring("more than one focused node")))
	})

	ginkgo.It("accepts a chain at the node limit and refuses empty or oversized input", func() {
		_, err := semantics.NewSnapshot(nil)
		Expect(err).To(MatchError(ContainSubstring("expected 1 to")))
		nodes := make([]semantics.Node, semantics.MaxNodes)
		nodes[0] = root
		for i := 1; i < len(nodes); i++ {
			nodes[i] = semantics.Node{ID: ui.ID(fmt.Sprintf("group-%d", i)), Parent: nodes[i-1].ID, Role: semantics.RoleGroup}
		}
		snapshot, err := semantics.NewSnapshot(nodes)
		Expect(err).NotTo(HaveOccurred())
		Expect(snapshot.Nodes()).To(HaveLen(semantics.MaxNodes))
		_, err = semantics.NewSnapshot(append(nodes, semantics.Node{ID: "extra", Parent: "root", Role: semantics.RoleGroup}))
		Expect(err).To(MatchError(ContainSubstring("expected 1 to")))
	})
})
