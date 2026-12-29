package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/metalgrid/weld/internal/editor"
)

type editorRouteElement struct {
	routingStateElement
	onDispatch   func(*EventContext, Event) bool
	onDeactivate func()
	keys         []editor.Modifiers
}

func (e *editorRouteElement) SetStateMetadata(metadata StateMetadata) {
	deactivated := e.metadata.Active && !metadata.Active
	e.routingStateElement.SetStateMetadata(metadata)
	if deactivated && e.onDeactivate != nil {
		e.onDeactivate()
	}
}

func (e *editorRouteElement) HandleEvent(context *EventContext, event Event) bool {
	e.events = append(e.events, event)
	e.keys = append(e.keys, editor.Keys(context))
	if e.onDispatch != nil {
		return e.onDispatch(context, event)
	}
	if event.Type == EventPointerDown {
		editor.Capture(context)
	}
	return true
}

type routeClipboard struct{}

func (routeClipboard) ReadClipboard() (string, error) { return "", nil }
func (routeClipboard) WriteClipboard(string) error    { return nil }

var _ = Describe("Private editor routing", func() {
	var router Router
	var field, sibling *editorRouteElement

	BeforeEach(func() {
		router = Router{}
		field, sibling = &editorRouteElement{}, &editorRouteElement{}
		field.id, sibling.id = "field", "sibling"
	})

	It("revokes clipboard access after dispatch, including copies of the event context", func() {
		Expect(router.Register(field)).To(Succeed())
		Expect(router.Register(sibling)).To(Succeed())
		var saved EventContext
		field.onDispatch = func(ctx *EventContext, _ Event) bool {
			saved = *ctx
			Expect(editor.Keys(ctx).Clipboard).NotTo(BeNil())
			Expect(router.Route(Event{Type: EventKeyDown, Target: sibling.id})).To(BeTrue())
			Expect(sibling.keys[0].Clipboard).To(BeNil())
			Expect(editor.Keys(ctx).Current("field")).To(BeTrue())
			return true
		}
		editor.SetKeys(&router, editor.Modifiers{Ctrl: true, Clipboard: routeClipboard{}, Current: func(owner string) bool { return owner == "field" }})
		Expect(router.Route(Event{Type: EventKeyDown, Target: field.id, Key: "v"})).To(BeTrue())
		Expect(editor.Keys(&saved).Clipboard).To(BeNil())
		Expect(editor.Keys(&saved).Current).To(BeNil())
	})

	It("keeps modifiers local to a dispatch, including rejected and reentrant routes", func() {
		var nilContext *EventContext
		Expect(editor.Keys(nilContext)).To(BeZero())
		context := &EventContext{}
		other := editor.Modifiers{Other: true}
		editor.SetKeys(context, other)
		Expect(editor.Keys(context)).To(Equal(other))
		Expect(context.HandleEvent(sibling, Event{Type: EventKeyDown, Key: "Left"})).To(BeTrue())

		Expect(router.Register(field)).To(Succeed())
		Expect(router.Register(sibling)).To(Succeed())
		shift, ctrl := editor.Modifiers{Shift: true}, editor.Modifiers{Ctrl: true}
		editor.SetKeys(&router, shift)
		_, err := router.Route(Event{Type: EventKeyDown, Target: "missing"})
		Expect(err).To(MatchError(ContainSubstring("unknown event target")))
		Expect(router.Route(Event{Type: EventKeyDown, Target: field.id})).To(BeTrue())
		field.onDispatch = func(context *EventContext, event Event) bool {
			Expect(event.Text).To(BeEmpty())
			Expect(editor.Keys(context)).To(Equal(shift))
			Expect(router.Route(Event{Type: EventKeyDown, Target: sibling.id})).To(BeTrue())
			editor.SetKeys(&router, ctrl)
			Expect(router.Route(Event{Type: EventKeyDown, Target: sibling.id})).To(BeTrue())
			Expect(editor.Keys(context)).To(Equal(shift))
			return true
		}
		editor.SetKeys(&router, shift)
		Expect(router.Route(Event{Type: EventKeyDown, Target: field.id, Key: "Left"})).To(BeTrue())
		Expect(router.Route(Event{Type: EventKeyDown, Target: sibling.id})).To(BeTrue())
		Expect(field.keys).To(Equal([]editor.Modifiers{{}, shift}))
		Expect(sibling.keys).To(Equal([]editor.Modifiers{other, {}, ctrl, {}}))
	})

	It("routes a nested selection to its original owner without sibling hit-testing or translating twice", func() {
		root := &editorRouteElement{}
		root.id = "root"
		spaced := NewSpaced(field, Edges{Top: 3, Left: 5}, Edges{Top: 7, Left: 11})
		_, err := spaced.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		root.onDispatch = func(context *EventContext, event Event) bool {
			if event.Pointer.X >= 90 {
				return context.HandleEvent(sibling, event)
			}
			event.Pointer.X -= 40
			event.Pointer.Y -= 20
			event.Target = field.id
			return context.HandleEvent(spaced, event)
		}
		for _, element := range []Element{root, spaced, sibling} {
			Expect(router.Register(element)).To(Succeed())
		}
		Expect(router.Route(Event{Type: EventPointerMove, Target: root.id, Pointer: Point{X: 95}})).To(BeTrue())
		Expect(sibling.metadata.Hover).To(BeTrue())
		shift := editor.Modifiers{Shift: true}
		editor.SetKeys(&router, shift)
		Expect(router.Route(Event{Type: EventPointerDown, Target: root.id, Pointer: Point{X: 61, Y: 34}})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerMove, Target: root.id, Pointer: Point{X: 99, Y: 25}})).To(BeTrue())
		Expect(sibling.metadata.Hover).To(BeFalse())
		Expect(field.metadata.Hover).To(BeFalse())
		Expect(router.Route(Event{Type: EventPointerUp, Target: sibling.id, Pointer: Point{X: 103, Y: 26}})).To(BeTrue())
		Expect(field.metadata.Active).To(BeFalse())
		Expect(field.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: field.id, Pointer: Point{X: 5, Y: 4}},
			{Type: EventPointerMove, Target: field.id, Pointer: Point{X: 43, Y: -5}},
			{Type: EventPointerUp, Target: field.id, Pointer: Point{X: 47, Y: -4}},
		}))
		Expect(field.keys).To(Equal([]editor.Modifiers{shift, {}, {}}))
		Expect(root.events).To(HaveLen(2))
		Expect(sibling.events).To(HaveLen(1))
		Expect(router.Route(Event{Type: EventPointerMove, Target: root.id, Pointer: Point{X: 99}})).To(BeTrue())
		Expect(sibling.metadata.Hover).To(BeTrue())
	})

	It("preserves a replacement capture started while forwarding a down", func() {
		parent := &editorRouteElement{}
		parent.id = "parent"
		parent.onDispatch = func(context *EventContext, event Event) bool {
			if event.Type != EventPointerDown {
				return false
			}
			event.Target = field.id
			return context.HandleEvent(field, event)
		}
		for _, element := range []Element{parent, field, sibling} {
			Expect(router.Register(element)).To(Succeed())
		}
		parent.onDeactivate = func() {
			Expect(router.Route(Event{Type: EventPointerDown, Target: sibling.id})).To(BeTrue())
		}

		Expect(router.Route(Event{Type: EventPointerDown, Target: parent.id})).To(BeFalse())
		Expect(router.Route(Event{Type: EventPointerUp, Target: field.id})).To(BeTrue())
		Expect(field.events).To(BeEmpty())
		Expect(sibling.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: sibling.id},
			{Type: EventPointerUp, Target: sibling.id},
		}))
		Expect(sibling.metadata.Active).To(BeFalse())
	})

	It("drops an ordinary release when deactivation starts a replacement capture", func() {
		for _, element := range []Element{field, sibling} {
			Expect(router.Register(element)).To(Succeed())
		}
		field.onDispatch = func(*EventContext, Event) bool { return true }
		field.onDeactivate = func() {
			Expect(router.Route(Event{Type: EventPointerDown, Target: sibling.id})).To(BeTrue())
		}

		Expect(router.Route(Event{Type: EventPointerDown, Target: field.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerUp, Target: field.id})).To(BeFalse())
		Expect(field.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: field.id},
			{Type: EventPointerCancel, Target: field.id},
		}))
		Expect(sibling.metadata.Active).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerUp, Target: field.id})).To(BeTrue())
		Expect(sibling.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: sibling.id},
			{Type: EventPointerUp, Target: sibling.id},
		}))
	})

	It("does not cancel a replacement capture on the same owner", func() {
		Expect(router.Register(field)).To(Succeed())
		down := Event{Type: EventPointerDown, Target: field.id}
		Expect(router.Route(down)).To(BeTrue())
		field.onDeactivate = func() {
			field.onDeactivate = nil
			Expect(router.Route(down)).To(BeTrue())
		}

		router.CancelPointer()
		Expect(field.metadata.Active).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerUp, Target: sibling.id})).To(BeTrue())
		Expect(field.events).To(Equal([]Event{down, down, {Type: EventPointerUp, Target: field.id}}))
	})

	DescribeTable("ends capture when the gesture becomes invalid", func(invalidate func(*Router, ID)) {
		for _, element := range []Element{field, sibling} {
			Expect(router.Register(element)).To(Succeed())
		}
		Expect(router.Route(Event{Type: EventPointerDown, Target: field.id})).To(BeTrue())
		invalidate(&router, field.id)
		Expect(router.Route(Event{Type: EventPointerUp, Target: sibling.id})).To(BeFalse())
		Expect(router.Route(Event{Type: EventPointerMove, Target: sibling.id})).To(BeTrue())
		Expect(field.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: field.id},
			{Type: EventPointerCancel, Target: field.id},
		}))
		Expect(field.metadata.Active).To(BeFalse())
		Expect(sibling.events).To(Equal([]Event{{Type: EventPointerMove, Target: sibling.id}}))
	},
		Entry("on pointer cancel", func(router *Router, id ID) {
			Expect(router.Route(Event{Type: EventPointerCancel})).To(BeTrue())
		}),
		Entry("on disable", func(router *Router, id ID) { Expect(router.SetDisabled(id, true)).To(Succeed()) }),
		Entry("on eligibility loss", func(router *Router, id ID) {
			changed, canceled := router.ReconcileInput(func(candidate ID) bool { return candidate != id })
			Expect(changed).To(BeTrue())
			Expect(canceled).To(BeTrue())
		}),
	)

	It("does not deliver an expired capture's release to its reentrant replacement", func() {
		for _, element := range []Element{field, sibling} {
			Expect(router.Register(element)).To(Succeed())
		}
		current := true
		field.onDispatch = func(context *EventContext, event Event) bool {
			switch event.Type {
			case EventPointerDown:
				editor.Capture(context).Current = func() bool { return current }
			case EventPointerCancel:
				Expect(router.Route(Event{Type: EventPointerDown, Target: sibling.id})).To(BeTrue())
			}
			return true
		}
		Expect(router.Route(Event{Type: EventPointerDown, Target: field.id})).To(BeTrue())
		current = false
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(router.Route(Event{Type: EventPointerUp, Target: sibling.id})).To(BeFalse())
		Expect(sibling.events).To(Equal([]Event{{Type: EventPointerDown, Target: sibling.id}}))
		Expect(sibling.metadata.Active).To(BeTrue())
		Expect(editor.CapturedCursor(&router)).NotTo(BeZero())
		Expect(router.Route(Event{Type: EventPointerUp, Target: field.id})).To(BeTrue())
		Expect(sibling.events).To(HaveLen(2))
		Expect(sibling.events[1].Type).To(Equal(EventPointerUp))
	})

	It("does not capture for controls or from a non-down callback", func() {
		control := &routingStateElement{id: "control"}
		for _, element := range []Element{field, sibling, control} {
			Expect(router.Register(element)).To(Succeed())
		}
		field.onDispatch = func(context *EventContext, event Event) bool {
			if event.Type == EventKeyDown {
				editor.Capture(context)
			}
			return true
		}
		Expect(router.Route(Event{Type: EventPointerDown, Target: control.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerMove, Target: sibling.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerUp, Target: sibling.id})).To(BeFalse())
		Expect(control.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: control.id},
			{Type: EventPointerCancel, Target: control.id},
		}))
		Expect(router.Route(Event{Type: EventKeyDown, Target: field.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerDown, Target: field.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerMove, Target: sibling.id})).To(BeTrue())
		Expect(sibling.events).To(HaveLen(2))
	})

	It("ignores capture from a rejected down or a context retained after its handler returned", func() {
		for _, element := range []Element{field, sibling} {
			Expect(router.Register(element)).To(Succeed())
		}
		var stale *EventContext
		field.onDispatch = func(context *EventContext, event Event) bool {
			if event.Type == EventPointerDown {
				stale = context
				editor.Capture(context)
			}
			return false
		}
		Expect(router.Route(Event{Type: EventPointerDown, Target: field.id})).To(BeFalse())
		Expect(router.Route(Event{Type: EventPointerUp, Target: sibling.id})).To(BeFalse())
		field.onDispatch = func(context *EventContext, event Event) bool {
			stale = context
			return true
		}
		Expect(router.Route(Event{Type: EventPointerDown, Target: field.id})).To(BeTrue())
		editor.Capture(stale)
		Expect(router.Route(Event{Type: EventPointerMove, Target: sibling.id})).To(BeTrue())
		Expect(sibling.events).To(Equal([]Event{{Type: EventPointerMove, Target: sibling.id}}))
	})

	DescribeTable("does not retarget an old release to a capture started by a cancellation callback", func(capture bool) {
		for _, element := range []Element{field, sibling} {
			Expect(router.Register(element)).To(Succeed())
		}
		field.onDispatch = func(context *EventContext, event Event) bool {
			switch event.Type {
			case EventPointerDown:
				if capture {
					editor.Capture(context)
				}
			case EventPointerCancel:
				Expect(router.Route(Event{Type: EventPointerDown, Target: sibling.id})).To(BeTrue())
			}
			return true
		}
		Expect(router.Route(Event{Type: EventPointerDown, Target: field.id})).To(BeTrue())
		field.metadata.Disabled = true
		Expect(router.Route(Event{Type: EventPointerUp, Target: sibling.id})).To(BeFalse())
		Expect(sibling.metadata.Active).To(BeTrue())
		Expect(sibling.events).To(Equal([]Event{{Type: EventPointerDown, Target: sibling.id}}))
		Expect(router.Route(Event{Type: EventPointerUp, Target: field.id})).To(BeTrue())
		Expect(sibling.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: sibling.id},
			{Type: EventPointerUp, Target: sibling.id},
		}))
	},
		Entry("after a captured press", true),
		Entry("after an ordinary press", false),
	)
})
