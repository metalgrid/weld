package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type routingStateElement struct {
	recordingElement
	metadata StateMetadata
	onEvent  func(Event)
}

func (e *routingStateElement) HandleEvent(context *EventContext, event Event) bool {
	if e.onEvent != nil {
		e.onEvent(event)
	}
	return e.recordingElement.HandleEvent(context, event)
}

func (e *routingStateElement) StateMetadata() StateMetadata            { return e.metadata }
func (e *routingStateElement) SetStateMetadata(metadata StateMetadata) { e.metadata = metadata }

var _ = Describe("Router interaction state", func() {
	It("stops input before notifying the press owner and clears focus and hover", func() {
		var router Router
		button := &routingStateElement{id: "button"}
		Expect(router.Register(button)).To(Succeed())
		Expect(router.Focus(button.id)).To(Succeed())
		Expect(router.Route(Event{Type: EventPointerMove, Target: button.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerDown, Target: button.id})).To(BeTrue())

		var cancellations int
		button.onEvent = func(event Event) {
			Expect(event.Type).To(Equal(EventPointerCancel))
			cancellations++
			Expect(router.Focus(button.id)).NotTo(Succeed())
			Expect(router.Route(Event{Type: EventPointerMove, Target: button.id})).To(BeFalse())
		}
		router.Stop()
		router.Stop()
		Expect(cancellations).To(Equal(1))
		Expect(router.Focused()).To(BeEmpty())
		Expect(button.metadata).To(BeZero())
		Expect(router.Route(Event{Type: EventKeyDown, Target: button.id})).To(BeFalse())
	})
	It("clears hover through nested spacing wrappers without suppressing an unrelated owned element", func() {
		var router Router
		button := &routingStateElement{id: "button"}
		wrapped := NewSpaced(NewSpaced(button, Edges{}, Edges{}), Edges{}, Edges{})
		Expect(router.Register(wrapped)).To(Succeed())
		Expect(router.Route(Event{Type: EventPointerMove, Target: button.id})).To(BeTrue())
		Expect(button.metadata.Hover).To(BeTrue())

		eligible := func(id ID) bool { return id != button.id }
		changed, _ := router.ReconcileInput(eligible)
		Expect(changed).To(BeTrue())
		Expect(button.metadata.Hover).To(BeFalse())

		owned := &routingStateElement{id: button.id}
		context := EventContext{router: &router}
		Expect(context.HandleEvent(owned, Event{Type: EventPointerMove, Target: owned.id})).To(BeTrue())
		changed, _ = router.ReconcileInput(eligible)
		Expect(changed).To(BeFalse())
		Expect(owned.metadata.Hover).To(BeTrue())
	})
	It("keeps an eligible gesture while clearing unrelated stale focus and hover", func() {
		var router Router
		button := &routingStateElement{id: "button"}
		editor := &textIntentElement{mode: TextInputText}
		editor.id = "editor"
		Expect(router.Register(button)).To(Succeed())
		Expect(router.Register(editor)).To(Succeed())
		Expect(router.Focus(editor.id)).To(Succeed())
		Expect(router.Route(Event{Type: EventPointerDown, Target: button.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerMove, Target: editor.id})).To(BeTrue())

		eligible := func(id ID) bool { return id != editor.id }
		changed, canceled := router.ReconcileInput(eligible)
		Expect(changed).To(BeTrue())
		Expect(canceled).To(BeFalse())
		Expect(editor.metadata.Hover).To(BeFalse())
		Expect(router.Focused()).To(Equal(editor.id))

		changed, canceled = router.ReconcileInput(eligible)
		Expect(changed).To(BeTrue())
		Expect(canceled).To(BeFalse())
		Expect(router.Focused()).To(BeEmpty())
		Expect(router.TextInput()).To(BeZero())
		Expect(editor.metadata.Disabled).To(BeFalse())
		Expect(button.metadata.Active).To(BeTrue())
		Expect(router.Focus(editor.id)).NotTo(Succeed())
		Expect(router.Route(Event{Type: EventTextInput, Target: editor.id, Text: "ignored"})).To(BeFalse())
		Expect(router.Route(Event{Type: EventPointerUp, Target: button.id})).To(BeTrue())
	})
	It("tracks hover, focus, and active transitions", func() {
		router := Router{}
		first := &routingStateElement{id: ID("first")}
		second := &routingStateElement{id: ID("second")}
		Expect(router.Register(first)).To(Succeed())
		Expect(router.Register(second)).To(Succeed())

		_, err := router.Route(Event{Type: EventPointerMove, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Hover).To(BeTrue())
		_, err = router.Route(Event{Type: EventPointerDown, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Active).To(BeTrue())
		_, err = router.Route(Event{Type: EventPointerUp, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Active).To(BeFalse())

		Expect(router.Focus(first.id)).To(Succeed())
		Expect(first.metadata.Focus).To(BeTrue())
		Expect(router.Focus(second.id)).To(Succeed())
		Expect(first.metadata.Focus).To(BeFalse())
		Expect(second.metadata.Focus).To(BeTrue())

		_, err = router.Route(Event{Type: EventPointerMove, Target: second.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Hover).To(BeFalse())
		Expect(second.metadata.Hover).To(BeTrue())
	})

	It("cancels the press and hover without clearing logical focus or delivering a release", func() {
		var router Router
		pressed := &routingStateElement{id: "pressed"}
		hovered := &routingStateElement{id: "hovered"}
		editor := &textIntentElement{mode: TextInputText}
		editor.id = "editor"
		for _, element := range []Element{pressed, hovered, editor} {
			Expect(router.Register(element)).To(Succeed())
		}
		Expect(router.Focus(editor.id)).To(Succeed())
		Expect(router.Route(Event{Type: EventPointerDown, Target: pressed.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerMove, Target: hovered.id})).To(BeTrue())
		Expect(pressed.metadata.Active).To(BeTrue())
		Expect(hovered.metadata.Hover).To(BeTrue())

		Expect(router.Route(Event{Type: EventPointerCancel})).To(BeTrue())
		router.CancelPointer()
		Expect(pressed.metadata.Active).To(BeFalse())
		Expect(hovered.metadata.Hover).To(BeFalse())
		Expect(router.Focused()).To(Equal(editor.id))
		Expect(editor.metadata.Focus).To(BeTrue())
		Expect(router.TextInput()).To(Equal(TextInputIntent{Owner: editor.id, Mode: TextInputText}))
		Expect(router.Route(Event{Type: EventTextInput, Text: "a"})).To(BeTrue())

		Expect(router.Route(Event{Type: EventPointerMove, Target: hovered.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerUp, Target: pressed.id})).To(BeFalse())
		Expect(router.Route(Event{Type: EventPointerUp, Target: hovered.id})).To(BeFalse())
		Expect(pressed.events).To(Equal([]Event{
			{Type: EventPointerDown, Target: pressed.id},
			{Type: EventPointerCancel, Target: pressed.id},
		}))
		Expect(hovered.events).To(HaveLen(2))
		Expect(hovered.metadata.Hover).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerDown, Target: hovered.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerUp, Target: hovered.id})).To(BeTrue())
	})

	It("suppresses events while an element is disabled", func() {
		router := Router{}
		element := &routingStateElement{id: ID("button")}
		Expect(router.Register(element)).To(Succeed())
		Expect(router.SetDisabled(element.id, true)).To(Succeed())
		Expect(element.metadata.Disabled).To(BeTrue())

		handled, err := router.Route(Event{Type: EventPointerDown, Target: element.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeFalse())
		Expect(element.events).To(BeEmpty())

		Expect(router.SetDisabled(element.id, false)).To(Succeed())
		handled, err = router.Route(Event{Type: EventPointerDown, Target: element.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(element.events).To(HaveLen(1))
	})

	It("clears focus metadata and rejects disabled focus targets", func() {
		router := Router{}
		element := &routingStateElement{id: ID("button")}
		Expect(router.Register(element)).To(Succeed())
		Expect(router.Focus(element.id)).To(Succeed())
		Expect(router.SetDisabled(element.id, true)).To(Succeed())
		Expect(router.Focused()).To(BeEmpty())
		Expect(element.metadata.Focus).To(BeFalse())
		Expect(router.Focus(element.id)).To(MatchError(ContainSubstring("cannot focus disabled element")))
	})

	It("clears pointer state when events are suppressed or unrouted", func() {
		router := Router{}
		first := &routingStateElement{id: ID("first")}
		second := &routingStateElement{id: ID("second")}
		Expect(router.Register(first)).To(Succeed())
		Expect(router.Register(second)).To(Succeed())
		_, err := router.Route(Event{Type: EventPointerDown, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(router.SetDisabled(second.id, true)).To(Succeed())
		_, err = router.Route(Event{Type: EventPointerMove, Target: second.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Hover).To(BeFalse())
		_, err = router.Route(Event{Type: EventPointerUp})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Active).To(BeFalse())
		Expect(second.events).To(BeEmpty())
	})

	It("delivers direct cancellation to a disabled element and clears only pointer metadata", func() {
		element := &routingStateElement{id: "button", metadata: StateMetadata{
			Active: true, Hover: true, Focus: true, Disabled: true,
		}}
		context := &EventContext{}
		event := Event{Type: EventPointerCancel, Target: element.id}
		Expect(context.HandleEvent(element, event)).To(BeTrue())
		Expect(element.metadata).To(Equal(StateMetadata{Focus: true, Disabled: true}))
		Expect(element.events).To(Equal([]Event{event}))
	})

	It("does not cancel a fresh press started by a release callback", func() {
		var router Router
		first := &routingStateElement{id: "first", onEvent: func(event Event) {
			if event.Type == EventPointerUp {
				Expect(router.Route(Event{Type: EventPointerDown, Target: "second"})).To(BeTrue())
			}
		}}
		second := &routingStateElement{id: "second"}
		Expect(router.Register(first)).To(Succeed())
		Expect(router.Register(second)).To(Succeed())
		Expect(router.Route(Event{Type: EventPointerDown, Target: first.id})).To(BeTrue())
		Expect(router.Route(Event{Type: EventPointerUp, Target: first.id})).To(BeTrue())
		Expect(first.metadata.Active).To(BeFalse())
		Expect(second.metadata.Active).To(BeTrue())
		Expect(first.events).To(HaveLen(2))
		Expect(first.events[1].Type).To(Equal(EventPointerUp))
		Expect(router.Route(Event{Type: EventPointerUp, Target: second.id})).To(BeTrue())
	})

	It("consumes the release after a pointer down with no target", func() {
		var router Router
		control := &routingStateElement{id: "control"}
		Expect(router.Register(control)).To(Succeed())
		Expect(router.Route(Event{Type: EventPointerDown})).To(BeFalse())
		up := Event{Type: EventPointerUp, Target: control.id}
		Expect(router.Route(up)).To(BeFalse())
		Expect(control.events).To(BeEmpty())
		Expect(router.Route(up)).To(BeTrue())
		Expect(control.events).To(Equal([]Event{up}))
	})

	It("clears direct pointer state before suppressing a disabled element", func() {
		element := &routingStateElement{id: ID("button"), metadata: StateMetadata{Active: true, Disabled: true}}
		context := &EventContext{}
		handled := context.handleEvent(element, Event{Type: EventPointerUp, Target: element.id})
		Expect(handled).To(BeFalse())
		Expect(element.metadata.Active).To(BeFalse())
		Expect(element.events).To(BeEmpty())
	})
})
