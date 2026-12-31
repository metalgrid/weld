//go:build linux && !android

package notify

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	testNotificationName = "org.freedesktop.Notifications"
	testNotificationPath = dbus.ObjectPath("/org/freedesktop/Notifications")
	testNotificationID   = uint32(37)
	notificationTestWait = 4 * time.Second
)

var _ = Describe("Linux notifications", func() {
	var address string
	var request Request

	BeforeEach(func() {
		address = privateNotificationBus()
		request = Request{AppID: "test-notifications", Title: "News", Message: "A new message", Labels: []string{"Open", "Later"}, Revision: 7}
	})

	It("fails when no notification service owns the name", func() {
		worker := startNotification(request)
		Expect(worker.event(Failed, request.Revision).Err).To(MatchError(ErrUnavailable))
		worker.finished()
	})

	DescribeTable("rejects unsupported content before sending Notify", func(capabilities []string) {
		service := newNotificationService(address, capabilities, 0)
		worker := startNotification(request)
		Expect(worker.event(Failed, request.Revision).Err).To(MatchError(ErrUnsupported))
		worker.finished()
		Expect(service.notices).NotTo(Receive())
	},
		Entry("body but not actions", []string{"body"}),
		Entry("actions but not body", []string{"actions"}),
	)

	It("accepts a title-only notification without optional capabilities", func() {
		service := newNotificationService(address, nil, 0)
		request.Message, request.Labels = "", nil
		worker := startNotification(request)
		notice := service.notice()
		Expect(notice.title).To(Equal(request.Title))
		Expect(notice.body).To(BeEmpty())
		Expect(notice.actions).To(BeEmpty())
		notice.reply <- testNotificationID
		Expect(worker.event(Accepted, request.Revision).Err).NotTo(HaveOccurred())
	})

	It("sends the requested body and labels and handles a server close", func() {
		service := newNotificationService(address, []string{"body", "actions"}, 0)
		worker := startNotification(request)
		notice := service.notice()
		Expect(notice.replaces).To(BeZero())
		keys := notice.keys(request)
		Expect(keys[0]).NotTo(Equal(keys[1]))
		notice.reply <- testNotificationID
		Expect(worker.event(Accepted, request.Revision).Err).NotTo(HaveOccurred())

		service.signal("NotificationClosed", testNotificationID+1, uint32(2))
		Consistently(worker.events, 100*time.Millisecond).ShouldNot(Receive())
		service.signal("NotificationClosed", testNotificationID, uint32(2))
		Expect(worker.event(Closed, request.Revision).Err).NotTo(HaveOccurred())
		worker.finished()
	})

	It("accepts an action signaled before the Notify reply with a zero-based index", func() {
		service := newNotificationService(address, []string{"body", "actions"}, 0)
		worker := startNotification(request)
		notice := service.notice()
		keys := notice.keys(request)
		service.signal("ActionInvoked", testNotificationID, keys[1])
		notice.reply <- testNotificationID

		Expect(worker.event(Accepted, request.Revision).Err).NotTo(HaveOccurred())
		Expect(worker.event(Action, request.Revision).Index).To(Equal(1))
	})

	It("reuses the ID on replacement but invalidates old keys and allows one action per revision", func() {
		service := newNotificationService(address, []string{"body", "actions"}, 0)
		worker := startNotification(request)
		first := service.notice()
		oldKeys := first.keys(request)
		first.reply <- testNotificationID
		worker.event(Accepted, request.Revision)

		service.signal("ActionInvoked", testNotificationID, oldKeys[0])
		Expect(worker.event(Action, request.Revision).Index).To(BeZero())
		service.signal("ActionInvoked", testNotificationID, oldKeys[0])
		service.signal("ActionInvoked", testNotificationID, oldKeys[1])
		Consistently(worker.events, 100*time.Millisecond).ShouldNot(Receive())

		request.Revision++
		request.Title = "Updated news"
		worker.updates <- request
		second := service.notice()
		Expect(second.replaces).To(Equal(testNotificationID))
		newKeys := second.keys(request)
		for _, key := range oldKeys {
			Expect(newKeys).NotTo(ContainElement(key))
		}
		second.reply <- testNotificationID
		worker.event(Accepted, request.Revision)

		service.signal("ActionInvoked", testNotificationID, oldKeys[1])
		service.signal("ActionInvoked", testNotificationID+1, newKeys[1])
		service.signal("ActionInvoked", testNotificationID, newKeys[0])
		Expect(worker.event(Action, request.Revision).Index).To(BeZero())
		service.signal("ActionInvoked", testNotificationID, newKeys[1])
		Consistently(worker.events, 100*time.Millisecond).ShouldNot(Receive())
	})

	It("retires an accepted notification when the name moves to a new owner while the old owner stays connected", func() {
		service := newNotificationService(address, []string{"body", "actions"}, dbus.NameFlagAllowReplacement)
		worker := startNotification(request)
		notice := service.notice()
		keys := notice.keys(request)
		notice.reply <- testNotificationID
		worker.event(Accepted, request.Revision)

		current := newNotificationService(address, []string{"body", "actions"}, dbus.NameFlagReplaceExisting)
		service.signal("ActionInvoked", testNotificationID, keys[0])
		Expect(worker.event(Failed, request.Revision).Err).To(MatchError(ErrUnavailable))
		worker.finished()
		Expect(current.notices).NotTo(Receive())
		Expect(current.withdrawals).NotTo(Receive())
	})

	It("preserves replacement failure when dismissal races withdrawal", func() {
		service := newNotificationService(address, []string{"body", "actions"}, 0)
		gate := make(chan struct{})
		service.delay <- gate
		worker := startNotification(request)
		service.notice().reply <- testNotificationID
		worker.event(Accepted, request.Revision)
		request.Revision++
		worker.updates <- request
		service.notice().reply <- 0
		Eventually(service.withdrawals, notificationTestWait).Should(Receive())
		worker.cancel(ErrDismiss)
		close(gate)
		Expect(worker.event(Failed, request.Revision).Err).To(MatchError(ErrFailed))
		worker.finished()
	})
	It("accepts only the first method reply even if the service replies twice", func() {
		service := newNotificationService(address, []string{"body", "actions"}, 0)
		worker := startNotification(request)
		notice := service.notice()
		// Send a valid reply before the exported method returns a conflicting ID.
		reply := &dbus.Message{Type: dbus.TypeMethodReply, Headers: map[dbus.HeaderField]dbus.Variant{
			dbus.FieldDestination: dbus.MakeVariant(notice.sender),
			dbus.FieldReplySerial: dbus.MakeVariant(notice.serial),
			dbus.FieldSignature:   dbus.MakeVariant(dbus.SignatureOf(testNotificationID)),
		}, Body: []any{testNotificationID}}
		Expect(service.conn.Send(reply, nil).Err).NotTo(HaveOccurred())
		worker.event(Accepted, request.Revision)
		notice.reply <- testNotificationID + 1
		service.signal("ActionInvoked", testNotificationID, notice.actions[0])
		worker.event(Action, request.Revision)
		worker.cancel(ErrDismiss)
		Eventually(service.withdrawals, notificationTestWait).Should(Receive(Equal(testNotificationID)))
		worker.event(Closed, request.Revision)
		worker.finished()
	})
	It("bounds a stalled Notify RPC to two seconds", func() {
		service := newNotificationService(address, []string{"body", "actions"}, 0)
		worker := startNotification(request)
		notice := service.notice()
		Expect(worker.event(Failed, request.Revision).Err).To(MatchError(ErrTimeout))
		Expect(time.Since(notice.received)).To(BeNumerically(">=", 1800*time.Millisecond))
		worker.finished()
	})

	DescribeTable("withdraws the known ID on cancellation", func(cause error, reject bool) {
		service := newNotificationService(address, []string{"body", "actions"}, 0)
		worker := startNotification(request)
		service.notice().reply <- testNotificationID
		worker.event(Accepted, request.Revision)

		if reject {
			service.closeErrors <- dbus.MakeFailedError(os.ErrPermission)
		}
		worker.cancel(cause)
		var withdrawnID uint32
		Eventually(service.withdrawals, notificationTestWait).Should(Receive(&withdrawnID))
		Expect(withdrawnID).To(Equal(testNotificationID))
		if reject {
			Expect(worker.event(Failed, request.Revision).Err).To(HaveOccurred())
		} else if cause != nil {
			Expect(worker.event(Closed, request.Revision).Err).NotTo(HaveOccurred())
		}
		worker.finished()
	},
		Entry("ordinary cancellation has no callback", nil, false),
		Entry("explicit dismissal reports Closed", ErrDismiss, false),
		Entry("explicit dismissal reports Failed if withdrawal fails", ErrDismiss, true),
	)
})

// privateNotificationBus never starts a daemon with the real desktop or bus addresses.
func privateNotificationBus() string {
	GinkgoHelper()
	program, err := exec.LookPath("dbus-run-session")
	if err != nil {
		Skip("dbus-run-session is required for isolated notification tests")
	}
	t := GinkgoT()
	for _, name := range []string{"DISPLAY", "WAYLAND_DISPLAY"} {
		t.Setenv(name, "")
		Expect(os.Unsetenv(name)).To(Succeed())
	}
	missing := "unix:path=" + filepath.Join(t.TempDir(), "no-bus")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", missing)
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", missing)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	DeferCleanup(cancel)
	cmd := exec.CommandContext(ctx, program, "--", "sh", "-c", `printf '%s\n' "$DBUS_SESSION_BUS_ADDRESS"; read -r unused || :`)
	output, err := cmd.StdoutPipe()
	Expect(err).NotTo(HaveOccurred())
	input, err := cmd.StdinPipe()
	Expect(err).NotTo(HaveOccurred())
	Expect(cmd.Start()).To(Succeed())
	DeferCleanup(func() {
		Expect(input.Close()).To(Succeed())
		Expect(cmd.Wait()).To(Succeed())
	})
	line, err := bufio.NewReader(output).ReadString('\n')
	Expect(err).NotTo(HaveOccurred())
	address := strings.TrimSpace(line)
	Expect(address).To(HavePrefix("unix:"))
	Expect(address).NotTo(Equal(missing))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	return address
}

type testNotificationWorker struct {
	updates chan Request
	events  chan Event
	done    chan struct{}
	cancel  context.CancelCauseFunc
}

func startNotification(request Request) testNotificationWorker {
	ctx, cancel := context.WithCancelCause(GinkgoT().Context())
	worker := testNotificationWorker{updates: make(chan Request, 1), events: make(chan Event, 16), done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(worker.done)
		Run(ctx, request, worker.updates, func(event Event) { worker.events <- event })
	}()
	DeferCleanup(func() {
		worker.cancel(nil)
		Eventually(worker.done, notificationTestWait).Should(BeClosed())
	})
	return worker
}

func (w testNotificationWorker) event(kind Kind, revision uint64) Event {
	GinkgoHelper()
	var event Event
	Eventually(w.events, notificationTestWait).Should(Receive(&event))
	Expect(event.Kind).To(Equal(kind), "event: %+v", event)
	Expect(event.Revision).To(Equal(revision))
	return event
}

func (w testNotificationWorker) finished() {
	GinkgoHelper()
	Eventually(w.done, notificationTestWait).Should(BeClosed())
	Expect(w.events).NotTo(Receive())
}

type testNotice struct {
	sender           string
	serial           uint32
	replaces         uint32
	app, title, body string
	actions          []string
	received         time.Time
	reply            chan uint32
}

func (n testNotice) keys(request Request) []string {
	GinkgoHelper()
	Expect(n.app).To(Equal(request.AppID))
	Expect(n.title).To(Equal(request.Title))
	Expect(n.body).To(Equal(request.Message))
	Expect(n.actions).To(HaveLen(2 * len(request.Labels)))
	keys := make([]string, len(request.Labels))
	for i, label := range request.Labels {
		keys[i] = n.actions[2*i]
		Expect(keys[i]).NotTo(BeEmpty())
		Expect(n.actions[2*i+1]).To(Equal(label))
	}
	return keys
}

type notificationService struct {
	conn        *dbus.Conn
	notices     chan testNotice
	withdrawals chan uint32
	closeErrors chan *dbus.Error
	delay       chan chan struct{}
}

func newNotificationService(address string, capabilities []string, flags dbus.RequestNameFlags) *notificationService {
	GinkgoHelper()
	conn, err := dbus.Connect(address)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(conn.Close)
	s := &notificationService{
		delay: make(chan chan struct{}, 1), conn: conn, notices: make(chan testNotice, 8), withdrawals: make(chan uint32, 8), closeErrors: make(chan *dbus.Error, 1),
	}
	Expect(conn.ExportMethodTable(map[string]any{
		"GetCapabilities":   func() ([]string, *dbus.Error) { return capabilities, nil },
		"Notify":            s.notify,
		"CloseNotification": s.closeNotification,
	}, testNotificationPath, testNotificationName)).To(Succeed())
	reply, err := conn.RequestName(testNotificationName, flags|dbus.NameFlagDoNotQueue)
	Expect(err).NotTo(HaveOccurred())
	Expect(reply).To(Equal(dbus.RequestNameReplyPrimaryOwner))
	return s
}

func (s *notificationService) notify(sender dbus.Sender, msg dbus.Message, app string, replaces uint32, _, title, body string, actions []string, _ map[string]dbus.Variant, _ int32) (uint32, *dbus.Error) {
	notice := testNotice{sender: string(sender), serial: msg.Serial(), replaces: replaces, app: app, title: title, body: body, actions: actions, received: time.Now(), reply: make(chan uint32, 1)}
	select {
	case s.notices <- notice:
	case <-s.conn.Context().Done():
		return 0, dbus.MakeFailedError(s.conn.Context().Err())
	}
	select {
	case id := <-notice.reply:
		return id, nil
	case <-s.conn.Context().Done():
		return 0, dbus.MakeFailedError(s.conn.Context().Err())
	}
}

func (s *notificationService) closeNotification(id uint32) *dbus.Error {
	select {
	case s.withdrawals <- id:
	case <-s.conn.Context().Done():
		return dbus.MakeFailedError(s.conn.Context().Err())
	}
	select {
	case gate := <-s.delay:
		select {
		case <-gate:
		case <-s.conn.Context().Done():
		}
	default:
	}
	select {
	case err := <-s.closeErrors:
		return err
	default:
		if err := s.conn.Emit(testNotificationPath, testNotificationName+".NotificationClosed", id, uint32(3)); err != nil {
			return dbus.MakeFailedError(err)
		}
		return nil
	}
}

func (s *notificationService) notice() testNotice {
	GinkgoHelper()
	var notice testNotice
	Eventually(s.notices, notificationTestWait).Should(Receive(&notice))
	return notice
}

func (s *notificationService) signal(member string, body ...any) {
	GinkgoHelper()
	Expect(s.conn.Emit(testNotificationPath, testNotificationName+"."+member, body...)).To(Succeed())
}
