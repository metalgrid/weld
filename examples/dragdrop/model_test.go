package main

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDragBoard(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Drag board suite")
}

var _ = Describe("The shared board", func() {
	var model boardModel
	BeforeEach(func() {
		model = boardModel{rows: [laneCount][]card{
			inbox:  {{"a", "Same title"}, {"b", "Same title"}, {"c", "Third"}},
			review: {{"d", "Fourth"}},
		}}
	})

	It("moves by identity, not title or an index captured at drag start", func() {
		move := model.move
		Expect(move(cardRef{inbox, "c"}, insertion{inbox, "a"})).To(BeTrue())
		Expect(move(cardRef{inbox, "a"}, insertion{inbox, ""})).To(BeTrue())
		Expect(model.rows[inbox]).To(Equal([]card{{"c", "Third"}, {"b", "Same title"}, {"a", "Same title"}}))
	})

	It("inserts before the target, removing the source only once", func() {
		source, target := cardRef{inbox, "b"}, insertion{review, "d"}
		Expect(model.canMove(source, target)).To(BeTrue())
		Expect(model.rows[inbox]).To(HaveLen(3))
		Expect(model.rows[review]).To(Equal([]card{{"d", "Fourth"}}))
		Expect(model.move(source, target)).To(BeTrue())
		Expect(model.move(source, target)).To(BeFalse())
		Expect(model.rows[inbox]).To(Equal([]card{{"a", "Same title"}, {"c", "Third"}}))
		Expect(model.rows[review]).To(Equal([]card{{"b", "Same title"}, {"d", "Fourth"}}))
	})

	It("appends into a lane that has no rows", func() {
		Expect(model.move(cardRef{review, "d"}, insertion{inbox, ""})).To(BeTrue())
		Expect(model.move(cardRef{inbox, "a"}, insertion{review, ""})).To(BeTrue())
		Expect(model.rows[review]).To(Equal([]card{{"a", "Same title"}}))
	})

	DescribeTable("rejects without changing either lane", func(source cardRef, target insertion) {
		Expect(model.canMove(source, target)).To(BeFalse())
		Expect(model.move(source, target)).To(BeFalse())
		Expect(model.rows[inbox]).To(Equal([]card{{"a", "Same title"}, {"b", "Same title"}, {"c", "Third"}}))
		Expect(model.rows[review]).To(Equal([]card{{"d", "Fourth"}}))
	},
		Entry("a stale source", cardRef{review, "a"}, insertion{inbox, ""}),
		Entry("a stale anchor", cardRef{inbox, "a"}, insertion{review, "b"}),
		Entry("an invalid source lane", cardRef{laneCount, "a"}, insertion{review, ""}),
		Entry("an invalid target lane", cardRef{inbox, "a"}, insertion{laneCount, ""}),
		Entry("dropping on itself", cardRef{inbox, "b"}, insertion{inbox, "b"}),
		Entry("dropping just before its successor", cardRef{inbox, "b"}, insertion{inbox, "c"}),
		Entry("appending the already-last row", cardRef{inbox, "c"}, insertion{inbox, ""}),
	)

	It("translates Up, Down and Transfer to the same insertion operation", func() {
		source := cardRef{inbox, "b"}
		for _, op := range []operation{moveUp, moveDown, moveDown, transfer} {
			target, ok := model.commandTarget(source, op)
			Expect(ok).To(BeTrue())
			Expect(model.move(source, target)).To(BeTrue())
		}
		Expect(model.rows[inbox]).To(Equal([]card{{"a", "Same title"}, {"c", "Third"}}))
		Expect(model.rows[review]).To(Equal([]card{{"d", "Fourth"}, {"b", "Same title"}}))
	})

	It("declines keyboard moves at boundaries and for stale focus or unknown commands", func() {
		for _, scenario := range []struct {
			source cardRef
			op     operation
		}{
			{cardRef{inbox, "a"}, moveUp},
			{cardRef{inbox, "c"}, moveDown},
			{cardRef{review, "b"}, transfer},
			{cardRef{inbox, "a"}, operation(99)},
		} {
			_, ok := model.commandTarget(scenario.source, scenario.op)
			Expect(ok).To(BeFalse())
		}
	})
})
