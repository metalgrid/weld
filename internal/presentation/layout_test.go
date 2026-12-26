package presentation

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type boundLayoutProbe struct {
	LayoutSlot
	layout func(*ui.LayoutContext) (ui.Size, error)
}

func (p *boundLayoutProbe) Layout(ctx *ui.LayoutContext, _ ui.Constraints) (ui.Size, error) {
	return p.layout(ctx)
}

var _ = DescribeTable("restores the previous scope after consuming a binding only in its intended layout", func(panics bool) {
	probe := new(boundLayoutProbe)
	ctx, other := new(ui.LayoutContext), new(ui.LayoutContext)
	previous := LayoutStyle{FontSize: 12}
	style := LayoutStyle{FontSize: 20, Choice: &ChoiceLayoutStyle{Caption: "Scoped caption"}}
	failure := errors.New("test: layout failed")
	probe.pending = &boundLayout{target: probe, context: other, style: previous}
	probe.layout = func(ctx *ui.LayoutContext) (ui.Size, error) {
		copied := *probe
		_, ok := TakeLayoutStyle(&copied, ctx)
		Expect(ok).To(BeFalse(), "a copied widget must not consume the pending layout")
		_, ok = TakeLayoutStyle(probe, other)
		Expect(ok).To(BeFalse(), "the wrong layout context must not consume the pending layout")
		got, ok := TakeLayoutStyle(probe, ctx)
		Expect(ok).To(BeTrue())
		Expect(got).To(Equal(style))
		_, ok = TakeLayoutStyle(probe, ctx)
		Expect(ok).To(BeFalse(), "a second layout must not reuse the consumed scope")
		if panics {
			panic(failure)
		}
		return ui.Size{}, failure
	}
	layout := func() error {
		_, err := LayoutBound(probe, ctx, ui.Constraints{}, style)
		return err
	}
	if panics {
		Expect(func() { _ = layout() }).To(PanicWith(failure))
	} else {
		Expect(layout()).To(MatchError(failure))
	}
	got, ok := TakeLayoutStyle(probe, other)
	Expect(ok).To(BeTrue())
	Expect(got).To(Equal(previous))
},
	Entry("on error", false),
	Entry("on panic", true),
)
