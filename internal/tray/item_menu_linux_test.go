//go:build linux && !android

package tray

import (
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func wireTestConfig() *Config {
	return &Config{
		ID: "test-tray", Title: "Tray test", Width: 1, Height: 1, ARGB: []byte{255, 18, 52, 86},
		Revision: 7,
		Items: []Item{
			{ID: OpenID, Label: "Open"}, {ID: 3, Separator: true},
			{ID: 4, Label: "Run_job"}, {ID: QuitID, Label: "Quit"},
		},
	}
}

func menuRequest(args ...any) dbus.Message {
	return dbus.Message{Headers: map[dbus.HeaderField]dbus.Variant{
		dbus.FieldSignature: dbus.MakeVariant(dbus.SignatureOf(args...)),
	}}
}

var _ = Describe("Tray menu admission", func() {
	var m *menu
	var actions []Action
	var admit bool

	BeforeEach(func() {
		actions = nil
		admit = true
		i := &item{send: func(action Action) bool {
			if admit {
				actions = append(actions, action)
			}
			return admit
		}}
		i.current.Store(newItemSnapshot(wireTestConfig()))
		m = &menu{i}
	})

	It("rejects malformed or oversized calls before admitting any actions", func() {
		data := dbus.MakeVariant(int32(0))
		wrong := menuRequest(uint32(4), "clicked", data, uint32(0))
		Expect(m.Event(wrong, 4, "clicked", data, 0).Name).To(Equal(dbus.ErrMsgInvalidArg.Name))
		events := make([]menuEvent, maxMenuBatch+1)
		events[0] = menuEvent{ID: 4, Name: "clicked", Data: data}
		_, err := m.EventGroup(menuRequest(events), events)
		Expect(err.Name).To(Equal(dbus.ErrMsgInvalidArg.Name))
		names := []string{strings.Repeat("a", maxMenuPropertyNameBytes+1)}
		_, _, err = m.GetLayout(menuRequest(int32(0), int32(0), names), 0, 0, names)
		Expect(err.Name).To(Equal(dbus.ErrMsgInvalidArg.Name))
		_, _, err = m.GetLayout(menuRequest(int32(0), int32(-2), []string{}), 0, -2, nil)
		Expect(err.Name).To(Equal(dbus.ErrMsgInvalidArg.Name))
		Expect(actions).To(BeEmpty())
	})

	It("rejects separator and root clicks, ignores hover, and reports non-admission", func() {
		data := dbus.MakeVariant(int32(0))
		msg := menuRequest(int32(0), "clicked", data, uint32(0))
		Expect(m.Event(msg, 3, "clicked", data, 0).Error()).To(ContainSubstring("cannot be activated"))
		Expect(m.Event(msg, 0, "clicked", data, 0).Error()).To(ContainSubstring("cannot be activated"))
		Expect(m.Event(msg, 4, "hovered", data, 0)).To(BeNil())
		Expect(m.Event(msg, 4, "made-up", data, 0).Error()).To(ContainSubstring("unsupported"))
		admit = false
		Expect(m.Event(msg, 4, "clicked", data, 0).Error()).To(ContainSubstring("not admitted"))
		Expect(actions).To(BeEmpty())
	})

	It("uses one revision for an entire group even if admission overlaps a snapshot swap", func() {
		next := wireTestConfig()
		next.Revision++
		next.Items[2].ID = 5
		m.item.send = func(action Action) bool {
			actions = append(actions, action)
			m.item.current.Store(newItemSnapshot(next))
			return true
		}
		data := dbus.MakeVariant(int32(0))
		events := []menuEvent{{OpenID, "clicked", data, 0}, {4, "clicked", data, 0}, {5, "clicked", data, 0}}
		failed, err := m.EventGroup(menuRequest(events), events)
		Expect(err).To(BeNil())
		Expect(failed).To(Equal([]int32{5}))
		Expect(actions).To(Equal([]Action{{Revision: 7, ID: OpenID}, {Revision: 7, ID: 4}}))
	})
})

// The opt-in must only be set inside dbus-run-session. The regular test suite
// never opens the developer's session or system bus.
var _ = Describe("Tray D-Bus wire exports", func() {
	var service, client *dbus.Conn
	var i *item
	var remoteItem, remoteMenu dbus.BusObject
	var actions chan Action

	BeforeEach(func() {
		address := privateTrayBus()
		var err error
		service, err = dbus.Connect(address)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(service.Close)
		client, err = dbus.Connect(address)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(client.Close)
		actions = make(chan Action, 8)
		i, err = exportItem(service, wireTestConfig(), func(action Action) bool {
			select {
			case actions <- action:
				return true
			default:
				return false
			}
		})
		Expect(err).NotTo(HaveOccurred())
		remoteItem = client.Object(service.Names()[0], itemPath)
		remoteMenu = client.Object(service.Names()[0], menuPath)
	})

	It("publishes typed SNI properties and activates Open", func(ctx SpecContext) {
		call := remoteItem.CallWithContext(ctx, propertiesInterface+".GetAll", 0, itemInterface)
		Expect(call.Err).NotTo(HaveOccurred())
		Expect(call.Body).To(HaveLen(1))
		// Store recreates variants inside maps and loses struct signatures.
		values, ok := call.Body[0].(map[string]dbus.Variant)
		Expect(ok).To(BeTrue())
		Expect(values["Id"].Value()).To(Equal("test-tray"))
		Expect(values["Menu"].Value()).To(Equal(menuPath))
		Expect(values["ItemIsMenu"].Value()).To(BeFalse())
		Expect(values["ToolTip"].Signature().String()).To(Equal("(sa(iiay)ss)"))
		Expect(values["IconPixmap"].Signature().String()).To(Equal("a(iiay)"))
		var pixmaps []iconPixmap
		Expect(dbus.Store([]any{values["IconPixmap"].Value()}, &pixmaps)).To(Succeed())
		Expect(pixmaps).To(Equal([]iconPixmap{{1, 1, []byte{255, 18, 52, 86}}}))
		Expect(remoteItem.CallWithContext(ctx, propertiesInterface+".Set", 0, itemInterface, "Title", dbus.MakeVariant("other")).Err).
			To(MatchError(ContainSubstring("PropertyReadOnly")))
		Expect(remoteItem.CallWithContext(ctx, itemInterface+".Activate", 0, int32(1), int32(2)).Err).NotTo(HaveOccurred())
		Expect(actions).To(Receive(Equal(Action{Revision: 7, ID: OpenID})))
	}, SpecTimeout(5*time.Second))

	It("introspects and fetches filtered menu layouts and group properties", func(ctx SpecContext) {
		node, err := introspect.Call(remoteMenu)
		Expect(err).NotTo(HaveOccurred())
		Expect(node.Interfaces).To(ContainElement(HaveField("Name", menuInterface)))
		for _, iface := range node.Interfaces {
			if iface.Name == menuInterface {
				Expect(iface.Methods).To(ContainElement(And(HaveField("Name", "GetLayout"), HaveField("Args", ContainElement(HaveField("Type", "(ia{sv}av)"))))))
			}
		}
		version, err := remoteMenu.GetProperty(menuInterface + ".Version")
		Expect(err).NotTo(HaveOccurred())
		Expect(version.Value()).To(Equal(uint32(3)))
		var revision uint32
		var layout menuLayout
		Expect(remoteMenu.CallWithContext(ctx, menuInterface+".GetLayout", 0, int32(0), int32(-1), []string{"type", "enabled"}).Store(&revision, &layout)).To(Succeed())
		Expect(revision).To(Equal(uint32(7)))
		Expect(layout.Properties).To(BeEmpty())
		Expect(layout.Children).To(HaveLen(4))
		var separator menuLayout
		Expect(dbus.Store([]any{layout.Children[1].Value()}, &separator)).To(Succeed())
		Expect(separator.ID).To(Equal(int32(3)))
		Expect(separator.Properties["type"].Value()).To(Equal("separator"))
		Expect(separator.Properties["enabled"].Value()).To(BeFalse())
		Expect(remoteMenu.CallWithContext(ctx, menuInterface+".GetLayout", 0, int32(4), int32(0), []string{}).Store(&revision, &layout)).To(Succeed())
		Expect(layout.Children).To(BeEmpty())
		Expect(layout.Properties["label"].Value()).To(Equal("Run__job"))
		var entries []menuEntryProperties
		Expect(remoteMenu.CallWithContext(ctx, menuInterface+".GetGroupProperties", 0, []int32{4, 99, QuitID}, []string{"label"}).Store(&entries)).To(Succeed())
		Expect(entries).To(HaveLen(2))
		Expect(entries[0].ID).To(Equal(int32(4)))
		Expect(entries[1].ID).To(Equal(QuitID))
		var enabled dbus.Variant
		Expect(remoteMenu.CallWithContext(ctx, menuInterface+".GetProperty", 0, QuitID, "enabled").Store(&enabled)).To(Succeed())
		Expect(enabled.Value()).To(BeTrue())
	}, SpecTimeout(5*time.Second))

	It("signals updates, rejects stale IDs, and admits current events in order", func(ctx SpecContext) {
		signals := make(chan *dbus.Signal, 8)
		client.Signal(signals)
		DeferCleanup(client.RemoveSignal, signals)
		for _, iface := range []string{itemInterface, menuInterface} {
			Expect(client.AddMatchSignalContext(ctx, dbus.WithMatchInterface(iface), dbus.WithMatchSender(service.Names()[0]))).To(Succeed())
		}
		next := wireTestConfig()
		next.Revision++
		next.Items[2].ID = 5
		next.Title = "Updated tray"
		next.ARGB = []byte{255, 0, 0, 0}
		Expect(i.update(next)).To(Succeed())
		var observed []string
		for range 4 {
			var signal *dbus.Signal
			Eventually(signals).WithContext(ctx).Should(Receive(&signal))
			observed = append(observed, signal.Name)
			if signal.Name == menuInterface+".LayoutUpdated" {
				Expect(signal.Path).To(Equal(menuPath))
				Expect(signal.Body).To(Equal([]any{next.Revision, int32(0)}))
			}
		}
		Expect(observed).To(ConsistOf(itemInterface+".NewTitle", itemInterface+".NewToolTip", itemInterface+".NewIcon", menuInterface+".LayoutUpdated"))
		title, err := remoteItem.GetProperty(itemInterface + ".Title")
		Expect(err).NotTo(HaveOccurred())
		Expect(title.Value()).To(Equal(next.Title))
		var failures, updates []int32
		Expect(remoteMenu.CallWithContext(ctx, menuInterface+".AboutToShowGroup", 0, []int32{0, 4}).Store(&updates, &failures)).To(Succeed())
		Expect(updates).To(BeEmpty())
		Expect(failures).To(Equal([]int32{4}))
		data := dbus.MakeVariant(int32(0))
		events := []menuEvent{{4, "clicked", data, 0}, {5, "clicked", data, 0}, {3, "clicked", data, 0}, {QuitID, "clicked", data, 0}}
		Expect(remoteMenu.CallWithContext(ctx, menuInterface+".EventGroup", 0, events).Store(&failures)).To(Succeed())
		Expect(failures).To(Equal([]int32{4, 3}))
		Expect(actions).To(Receive(Equal(Action{Revision: next.Revision, ID: 5})))
		Expect(actions).To(Receive(Equal(Action{Revision: next.Revision, ID: QuitID})))
		Expect(actions).To(BeEmpty())
	}, SpecTimeout(5*time.Second))
})
