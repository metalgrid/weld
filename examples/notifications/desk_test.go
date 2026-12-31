package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

func TestDispatchDeskRoutesExplicitActions(t *testing.T) {
	s := newDeskFixture(t)
	s.expectStatus("Ready — nothing sent.")
	s.expectEnabled("send", "action-option")
	if len(s.transport.sends) != 0 {
		t.Fatal("building and painting the UI sent a notification")
	}

	s.click("action-option")
	s.expectText("Include an action: yes")
	if len(s.transport.sends) != 0 {
		t.Fatal("choosing action options sent a notification")
	}
	s.click("send")
	s.click("send") // Disabled after the first activation.
	s.click("replace")
	if len(s.transport.sends) != 1 || len(s.transport.replacements) != 0 {
		t.Fatal("pending send allowed another send or an early replacement")
	}
	first := s.transport.sends[0]
	if first.Title != "Sample parcel: Ready to ship" || len(first.Actions) != 1 {
		t.Fatalf("unexpected first notification: %+v", first)
	}
	s.expectStatus("Send queued — waiting for the service.")
	s.expectEnabled("dismiss", "action-option")
	first.OnEvent(weld.NotificationEvent{Status: weld.NotificationAccepted})
	s.expectStatus("Service accepted — display is not guaranteed.")
	s.expectEnabled("replace", "dismiss", "action-option")

	s.click("replace")
	if len(s.transport.sends) != 1 || len(s.transport.replacements) != 1 {
		t.Fatal("replacement did not use the original handle")
	}
	second := s.transport.replacements[0]
	if second.Title != "Sample parcel: In transit" || len(second.Actions) != 1 {
		t.Fatalf("unexpected replacement: %+v", second)
	}
	first.Actions[0].Execute()
	first.OnEvent(weld.NotificationEvent{Status: weld.NotificationClosed})
	s.expectStatus("Replacement queued — waiting for the service.")
	s.expectText(noAction)
	second.OnEvent(weld.NotificationEvent{Status: weld.NotificationAccepted})
	first.Actions[0].Execute()
	s.expectText(noAction)
	second.Actions[0].Execute()
	s.expectText("Action: marked reviewed")
	if len(s.transport.sends) != 1 || len(s.transport.replacements) != 1 {
		t.Fatal("activating an action submitted a notification")
	}
	second.OnEvent(weld.NotificationEvent{Status: weld.NotificationClosed})
	s.expectStatus("Notification closed.")
	s.expectEnabled("send", "action-option")
}

func TestDispatchDeskDismissesWhilePending(t *testing.T) {
	s := newDeskFixture(t)
	s.click("send")
	s.click("dismiss")
	s.click("dismiss")
	s.click("send")
	if len(s.transport.sends) != 1 || s.transport.dismisses != 1 {
		t.Fatal("dismiss was not submitted exactly once while pending")
	}
	n := s.transport.sends[0]
	if len(n.Actions) != 0 {
		t.Fatal("notification included actions by default")
	}
	n.OnEvent(weld.NotificationEvent{Status: weld.NotificationAccepted})
	s.expectStatus("Dismiss queued — waiting for closure.")
	s.expectEnabled("action-option")
	n.OnEvent(weld.NotificationEvent{Status: weld.NotificationClosed})
	s.expectEnabled("send", "action-option")
	s.click("send")
	n.OnEvent(weld.NotificationEvent{Status: weld.NotificationFailed})
	s.expectStatus("Send queued — waiting for the service.")
}

func TestDispatchDeskSeparatesImmediateRefusalsFromServiceFailure(t *testing.T) {
	s := newDeskFixture(t)
	privateError := errors.New("private notification service diagnostics")
	s.transport.sendErr = privateError
	s.click("send")
	s.expectStatus("Send rejected before queuing.")
	s.expectEnabled("send", "action-option")
	s.transport.sendErr = nil
	s.click("action-option")
	s.click("send")
	n := s.transport.sends[1]
	n.OnEvent(weld.NotificationEvent{Status: weld.NotificationAccepted})

	s.transport.replaceErr = privateError
	s.click("replace")
	s.expectStatus("Replacement rejected before queuing.")
	s.expectEnabled("replace", "dismiss", "action-option")
	refused := s.transport.replacements[0]
	refused.OnEvent(weld.NotificationEvent{Status: weld.NotificationFailed})
	refused.Actions[0].Execute()
	s.expectStatus("Replacement rejected before queuing.")
	s.expectText(noAction)
	n.Actions[0].Execute()
	s.expectText("Action: marked reviewed")

	s.transport.dismissErr = privateError
	s.click("dismiss")
	s.expectStatus("Dismiss rejected before queuing.")
	s.expectEnabled("replace", "dismiss", "action-option")
	s.transport.replaceErr = nil
	s.click("replace")
	s.expectStatus("Replacement queued — waiting for the service.")
	s.transport.replacements[1].OnEvent(weld.NotificationEvent{Status: weld.NotificationFailed, Err: privateError})
	s.expectStatus("Notification failed — check desktop support.")
	s.expectEnabled("send", "action-option")
	if len(s.transport.sends) != 2 || s.desk.handle != nil {
		t.Fatal("failure retried the notification or retained the retired handle")
	}
}

func TestDispatchDeskInvalidatesCallbacksOnWindowClose(t *testing.T) {
	s := newDeskFixture(t)
	s.click("action-option")
	s.click("send")
	n := s.transport.sends[0]
	n.OnEvent(weld.NotificationEvent{Status: weld.NotificationAccepted})
	if decision := s.desk.options().OnCloseRequest(nil); decision != weld.CloseAccept {
		t.Fatalf("window close decision: %v", decision)
	}
	n.Actions[0].Execute()
	n.OnEvent(weld.NotificationEvent{Status: weld.NotificationFailed})
	s.desk.send()
	s.desk.replace()
	s.desk.dismiss()
	s.expectStatus("Service accepted — display is not guaranteed.")
	s.expectText(noAction)
	if s.desk.handle != nil || len(s.transport.sends) != 1 || len(s.transport.replacements) != 0 || s.transport.dismisses != 0 {
		t.Fatal("window closure retained its handle or attempted to call the service")
	}
}

type fakeNotifications struct {
	sends        []weld.Notification
	replacements []weld.Notification
	dismisses    int
	sendErr      error
	replaceErr   error
	dismissErr   error
}

func (f *fakeNotifications) notify(n weld.Notification) (notificationHandle, error) {
	f.sends = append(f.sends, n)
	if f.sendErr != nil {
		return nil, f.sendErr
	}
	return f, nil
}

func (f *fakeNotifications) Replace(n weld.Notification) error {
	f.replacements = append(f.replacements, n)
	return f.replaceErr
}

func (f *fakeNotifications) Dismiss() error {
	f.dismisses++
	return f.dismissErr
}

type deskFixture struct {
	t         *testing.T
	desk      dispatchDesk
	transport fakeNotifications
	root      ui.Element
	router    ui.Router
}

func newDeskFixture(t *testing.T) *deskFixture {
	t.Helper()
	s := &deskFixture{t: t}
	var err error
	s.root, err = s.desk.build(s.transport.notify)
	if err != nil {
		t.Fatal(err)
	}
	s.register(s.root)
	return s
}

func (s *deskFixture) register(element ui.Element) {
	s.t.Helper()
	if err := s.router.Register(element); err != nil {
		s.t.Fatal(err)
	}
	if parent, ok := element.(ui.InputChildrenProvider); ok {
		parent.InputChildren(func(child ui.Element, visible bool) bool {
			if visible {
				s.register(child)
			}
			return true
		})
	}
}

func (s *deskFixture) click(id ui.ID) {
	s.t.Helper()
	box, ok := s.paint().AccessibilityBounds(id)
	if !ok || box.Width < 80 || box.Height < 30 {
		s.t.Fatalf("%q is missing or clipped: %v", id, box)
	}
	enabled := !s.router.Disabled(id)
	for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
		handled, err := s.router.Route(ui.Event{
			Type: kind, Target: s.root.ID(),
			Pointer: ui.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2},
		})
		if err != nil || handled != enabled {
			s.t.Fatalf("%q event %v: handled = %v, error = %v, want handled = %v", id, kind, handled, err, enabled)
		}
	}
}

func (s *deskFixture) expectEnabled(ids ...ui.ID) {
	s.t.Helper()
	for _, id := range []ui.ID{"action-option", "send", "replace", "dismiss"} {
		if got, want := !s.router.Disabled(id), slices.Contains(ids, id); got != want {
			s.t.Errorf("%q enabled = %v, want %v", id, got, want)
		}
	}
}

func (s *deskFixture) expectStatus(status string) {
	s.t.Helper()
	if !s.paints(status, ui.Color{R: 255, G: 206, B: 122, A: 255}) {
		s.t.Errorf("status did not paint %q in the embedded CSS accent", status)
	}
}

func (s *deskFixture) expectText(text string) {
	s.t.Helper()
	if !s.paints(text, ui.Color{}) {
		s.t.Errorf("UI did not paint %q", text)
	}
}

func (s *deskFixture) paints(text string, color ui.Color) bool {
	return slices.ContainsFunc(s.paint().Commands(), func(command ui.PaintCommand) bool {
		return command.Text == text && (color == (ui.Color{}) || command.Color == color)
	})
}

func (s *deskFixture) paint() *ui.PaintContext {
	s.t.Helper()
	size := ui.Size{Width: windowWidth, Height: windowHeight}
	if _, err := s.root.Layout(nil, ui.Constraints{Min: size, Max: size}); err != nil {
		s.t.Fatal(err)
	}
	frame := ui.NewPaintContext(ui.Point{})
	frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
	frame.EnableAccessibilityBounds()
	s.root.Paint(frame)
	return frame
}
