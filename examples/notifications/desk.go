package main

import (
	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui/widget"
)

const noAction = "Action: not invoked"

type notificationHandle interface {
	Replace(weld.Notification) error
	Dismiss() error
}

type phase uint8

const (
	idle phase = iota
	pending
	accepted
	dismissing
	ownerClosed
)

// A delivery gives callbacks an identity that changes on a successful
// replacement. Rejected requests and late callbacks cannot claim it.
type delivery struct {
	replacement bool
}

// Widget activations, close requests and notification callbacks all run on
// the owner UI thread. No worker, timer, or startup code sends notifications.
type dispatchDesk struct {
	notify  func(weld.Notification) (notificationHandle, error)
	handle  notificationHandle
	current *delivery
	phase   phase

	includeAction bool
	actionOption  *widget.Button
	status        *widget.Label
	actionResult  *widget.Label
	sendButton    *widget.Button
	replaceButton *widget.Button
	dismissButton *widget.Button
}

func (d *dispatchDesk) toggleAction() {
	if d.phase == ownerClosed {
		return
	}
	d.includeAction = !d.includeAction
	if d.includeAction {
		d.actionOption.SetText("Include an action: yes")
	} else {
		d.actionOption.SetText("Include an action: no")
	}
}

func (d *dispatchDesk) send() {
	if d.phase != idle || d.notify == nil {
		return
	}
	next := new(delivery)
	handle, err := d.notify(d.notification(next))
	if err != nil {
		d.show(idle, "Send rejected before queuing.")
		return
	}
	d.handle = handle
	d.current = next
	d.actionResult.SetText(noAction)
	d.show(pending, "Send queued — waiting for the service.")
}

func (d *dispatchDesk) replace() {
	if d.phase != accepted {
		return
	}
	next := new(delivery{replacement: true})
	if err := d.handle.Replace(d.notification(next)); err != nil {
		// An immediate refusal does not install the new callbacks.
		d.show(accepted, "Replacement rejected before queuing.")
		return
	}
	d.current = next
	d.actionResult.SetText(noAction)
	d.show(pending, "Replacement queued — waiting for the service.")
}

func (d *dispatchDesk) dismiss() {
	if d.phase != pending && d.phase != accepted {
		return
	}
	if err := d.handle.Dismiss(); err != nil {
		d.show(d.phase, "Dismiss rejected before queuing.")
		return
	}
	d.show(dismissing, "Dismiss queued — waiting for closure.")
}

func (d *dispatchDesk) notification(item *delivery) weld.Notification {
	n := weld.Notification{
		Title:   "Sample parcel: Ready to ship",
		Message: "The demo parcel has been packed.",
		OnEvent: func(event weld.NotificationEvent) { d.onEvent(item, event.Status) },
	}
	if item.replacement {
		n.Title = "Sample parcel: In transit"
		n.Message = "The demo parcel has left the depot."
	}
	if d.includeAction {
		n.Actions = []weld.NotificationAction{{
			Label: "Mark reviewed",
			Execute: func() {
				if d.current == item && d.phase == accepted {
					d.actionResult.SetText("Action: marked reviewed")
				}
			},
		}}
	}
	return n
}

func (d *dispatchDesk) onEvent(item *delivery, status weld.NotificationStatus) {
	if d.current != item {
		return
	}
	switch status {
	case weld.NotificationAccepted:
		if d.phase == pending {
			d.show(accepted, "Service accepted — display is not guaranteed.")
		}
	case weld.NotificationClosed:
		d.handle, d.current = nil, nil
		d.show(idle, "Notification closed.")
	case weld.NotificationFailed:
		d.handle, d.current = nil, nil
		// Do not echo service errors: their details may include private data.
		d.show(idle, "Notification failed — check desktop support.")
	}
}

func (d *dispatchDesk) invalidateOwner() {
	d.phase = ownerClosed
	d.handle, d.current, d.notify = nil, nil, nil
}

func (d *dispatchDesk) show(next phase, status string) {
	d.phase = next
	d.status.SetText(status)
	for _, control := range [...]struct {
		button  *widget.Button
		enabled bool
	}{
		{d.sendButton, next == idle},
		{d.replaceButton, next == accepted},
		{d.dismissButton, next == pending || next == accepted},
	} {
		state := control.button.StateMetadata()
		state.Disabled = !control.enabled
		control.button.SetStateMetadata(state)
	}
}
