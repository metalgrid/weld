package weld

import (
	"github.com/metalgrid/weld/internal/notify"
	"strings"
	"testing"
)

func TestNotificationSnapshot(t *testing.T) {
	called := false
	n := Notification{Title: "Parcel", Message: "a\nb", Actions: []NotificationAction{{Label: "Open", Execute: func() { called = true }}}}
	o, err := n.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	n.Actions[0] = NotificationAction{}
	o.Receive(notify.Event{Kind: notify.Action})
	if !called || o.Request.Labels[0] != "Open" {
		t.Fatal("lost original action")
	}
	for _, bad := range []Notification{{}, {Title: "\n"}, {Title: "bad\x00title"}, {Title: "private", Message: "\xff"}, {Title: "x", Message: strings.Repeat("x", 16385)}, n, {Title: "x", Actions: []NotificationAction{{Label: "Open"}}}} {
		if _, err := bad.snapshot(); err == nil {
			t.Fatal("invalid notification accepted")
		}
	}
	var h NotificationHandle
	if h.Dismiss() != ErrNotificationExpired {
		t.Fatal("zero handle is active")
	}
}
