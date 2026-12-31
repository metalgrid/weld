//go:build linux && !android

package tray

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Linux tray watcher", func() {
	It("requires both the exact registered item and a host, and handles late and returning owners", func() {
		address := privateTrayBus()
		watcher := newTrayTestWatcher(address, true, false, "@", nil)
		worker := startTrayWatch()
		Consistently(worker.host, 100*time.Millisecond).ShouldNot(Receive())

		watcher.acquire()
		registration := watcher.registration()
		Eventually(watcher.reads, 2*time.Second).Should(Receive())
		Consistently(worker.host, 100*time.Millisecond).ShouldNot(Receive())
		watcher.publishItem(registration)
		Eventually(worker.host, 2*time.Second).Should(Receive(BeTrue()))

		updated := trayWatchConfig("Updated title", 2)
		worker.updates <- updated
		Eventually(func() any { return watcher.title(registration) }, 2*time.Second).Should(Equal(updated.Title))

		watcher.publishHost(false, true)
		Eventually(worker.host, 2*time.Second).Should(Receive(BeFalse()))
		watcher.publishHost(true, false)
		Eventually(worker.host, 2*time.Second).Should(Receive(BeTrue()))

		watcher.release()
		Eventually(worker.host, 2*time.Second).Should(Receive(BeFalse()))
		watcher.acquire()
		Expect(watcher.registration()).To(Equal(registration))
		Eventually(worker.host, 2*time.Second).Should(Receive(BeTrue()))

		worker.cancel()
		Eventually(worker.host, time.Second).Should(Receive(BeFalse()))
		Eventually(worker.done, time.Second).Should(BeClosed())
	})

	It("registers again after explicit removal during the first verification", func() {
		address := privateTrayBus()
		gate := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(gate) })
		DeferCleanup(unblock)
		watcher := newTrayTestWatcher(address, true, true, "", gate)
		watcher.acquire()
		worker := startTrayWatch()
		first := watcher.registration()
		Eventually(watcher.reads, 2*time.Second).Should(Receive())
		Expect(watcher.conn.Emit(watcherPath, watcherName+".StatusNotifierItemUnregistered", first.sender+first.path)).To(Succeed())
		unblock()
		Expect(watcher.registration()).To(Equal(first))
		Eventually(worker.host, 2*time.Second).Should(Receive(BeTrue()))
	})

	It("rejects a positive verification reply from a replaced watcher that is still connected", func() {
		address := privateTrayBus()
		gate := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(gate) })
		DeferCleanup(unblock)
		old := newTrayTestWatcher(address, true, true, "", gate)
		old.acquire()
		worker := startTrayWatch()
		old.registration()
		Eventually(old.reads, 2*time.Second).Should(Receive())

		old.release()
		current := newTrayTestWatcher(address, false, true, "", nil)
		current.acquire()
		unblock()
		current.registration()
		Eventually(current.reads, 2*time.Second).Should(Receive())
		Consistently(worker.host, 100*time.Millisecond).ShouldNot(Receive())
		current.publishHost(true, false)
		Eventually(worker.host, 2*time.Second).Should(Receive(BeTrue()))
	})

	It("cancels a worker waiting for a stalled watcher RPC", func() {
		address := privateTrayBus()
		gate := make(chan struct{})
		DeferCleanup(func() { close(gate) })
		watcher := newTrayTestWatcher(address, true, true, "", gate)
		watcher.acquire()
		worker := startTrayWatch()
		watcher.registration()
		Eventually(watcher.reads, 2*time.Second).Should(Receive())

		worker.cancel()
		Eventually(worker.done, 800*time.Millisecond).Should(BeClosed())
		Expect(worker.host).NotTo(Receive())
	})
})

// privateTrayBus waits for a new daemon while keeping inherited desktop and
// D-Bus addresses out of the child process.
func privateTrayBus() string {
	GinkgoHelper()
	program, err := exec.LookPath("dbus-run-session")
	if err != nil {
		Skip("dbus-run-session is required for isolated tray tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	DeferCleanup(cancel)
	cmd := exec.CommandContext(ctx, program, "--", "sh", "-c", `printf '%s\n' "$DBUS_SESSION_BUS_ADDRESS"; read -r unused || :`)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "DBUS_SESSION_BUS_ADDRESS", "DBUS_SYSTEM_BUS_ADDRESS", "DISPLAY", "WAYLAND_DISPLAY":
		default:
			cmd.Env = append(cmd.Env, entry)
		}
	}
	missing := "unix:path=" + filepath.Join(GinkgoT().TempDir(), "no-bus")
	cmd.Env = append(cmd.Env, "DBUS_SESSION_BUS_ADDRESS="+missing, "DBUS_SYSTEM_BUS_ADDRESS="+missing)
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
	GinkgoT().Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	GinkgoT().Setenv("DBUS_SYSTEM_BUS_ADDRESS", missing)
	return address
}

type trayTestWorker struct {
	updates chan *Config
	host    chan bool
	done    chan struct{}
	cancel  context.CancelFunc
}

func startTrayWatch() trayTestWorker {
	ctx, cancel := context.WithCancel(context.Background())
	worker := trayTestWorker{updates: make(chan *Config, 1), host: make(chan bool, 16), done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(worker.done)
		run(ctx, trayWatchConfig("Initial title", 1), worker.updates, func(available bool) {
			worker.host <- available
		}, func(Action) bool { return true })
	}()
	DeferCleanup(func() {
		worker.cancel()
		Eventually(worker.done, 2*time.Second).Should(BeClosed())
	})
	return worker
}

func trayWatchConfig(title string, revision uint32) *Config {
	return &Config{
		ID: "test-tray", Title: title, Width: 1, Height: 1,
		ARGB: []byte{255, 0, 0, 0}, Revision: revision,
		Items: []Item{{ID: OpenID, Label: "Open"}, {ID: QuitID, Label: "Quit"}},
	}
}

type trayRegistration struct {
	sender string
	path   string
}

type trayTestWatcher struct {
	conn      *dbus.Conn
	requests  chan trayRegistration
	reads     chan struct{}
	gate      <-chan struct{}
	separator string

	mu          sync.Mutex
	host        bool
	includeItem bool
	last        trayRegistration
}

func newTrayTestWatcher(address string, host, includeItem bool, separator string, gate <-chan struct{}) *trayTestWatcher {
	GinkgoHelper()
	conn, err := dbus.Connect(address)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(conn.Close)
	watcher := &trayTestWatcher{
		conn: conn, requests: make(chan trayRegistration, 16), reads: make(chan struct{}, 16),
		host: host, includeItem: includeItem, separator: separator, gate: gate,
	}
	Expect(conn.ExportMethodTable(map[string]any{"RegisterStatusNotifierItem": watcher.register}, watcherPath, watcherName)).To(Succeed())
	Expect(conn.ExportMethodTable(map[string]any{"GetAll": watcher.getAll}, watcherPath, watchProperties)).To(Succeed())
	return watcher
}

func (w *trayTestWatcher) register(sender dbus.Sender, path string) *dbus.Error {
	registration := trayRegistration{sender: string(sender), path: path}
	w.mu.Lock()
	w.last = registration
	w.mu.Unlock()
	w.requests <- registration
	return nil
}

func (w *trayTestWatcher) getAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != watcherName {
		return nil, dbus.MakeFailedError(os.ErrInvalid)
	}
	w.mu.Lock()
	items := []string{":1.99" + w.separator + "/StatusNotifierItem", w.last.sender + w.separator + "/OtherItem"}
	if w.includeItem {
		items = append(items, w.last.sender+w.separator+w.last.path)
	}
	properties := map[string]dbus.Variant{
		hostProperty: dbus.MakeVariant(w.host), itemsProperty: dbus.MakeVariant(items),
	}
	w.mu.Unlock()
	select {
	case w.reads <- struct{}{}:
	default:
	}
	if w.gate != nil {
		<-w.gate
	}
	return properties, nil
}

func (w *trayTestWatcher) registration() trayRegistration {
	GinkgoHelper()
	var registration trayRegistration
	Eventually(w.requests, 2*time.Second).Should(Receive(&registration))
	Expect(registration.sender).To(HavePrefix(":"))
	Expect(registration.path).To(Equal("/StatusNotifierItem"))
	return registration
}

func (w *trayTestWatcher) acquire() {
	GinkgoHelper()
	reply, err := w.conn.RequestName(watcherName, dbus.NameFlagDoNotQueue)
	Expect(err).NotTo(HaveOccurred())
	Expect(reply).To(Equal(dbus.RequestNameReplyPrimaryOwner))
}

func (w *trayTestWatcher) release() {
	GinkgoHelper()
	reply, err := w.conn.ReleaseName(watcherName)
	Expect(err).NotTo(HaveOccurred())
	Expect(reply).To(Equal(dbus.ReleaseNameReplyReleased))
}

func (w *trayTestWatcher) publishItem(registration trayRegistration) {
	GinkgoHelper()
	w.mu.Lock()
	w.includeItem = true
	w.mu.Unlock()
	Expect(w.conn.Emit(watcherPath, watcherName+".StatusNotifierItemRegistered", registration.sender+w.separator+registration.path)).To(Succeed())
}

func (w *trayTestWatcher) publishHost(host, propertySignal bool) {
	GinkgoHelper()
	w.mu.Lock()
	w.host = host
	w.mu.Unlock()
	if propertySignal {
		changed := map[string]dbus.Variant{hostProperty: dbus.MakeVariant(host)}
		Expect(w.conn.Emit(watcherPath, watchProperties+".PropertiesChanged", watcherName, changed, []string{})).To(Succeed())
	} else if host {
		Expect(w.conn.Emit(watcherPath, watcherName+".StatusNotifierHostRegistered")).To(Succeed())
	} else {
		Expect(w.conn.Emit(watcherPath, watcherName+".StatusNotifierHostUnregistered")).To(Succeed())
	}
}

func (w *trayTestWatcher) title(registration trayRegistration) any {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	obj := w.conn.Object(registration.sender, dbus.ObjectPath(registration.path))
	var title dbus.Variant
	if obj.CallWithContext(ctx, watchProperties+".Get", 0, "org.kde.StatusNotifierItem", "Title").Store(&title) != nil {
		return nil
	}
	return title.Value()
}
