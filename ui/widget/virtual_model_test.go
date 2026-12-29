package widget

import (
	"slices"
	"strconv"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type virtualModelFixture struct {
	count   int
	rowID   func(int) ui.ID
	indexOf func(ui.ID) (int, bool)
}

func (m *virtualModelFixture) RowCount() int                { return m.count }
func (m *virtualModelFixture) RowID(index int) ui.ID        { return m.rowID(index) }
func (m *virtualModelFixture) IndexOf(id ui.ID) (int, bool) { return m.indexOf(id) }
func (m *virtualModelFixture) CellText(_, _ int) string     { panic("row state must not read cell text") }

var _ = ginkgo.Describe("Virtual row model", func() {
	var model *virtualModelFixture
	var rows virtualRows
	var ids []ui.ID

	ginkgo.BeforeEach(func() {
		ids = []ui.ID{"a", "b", "c"}
		model = &virtualModelFixture{
			count: len(ids),
			rowID: func(index int) ui.ID { return ids[index] },
			indexOf: func(id ui.ID) (int, bool) {
				index := slices.Index(ids, id)
				return index, index >= 0
			},
		}
		rows = virtualRows{model: model}
		Expect(rows.refresh()).To(Succeed())
	})

	ginkgo.It("looks up IDs and indices within the refreshed count", func() {
		Expect(rows.count).To(Equal(3))
		Expect(rows.anchor).To(Equal(ui.ID("a")))
		Expect(rows.id(2)).To(Equal(ui.ID("c")))
		Expect(rows.index("b")).To(Equal(1))
		for _, index := range []int{-1, rows.count} {
			_, err := rows.id(index)
			Expect(err).To(MatchError(ContainSubstring("out of range")))
		}
		_, err := rows.index("")
		Expect(err).To(MatchError(ContainSubstring("empty ID")))
		_, err = rows.index("missing")
		Expect(err).To(MatchError(ContainSubstring("not found")))
	})

	ginkgo.It("follows the selection and anchor by ID when rows move", func() {
		rows.selected, rows.anchor, rows.first = "c", "b", 1
		ids = []ui.ID{"b", "c", "a", "d"}
		model.count = len(ids)
		Expect(rows.refresh()).To(Succeed())
		Expect(rows).To(Equal(virtualRows{model: model, count: 4, selected: "c", anchor: "b", first: 0}))
	})

	ginkgo.It("clears a disappeared selection and clamps a missing anchor to the last row", func() {
		rows.selected, rows.anchor, rows.first = "b", "c", 2
		ids = []ui.ID{"a", "d"}
		model.count = len(ids)
		Expect(rows.refresh()).To(Succeed())
		Expect(rows).To(Equal(virtualRows{model: model, count: 2, anchor: "d", first: 1}))
	})

	ginkgo.It("uses the previous position for a missing anchor when it is still in range", func() {
		rows.anchor, rows.first = "b", 1
		ids = []ui.ID{"a", "d", "c"}
		Expect(rows.refresh()).To(Succeed())
		Expect(rows.anchor).To(Equal(ui.ID("d")))
		Expect(rows.first).To(Equal(1))
	})

	ginkgo.It("clamps the fallback position to the first row when it is negative", func() {
		rows.anchor, rows.first = "", -1
		Expect(rows.refresh()).To(Succeed())
		Expect(rows.anchor).To(Equal(ui.ID("a")))
		Expect(rows.first).To(BeZero())
	})

	ginkgo.It("clears the selection and anchor without row lookups when the model is empty", func() {
		rows.selected, rows.anchor, rows.first = "a", "b", 1
		model.count, model.rowID, model.indexOf = 0, nil, nil
		Expect(rows.refresh()).To(Succeed())
		Expect(rows).To(Equal(virtualRows{model: model}))
		_, err := rows.index("a")
		Expect(err).To(MatchError(ContainSubstring("not found")))
	})

	ginkgo.DescribeTable("refuses an invalid model without updating row state", func(invalid RowModel, message string) {
		rows.model = invalid
		old := rows
		Expect(rows.refresh()).To(MatchError(ContainSubstring(message)))
		Expect(rows).To(Equal(old))
	},
		ginkgo.Entry("nil model", nil, "nil model"),
		ginkgo.Entry("typed nil model", (*virtualModelFixture)(nil), "nil model"),
		ginkgo.Entry("negative count", &virtualModelFixture{count: -1}, "negative row count"),
	)

	ginkgo.It("rejects an empty row ID and leaves refresh state unchanged after a selection disappears", func() {
		rows.selected, rows.anchor, rows.first = "b", "c", 2
		old := rows
		ids = []ui.ID{""}
		model.count = len(ids)
		Expect(rows.refresh()).To(MatchError(ContainSubstring("empty ID")))
		Expect(rows).To(Equal(old))
	})

	ginkgo.DescribeTable("rejects broken mappings on visited rows", func(mapped int, found bool, idError, indexError string) {
		model.indexOf = func(ui.ID) (int, bool) { return mapped, found }
		_, err := rows.id(0)
		Expect(err).To(MatchError(ContainSubstring(idError)))
		_, err = rows.index("a")
		Expect(err).To(MatchError(ContainSubstring(indexError)))
	},
		ginkgo.Entry("missing reverse mapping", 0, false, "round trip", "not found"),
		ginkgo.Entry("negative index", -1, true, "round trip", "out of range"),
		ginkgo.Entry("index beyond the row count", 3, true, "round trip", "out of range"),
		ginkgo.Entry("mismatched ID", 1, true, "round trip", "round trip"),
	)

	ginkgo.It("does not clear a selection whose lookup reports a corrupt index", func() {
		rows.selected = "c"
		old := rows
		model.count = 1
		Expect(rows.refresh()).To(MatchError(ContainSubstring("out of range")))
		Expect(rows).To(Equal(old))
	})

	ginkgo.It("only visits requested and retained rows even with a billion rows", func() {
		const size = 1_000_000_000
		var idCalls, indexCalls int
		rows = virtualRows{model: &virtualModelFixture{
			count: size,
			rowID: func(index int) ui.ID {
				idCalls++
				Expect(idCalls).To(BeNumerically("<=", 5))
				return ui.ID(strconv.Itoa(index))
			},
			indexOf: func(id ui.ID) (int, bool) {
				indexCalls++
				Expect(indexCalls).To(BeNumerically("<=", 5))
				index, err := strconv.Atoi(string(id))
				return index, err == nil && index >= 0 && index < size
			},
		}}
		Expect(rows.refresh()).To(Succeed())
		Expect(rows.count).To(Equal(size))
		Expect(rows.id(size - 1)).To(Equal(ui.ID("999999999")))
		Expect(rows.index("123456789")).To(Equal(123456789))
		rows.selected, rows.anchor = "123456789", "999999999"
		Expect(rows.refresh()).To(Succeed())
		Expect(rows.first).To(Equal(size - 1))
		Expect(idCalls).To(Equal(5))
		Expect(indexCalls).To(Equal(5))
	})
})
