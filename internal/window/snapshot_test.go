package window

import (
	"strconv"
	"strings"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type snapshotLeaf struct {
	*testElement
	metadata ui.Accessibility
	reads    int
}

func (l *snapshotLeaf) Accessibility() ui.Accessibility {
	l.reads++
	return l.metadata
}

var _ = Describe("Retained accessibility snapshots", func() {
	var p *fakePlatform
	var style widget.Style
	BeforeEach(func() {
		p = &fakePlatform{size: ui.Size{Width: 250, Height: 250}, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		style = widget.DefaultStyle()
	})

	paint := func(w *window, clip ui.Rect) *ui.PaintContext {
		Expect(w.layout(p.size)).To(Succeed())
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.EnableAccessibilityBounds()
		ctx.SetClip(clip)
		w.root.Paint(ctx)
		return ctx
	}
	viewport := func() ui.Rect { return ui.Rect{Width: p.size.Width, Height: p.size.Height} }
	build := func(w *window, frame accessibilityFrame) semantics.Snapshot {
		snapshot, err := w.input.accessibilitySnapshot(&w.router, "Preferences", frame)
		Expect(err).NotTo(HaveOccurred())
		return snapshot
	}
	nodeAt := func(snapshot semantics.Snapshot, id ui.ID) semantics.Node {
		node, ok := snapshot.Node(id)
		Expect(ok).To(BeTrue(), "missing node %q", id)
		return node
	}

	It("publishes a flat preorder of real controls and never uses editor paint text as a label", func() {
		button := widget.NewButton("save", "Save", style, func() {})
		checkState := widget.NewCheckboxState()
		checkState.SetChecked(true)
		check := widget.NewCheckbox("check", "Check", checkState, style, nil)
		switchState := widget.NewSwitchState()
		toggle := widget.NewSwitch("toggle", "Toggle", switchState, style, nil)
		textState := widget.NewTextState()
		textState.SetText("private text value")
		text := widget.NewInputBox("field", textState, style, nil)
		text.SetAccessibleName("Account name")
		passwordState := widget.NewTextState()
		passwordState.SetText("private password")
		password := widget.NewPasswordBox("password", passwordState, style, nil)
		password.SetPlaceholder("private hint")
		wrapped := ui.NewSpaced(check, ui.Edges{Left: 4}, ui.Edges{Left: 7})
		root := ui.NewColumn("root", button, ui.NewColumn("nested", wrapped, toggle), text, password)
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(text.ID())).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventTextEditing, Text: "private preedit"})).To(Succeed())
		Expect(password.StateMetadata().Focus).To(BeFalse())

		ctx := paint(w, viewport())
		Expect(ctx.Commands()).To(ContainElement(HaveField("Text", "private text valueprivate preedit")))
		frame := w.input.captureAccessibilityFrame(ctx, p.size)
		first := build(w, frame)
		Expect(first.Children(first.Root())).To(Equal([]ui.ID{"save", "check", "toggle", "field", "password"}))
		Expect(first.Nodes()[0]).To(Equal(semantics.Node{ID: first.Root(), Role: semantics.RoleGroup, Label: "Preferences", Bounds: viewport()}))
		actions := semantics.ActionFocus | semantics.ActionActivate
		for _, want := range []semantics.Node{
			{ID: "save", Role: semantics.RoleButton, Label: "Save", Actions: actions},
			{ID: "check", Role: semantics.RoleCheckbox, Label: "Check", Checked: true, Actions: actions},
			{ID: "toggle", Role: semantics.RoleSwitch, Label: "Toggle", Actions: actions},
			{ID: "field", Role: semantics.RoleTextField, Label: "Account name", Focused: true, Actions: semantics.ActionFocus},
			{ID: "password", Role: semantics.RolePasswordField, Actions: semantics.ActionFocus},
		} {
			bounds, ok := ctx.AccessibilityBounds(want.ID)
			Expect(ok).To(BeTrue())
			want.Parent, want.Bounds = first.Root(), bounds
			Expect(nodeAt(first, want.ID)).To(Equal(want))
			Expect(first.Children(want.ID)).To(BeEmpty())
		}

		check.SetAccessibleName("Live name")
		switchState.SetChecked(true)
		Expect(w.router.Focus(password.ID())).To(Succeed())
		latest := build(w, frame)
		Expect(latest.Root()).To(Equal(first.Root()))
		Expect(latest.Focused()).To(Equal(password.ID()))
		Expect(nodeAt(latest, check.ID()).Label).To(Equal("Live name"))
		Expect(nodeAt(latest, toggle.ID()).Checked).To(BeTrue())
		Expect(nodeAt(first, check.ID()).Label).To(Equal("Check"))
		Expect(nodeAt(first, toggle.ID()).Checked).To(BeFalse())
	})

	It("keeps a root control distinct from the stable synthetic root and owns clipped geometry", func() {
		button := widget.NewButton(accessibilityWindowID, "Root button", style, nil)
		w, err := newWindow(p, button)
		Expect(err).NotTo(HaveOccurred())
		absent := build(w, w.input.captureAccessibilityFrame(nil, p.size))
		Expect(absent.Nodes()).To(Equal([]semantics.Node{{ID: absent.Root(), Role: semantics.RoleGroup, Label: "Preferences"}}))
		Expect(absent.Root()).NotTo(Equal(button.ID()))

		clip := ui.Rect{X: 7, Y: 13, Width: 40, Height: 26}
		ctx := paint(w, clip)
		frame := w.input.captureAccessibilityFrame(ctx, p.size)
		ctx.ReportAccessibilityBounds(button.ID(), ui.Rect{}) // Remove the paint report after capture.
		present := build(w, frame)
		Expect(present.Root()).To(Equal(absent.Root()))
		Expect(present.Children(present.Root())).To(Equal([]ui.ID{button.ID()}))
		Expect(nodeAt(present, button.ID())).To(Equal(semantics.Node{
			ID: button.ID(), Parent: present.Root(), Role: semantics.RoleButton, Label: "Root button", Bounds: clip,
			Actions: semantics.ActionFocus,
		}))
	})

	It("joins label opt-in and suppression to the last presented bounds", func() {
		label := widget.NewLabel("result", "private result", style)
		w, err := newWindow(p, label)
		Expect(err).NotTo(HaveOccurred())
		unnamed := w.input.captureAccessibilityFrame(paint(w, viewport()), p.size)
		label.SetAccessibleName("Result")
		Expect(build(w, unnamed).Nodes()).To(HaveLen(1), "opting in needs new painted bounds")

		frame := w.input.captureAccessibilityFrame(paint(w, viewport()), p.size)
		snapshot := build(w, frame)
		Expect(nodeAt(snapshot, label.ID()).Label).To(Equal("Result"))
		label.SetAccessibleName("")
		Expect(build(w, frame).Nodes()).To(HaveLen(1), "old bounds cannot expose a suppressed label")
	})

	It("reserves IDs for hidden and unsupported elements and rejects stale tab visibility", func() {
		button := widget.NewButton("save", "Save", style, func() {})
		other := widget.NewButton(accessibilityWindowID, "Hidden", style, nil)
		unsupported := &testElement{id: accessibilityWindowID + ":1", paint: func(ctx *ui.PaintContext) {
			ctx.ReportAccessibilityBounds(accessibilityWindowID+":1", ui.Rect{Width: 10, Height: 10})
		}}
		state := widget.NewTabState()
		tabs := widget.NewTabs("tabs", []widget.TabItem{
			{ID: "visible", Label: "First", Content: button},
			{ID: "hidden", Label: "Second", Content: other},
		}, state, style, nil)
		w, err := newWindow(p, ui.NewStack("root", tabs, unsupported))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(button.ID())).To(Succeed())
		ctx := paint(w, viewport())
		ctx.ReportAccessibilityBounds("undiscovered", ui.Rect{Width: 10, Height: 10})
		frame := w.input.captureAccessibilityFrame(ctx, p.size)
		first := build(w, frame)
		Expect(first.Root()).NotTo(BeElementOf(other.ID(), unsupported.ID()))
		Expect(first.Children(first.Root())).To(Equal([]ui.ID{button.ID()}))
		Expect(first.Focused()).To(Equal(button.ID()))

		state.Select("hidden")
		stale := build(w, frame)
		Expect(stale.Root()).To(Equal(first.Root()))
		Expect(stale.Children(stale.Root())).To(BeEmpty(), "old panel is now hidden; new panel is not painted")
		Expect(stale.Focused()).To(BeEmpty())

		w.invalidate()
		next := build(w, w.input.captureAccessibilityFrame(paint(w, viewport()), p.size))
		Expect(next.Root()).To(Equal(first.Root()))
		Expect(next.Children(next.Root())).To(Equal([]ui.ID{other.ID()}))
	})

	It("reports disabled descendants without actions or stale focus", func() {
		button := widget.NewButton("button", "Button", style, func() {})
		root := ui.NewColumn("root", ui.NewColumn("nested", button))
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		frame := w.input.captureAccessibilityFrame(paint(w, viewport()), p.size)
		Expect(w.router.Focus(button.ID())).To(Succeed())
		Expect(w.router.SetDisabled(root.ID(), true)).To(Succeed())
		Expect(w.router.Focused()).To(Equal(button.ID()), "focus has not been reconciled yet")
		snapshot := build(w, frame)
		Expect(snapshot.Focused()).To(BeEmpty())
		Expect(nodeAt(snapshot, button.ID())).To(And(HaveField("Disabled", true), HaveField("Actions", semantics.Action(0))))
		Expect(button.StateMetadata().Disabled).To(BeFalse(), "inherited disablement does not alter the widget")

		Expect(w.router.SetDisabled(root.ID(), false)).To(Succeed())
		Expect(w.router.SetDisabled(button.ID(), true)).To(Succeed())
		Expect(nodeAt(build(w, frame), button.ID())).To(And(HaveField("Disabled", true), HaveField("Actions", semantics.Action(0))))
		Expect(w.router.SetDisabled(button.ID(), false)).To(Succeed())
		Expect(nodeAt(build(w, frame), button.ID())).To(And(HaveField("Disabled", false), HaveField("Actions", semantics.ActionFocus|semantics.ActionActivate)))
	})

	It("does not ask for metadata from an unpainted or fully clipped leaf", func() {
		leaf := &snapshotLeaf{testElement: &testElement{id: "leaf"}, metadata: ui.Accessibility{Role: ui.RoleButton}}
		w, err := newWindow(p, leaf)
		Expect(err).NotTo(HaveOccurred())
		ctx := paint(w, viewport())
		Expect(build(w, w.input.captureAccessibilityFrame(ctx, p.size)).Nodes()).To(HaveLen(1))
		ctx.ReportAccessibilityBounds(leaf.ID(), ui.Rect{X: p.size.Width, Width: 10, Height: 10})
		Expect(build(w, w.input.captureAccessibilityFrame(ctx, p.size)).Nodes()).To(HaveLen(1))
		Expect(leaf.reads).To(BeZero())
		ctx.ReportAccessibilityBounds(leaf.ID(), ui.Rect{Width: 10, Height: 10})
		leaf.metadata = ui.Accessibility{} // A provider can decline to expose a leaf.
		Expect(build(w, w.input.captureAccessibilityFrame(ctx, p.size)).Nodes()).To(HaveLen(1))
		Expect(leaf.reads).To(Equal(1))
	})

	DescribeTable("rejects malformed live metadata without returning a partial snapshot or private data in errors",
		func(id ui.ID, metadata ui.Accessibility, reason string) {
			leaf := &snapshotLeaf{testElement: &testElement{id: id}, metadata: metadata}
			w, err := newWindow(p, leaf)
			Expect(err).NotTo(HaveOccurred())
			Expect(w.router.SetDisabled(id, true)).To(Succeed())
			ctx := paint(w, viewport())
			ctx.ReportAccessibilityBounds(id, ui.Rect{Width: 10, Height: 10})
			frame := w.input.captureAccessibilityFrame(ctx, p.size)
			snapshot, err := w.input.accessibilitySnapshot(&w.router, "Title", frame)
			Expect(err).To(MatchError(ContainSubstring(reason)))
			Expect(err.Error()).NotTo(ContainSubstring("private"))
			Expect(snapshot.Nodes()).To(BeEmpty())
		},
		Entry("an unknown role", ui.ID("leaf"), ui.Accessibility{Role: 200, Name: "private"}, "unknown accessibility role"),
		Entry("a checked button", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleButton, Checked: true}, "checked state"),
		Entry("an activatable editor", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleTextField, Activatable: true}, "editor cannot advertise activation"),
		Entry("a focusable label", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleLabel, Name: "private", Focusable: true}, "label cannot advertise focus or activation"),
		Entry("an activatable label", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleLabel, Name: "private", Activatable: true}, "label cannot advertise focus or activation"),
		Entry("a checked label", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleLabel, Name: "private", Checked: true}, "checked state"),
		Entry("a nameless label", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleLabel}, "label requires a name"),
		Entry("a NUL label", ui.ID("leaf"), ui.Accessibility{Role: ui.RolePasswordField, Name: "private\x00"}, "invalid label"),
		Entry("a non-UTF-8 label", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleTextField, Name: "private\xff"}, "invalid label"),
		Entry("an oversized label", ui.ID("leaf"), ui.Accessibility{Role: ui.RoleButton, Name: "private" + strings.Repeat("x", semantics.MaxLabelBytes)}, "invalid label"),
		Entry("an oversized ID", ui.ID("private"+strings.Repeat("x", semantics.MaxIDBytes)), ui.Accessibility{Role: ui.RoleButton}, "invalid ID"),
	)

	It("counts the synthetic root toward the node limit and never truncates the tree", func() {
		children := make([]ui.Element, semantics.MaxNodes)
		for i := range children {
			children[i] = &snapshotLeaf{testElement: &testElement{id: ui.ID(strconv.Itoa(i))}, metadata: ui.Accessibility{Role: ui.RoleButton}}
		}
		w, err := newWindow(p, ui.NewColumn("root", children...))
		Expect(err).NotTo(HaveOccurred())
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.EnableAccessibilityBounds()
		for i := len(children) - 2; i >= 0; i-- { // Reverse report order must not affect discovery order.
			ctx.ReportAccessibilityBounds(children[i].ID(), ui.Rect{Width: 1, Height: 1})
		}
		atLimit := build(w, w.input.captureAccessibilityFrame(ctx, p.size))
		Expect(atLimit.Nodes()).To(HaveLen(semantics.MaxNodes))
		Expect(atLimit.Children(atLimit.Root())[0]).To(Equal(children[0].ID()))
		ctx.ReportAccessibilityBounds(children[len(children)-1].ID(), ui.Rect{Width: 1, Height: 1})
		snapshot, err := w.input.accessibilitySnapshot(&w.router, "Title", w.input.captureAccessibilityFrame(ctx, p.size))
		Expect(err).To(MatchError(ContainSubstring("exceeds " + strconv.Itoa(semantics.MaxNodes) + " nodes")))
		Expect(snapshot.Nodes()).To(BeEmpty())
	})
})
