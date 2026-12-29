package semantics_test

import (
	"strings"

	"github.com/metalgrid/weld/internal/semantics"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Table semantics", func() {
	ginkgo.DescribeTable("rejects malformed table and selection data", func(node semantics.Node, reason string) {
		node.ID = "table"
		snapshot, err := semantics.NewSnapshot([]semantics.Node{node})
		Expect(err).To(MatchError(ContainSubstring(reason)))
		Expect(snapshot.Nodes()).To(BeEmpty())
	},
		ginkgo.Entry("no name", semantics.Node{Role: semantics.RoleTable}, "table requires a name"),
		ginkgo.Entry("oversized name", semantics.Node{Role: semantics.RoleTable, Label: strings.Repeat("x", semantics.MaxLabelBytes+1)}, "invalid label"),
		ginkgo.Entry("non-UTF-8 name", semantics.Node{Role: semantics.RoleTable, Label: "\xff"}, "invalid label"),
		ginkgo.Entry("NUL in name", semantics.Node{Role: semantics.RoleTable, Label: "Table\x00"}, "invalid label"),
		ginkgo.Entry("activation", semantics.Node{Role: semantics.RoleTable, Label: "Table", Actions: semantics.ActionActivate}, "actions not permitted"),
		ginkgo.Entry("checked", semantics.Node{Role: semantics.RoleTable, Label: "Table", Checked: true}, "checked state"),
		ginkgo.Entry("focus permission when disabled", semantics.Node{Role: semantics.RoleTable, Label: "Table", Disabled: true, Actions: semantics.ActionFocus}, "disabled node has actions"),
		ginkgo.Entry("negative row", semantics.Node{Role: semantics.RoleTable, Label: "Table", SelectedRow: -1}, "invalid table selection"),
		ginkgo.Entry("negative column", semantics.Node{Role: semantics.RoleTable, Label: "Table", SelectedRow: 1, SelectedColumn: -1}, "invalid table selection"),
		ginkgo.Entry("column without row", semantics.Node{Role: semantics.RoleTable, Label: "Table", SelectedColumn: 1}, "invalid table selection"),
		ginkgo.Entry("selection on another role", semantics.Node{Role: semantics.RoleLabel, Label: "Result", SelectedRow: 1}, "selection requires a table"),
	)

	ginkgo.It("rejects a node parented by a table", func() {
		snapshot, err := semantics.NewSnapshot([]semantics.Node{
			{ID: "table", Label: "Table", Role: semantics.RoleTable, Actions: semantics.ActionFocus},
			{ID: "cell", Parent: "table", Label: "Cell", Role: semantics.RoleLabel},
		})
		Expect(err).To(MatchError(ContainSubstring("parent must be an earlier group")))
		Expect(snapshot.Nodes()).To(BeEmpty())
	})
})
