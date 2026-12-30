//go:build linux && !android

package picker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestPicker(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Portal picker")
}

const (
	fakeClient = ":1.41"
	fakeOwner  = ":1.42"
)

type pickResult struct {
	path string
	err  error
}

// fakePortal speaks D-Bus over an in-memory pipe. No bus process, environment
// variable, or filesystem socket is involved.
type fakePortal struct {
	wire   net.Conn
	read   *bufio.Reader
	serial uint32
	path   dbus.ObjectPath
}

func newFakePortal(parent string, directory bool, startup time.Duration) (*fakePortal, context.CancelFunc, <-chan pickResult) {
	client, server := net.Pipe()
	DeferCleanup(client.Close)
	DeferCleanup(server.Close)
	Expect(server.SetDeadline(time.Now().Add(4 * time.Second))).To(Succeed())
	p := portal{
		dial:           func(context.Context) (net.Conn, error) { return client, nil },
		startupTimeout: startup,
		closeTimeout:   75 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	DeferCleanup(cancel)
	result := make(chan pickResult, 1)
	go func() {
		path, err := p.pick(ctx, parent, directory)
		result <- pickResult{path, err}
	}()
	return &fakePortal{wire: server, read: bufio.NewReader(server)}, cancel, result
}

func (f *fakePortal) authenticate() {
	line, err := f.read.ReadString('\n')
	Expect(err).NotTo(HaveOccurred())
	Expect(line).To(Equal("\x00AUTH\r\n"))
	_, err = io.WriteString(f.wire, "REJECTED EXTERNAL\r\n")
	Expect(err).NotTo(HaveOccurred())
	line, err = f.read.ReadString('\n')
	Expect(err).NotTo(HaveOccurred())
	Expect(line).To(Equal("AUTH EXTERNAL\r\n"))
	_, err = io.WriteString(f.wire, "OK 0123456789abcdef0123456789abcdef\r\n")
	Expect(err).NotTo(HaveOccurred())
	line, err = f.read.ReadString('\n')
	Expect(err).NotTo(HaveOccurred())
	Expect(line).To(Equal("BEGIN\r\n"))
	f.reply(f.call("Hello", busName, busName, busPath), busName, fakeClient)
}

func (f *fakePortal) call(member, iface, dest string, path dbus.ObjectPath) *dbus.Message {
	msg, err := dbus.DecodeMessage(f.read)
	Expect(err).NotTo(HaveOccurred())
	Expect(msg.Type).To(Equal(dbus.TypeMethodCall))
	Expect(msg.Headers[dbus.FieldMember].Value()).To(Equal(member))
	Expect(msg.Headers[dbus.FieldInterface].Value()).To(Equal(iface))
	Expect(msg.Headers[dbus.FieldDestination].Value()).To(Equal(dest))
	Expect(msg.Headers[dbus.FieldPath].Value()).To(Equal(path))
	return msg
}

func (f *fakePortal) send(typ dbus.Type, sender string, headers map[dbus.HeaderField]dbus.Variant, body ...any) {
	headers[dbus.FieldSender] = dbus.MakeVariant(sender)
	headers[dbus.FieldDestination] = dbus.MakeVariant(fakeClient)
	if len(body) != 0 {
		headers[dbus.FieldSignature] = dbus.MakeVariant(dbus.SignatureOf(body...))
	}
	msg := dbus.Message{Type: typ, Headers: headers, Body: body}
	var frame bytes.Buffer
	Expect(msg.EncodeTo(&frame, binary.LittleEndian)).To(Succeed())
	// godbus assigns the unexported serial only on a real Conn. The fake
	// supplies it in the fixed wire header, at byte offset 8.
	f.serial++
	binary.LittleEndian.PutUint32(frame.Bytes()[8:12], f.serial)
	_, err := frame.WriteTo(f.wire)
	Expect(err).NotTo(HaveOccurred())
}

func (f *fakePortal) reply(call *dbus.Message, sender string, body ...any) {
	f.send(dbus.TypeMethodReply, sender, map[dbus.HeaderField]dbus.Variant{
		dbus.FieldReplySerial: dbus.MakeVariant(call.Serial()),
	}, body...)
}

func (f *fakePortal) fail(call *dbus.Message, sender, name string) {
	f.send(dbus.TypeError, sender, map[dbus.HeaderField]dbus.Variant{
		dbus.FieldReplySerial: dbus.MakeVariant(call.Serial()),
		dbus.FieldErrorName:   dbus.MakeVariant(name),
	}, "fake method error")
}

func (f *fakePortal) signal(sender string, path dbus.ObjectPath, iface, member string, body ...any) {
	f.send(dbus.TypeSignal, sender, map[dbus.HeaderField]dbus.Variant{
		dbus.FieldPath:      dbus.MakeVariant(path),
		dbus.FieldInterface: dbus.MakeVariant(iface),
		dbus.FieldMember:    dbus.MakeVariant(member),
	}, body...)
}

func (f *fakePortal) open(parent string, directory, activate bool) *dbus.Message {
	return f.openVersion(parent, directory, activate, 3)
}

func (f *fakePortal) openVersion(parent string, directory, activate bool, version uint32) *dbus.Message {
	f.authenticate()
	getOwner := f.call("GetNameOwner", busName, busName, busPath)
	Expect(getOwner.Body).To(Equal([]any{desktopName}))
	if activate {
		f.fail(getOwner, busName, busName+".Error.NameHasNoOwner")
		start := f.call("StartServiceByName", busName, busName, busPath)
		Expect(start.Body).To(Equal([]any{desktopName, uint32(0)}))
		f.reply(start, busName, uint32(1))
		getOwner = f.call("GetNameOwner", busName, busName, busPath)
	}
	f.reply(getOwner, busName, fakeOwner)

	ownerMatch := f.call("AddMatch", busName, busName, busPath)
	Expect(ownerMatch.Body).To(ConsistOf(And(
		ContainSubstring("sender='"+busName+"'"), ContainSubstring("member='NameOwnerChanged'"),
		ContainSubstring("arg0='"+desktopName+"'"),
	)))
	f.reply(ownerMatch, busName)
	responseMatch := f.call("AddMatch", busName, busName, busPath)
	Expect(responseMatch.Body).To(ConsistOf(And(
		ContainSubstring("sender='"+fakeOwner+"'"), ContainSubstring("member='Response'"),
		ContainSubstring("path='"+string(desktopPath)+"/request/1_41/weld_"),
	)))
	f.reply(responseMatch, busName)
	f.reply(f.call("GetNameOwner", busName, busName, busPath), busName, fakeOwner)

	if directory {
		get := f.call("Get", "org.freedesktop.DBus.Properties", fakeOwner, desktopPath)
		Expect(get.Body).To(Equal([]any{fileChooserInterface, "version"}))
		f.reply(get, fakeOwner, dbus.MakeVariant(version))
		if version < 3 {
			return nil
		}
	}
	open := f.call("OpenFile", fileChooserInterface, fakeOwner, desktopPath)
	Expect(open.Body).To(HaveLen(3))
	Expect(open.Body[0]).To(Equal(parent))
	Expect(open.Body[1]).NotTo(BeEmpty())
	Expect(open.Body[2]).To(BeAssignableToTypeOf(map[string]dbus.Variant{}))
	options := open.Body[2].(map[string]dbus.Variant)
	Expect(options).To(HaveLen(4))
	Expect(options["modal"].Value()).To(BeTrue())
	Expect(options["multiple"].Value()).To(BeFalse())
	Expect(options["directory"].Value()).To(Equal(directory))
	Expect(options["handle_token"].Value()).To(MatchRegexp(`^weld_[0-9a-f_]+$`))
	f.path = dbus.ObjectPath(string(desktopPath) + "/request/1_41/" + options["handle_token"].Value().(string))
	Expect(responseMatch.Body[0]).To(ContainSubstring("path='" + string(f.path) + "'"))
	return open
}

func (f *fakePortal) respond(code uint32, uris ...string) {
	f.signal(fakeOwner, f.path, requestInterface, "Response", code, map[string]dbus.Variant{
		"uris": dbus.MakeVariant(uris),
	})
}

func (f *fakePortal) disconnected() {
	_, err := f.read.ReadByte()
	Expect(err).To(MatchError(io.EOF))
}

var _ = Describe("Portal file chooser", func() {
	It("rejects directory selection before opening an older file-only portal", func() {
		f, _, result := newFakePortal("wayland:verified", true, startupTimeout)
		f.openVersion("wayland:verified", true, false, 2)
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(ErrUnavailable)))
	})
	It("activates the portal and accepts an early response only from the expected sender and path", func() {
		f, _, result := newFakePortal("wayland:verified", true, startupTimeout)
		open := f.open("wayland:verified", true, true)
		f.signal(":1.99", f.path, requestInterface, "Response", uint32(1), map[string]dbus.Variant{})
		f.signal(fakeOwner, desktopPath, requestInterface, "Response", uint32(1), map[string]dbus.Variant{})
		f.respond(0, "file://localhost/tmp/Q1%20report%23.txt")
		f.respond(1)
		f.reply(open, fakeOwner, f.path)
		f.disconnected()
		Eventually(result).Should(Receive(Equal(pickResult{path: "/tmp/Q1 report#.txt"})))
	})

	DescribeTable("classifies unsuccessful portal responses", func(code uint32, target error) {
		f, _, result := newFakePortal("x11:abcd", false, startupTimeout)
		open := f.open("x11:abcd", false, false)
		f.reply(open, fakeOwner, f.path)
		f.respond(code)
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(target)))
	},
		Entry("user cancellation", uint32(1), ErrCancelled),
		Entry("portal dismissal or failure", uint32(2), errFailed),
		Entry("unknown code", uint32(42), errFailed),
	)

	DescribeTable("rejects an untrusted OpenFile reply even with an early response", func(sender string, wrongPath bool) {
		f, _, result := newFakePortal("x11:abcd", false, startupTimeout)
		open := f.open("x11:abcd", false, false)
		f.respond(0, "file:///tmp/early")
		path := f.path
		if wrongPath {
			path = desktopPath
		}
		f.reply(open, sender, path)
		f.reply(f.call("Close", requestInterface, fakeOwner, f.path), fakeOwner)
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(ErrUnavailable)))
	},
		Entry("wrong sender", ":1.99", false),
		Entry("wrong path", fakeOwner, true),
	)

	It("distinguishes loss of the service owner from a cancelled chooser", func() {
		f, _, result := newFakePortal("x11:abcd", false, startupTimeout)
		open := f.open("x11:abcd", false, false)
		f.reply(open, fakeOwner, f.path)
		f.signal(busName, busPath, busName, "NameOwnerChanged", desktopName, fakeOwner, ":1.55")
		f.reply(f.call("Close", requestInterface, fakeOwner, f.path), fakeOwner)
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(ErrUnavailable)))
	})

	It("distinguishes a method error from cancellation", func() {
		f, _, result := newFakePortal("x11:abcd", false, startupTimeout)
		open := f.open("x11:abcd", false, false)
		f.fail(open, fakeOwner, "org.freedesktop.portal.Error.Failed")
		f.reply(f.call("Close", requestInterface, fakeOwner, f.path), fakeOwner)
		f.disconnected()
		Eventually(result).Should(Receive(Equal(pickResult{err: errFailed})))
	})

	It("distinguishes bus disconnect from cancellation", func() {
		f, _, result := newFakePortal("x11:abcd", false, startupTimeout)
		open := f.open("x11:abcd", false, false)
		f.reply(open, fakeOwner, f.path)
		Expect(f.wire.Close()).To(Succeed())
		Eventually(result).Should(Receive(MatchFieldsResult(ErrUnavailable)))
	})

	DescribeTable("closes the request on cancellation", func(reply bool) {
		f, cancel, result := newFakePortal("wayland:verified", false, startupTimeout)
		open := f.open("wayland:verified", false, false)
		if reply {
			f.reply(open, fakeOwner, f.path)
		}
		cancel()
		f.reply(f.call("Close", requestInterface, fakeOwner, f.path), fakeOwner)
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(ErrCancelled, context.Canceled)))
	},
		Entry("while waiting for OpenFile", false),
		Entry("while waiting for Response", true),
	)

	It("bounds a nonresponding Close", func() {
		f, cancel, result := newFakePortal("wayland:verified", false, startupTimeout)
		open := f.open("wayland:verified", false, false)
		f.reply(open, fakeOwner, f.path)
		cancel()
		f.call("Close", requestInterface, fakeOwner, f.path)
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(ErrCancelled)))
	})

	It("bounds a stalled authentication handshake", func() {
		f, _, result := newFakePortal("x11:abcd", false, 75*time.Millisecond)
		line, err := f.read.ReadString('\n')
		Expect(err).NotTo(HaveOccurred())
		Expect(line).To(Equal("\x00AUTH\r\n"))
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(ErrUnavailable)))
	})

	It("bounds a stalled OpenFile and closes its predicted request", func() {
		f, _, result := newFakePortal("x11:abcd", false, 250*time.Millisecond)
		f.open("x11:abcd", false, false)
		f.reply(f.call("Close", requestInterface, fakeOwner, f.path), fakeOwner)
		f.disconnected()
		Eventually(result).Should(Receive(MatchFieldsResult(ErrUnavailable)))
	})

	It("does not apply the startup deadline to user interaction", func() {
		f, _, result := newFakePortal("x11:abcd", false, 250*time.Millisecond)
		open := f.open("x11:abcd", false, false)
		f.reply(open, fakeOwner, f.path)
		Consistently(result, 350*time.Millisecond).ShouldNot(Receive())
		f.respond(0, "file:///tmp/selected")
		f.disconnected()
		Eventually(result).Should(Receive(Equal(pickResult{path: "/tmp/selected"})))
	})

	It("refuses an unparented dialog without dialing", func() {
		p := portal{dial: func(context.Context) (net.Conn, error) {
			Fail("dialed without a parent")
			return nil, nil
		}}
		_, err := p.pick(context.Background(), "wayland:", false)
		Expect(err).To(MatchError(ErrUnavailable))
	})

	DescribeTable("parses only local Unix session bus socket addresses", func(address, want string) {
		Expect(unixSocket(address)).To(Equal(want))
	},
		Entry("escaped socket path", "unix:path=/run/user/1000/bus%2Ctest,guid=abcd", "/run/user/1000/bus,test"),
		Entry("abstract socket name", "unix:abstract=/tmp/bus+x", "@/tmp/bus+x"),
		Entry("relative socket path", "unix:path=bus", ""),
		Entry("ambiguous socket", "unix:path=/tmp/bus,abstract=other", ""),
		Entry("autolaunch", "autolaunch:", ""),
		Entry("nonlocal socket", "tcp:host=localhost,port=12345", ""),
	)

	DescribeTable("rejects an invalid selection", func(uris []string) {
		r := portalRequest{}
		path, err := r.result([]any{uint32(0), map[string]dbus.Variant{"uris": dbus.MakeVariant(uris)}})
		Expect(err).To(HaveOccurred())
		Expect(path).To(BeEmpty())
	},
		Entry("empty selection", []string{}),
		Entry("more than one selection", []string{"file:///tmp/a", "file:///tmp/b"}),
		Entry("remote authority", []string{"file://remote/tmp/a"}),
		Entry("non-file scheme", []string{"https://localhost/tmp/a"}),
		Entry("opaque relative path", []string{"file:relative"}),
		Entry("malformed escaping", []string{"file:///tmp/%z"}),
		Entry("NUL in the decoded path", []string{"file:///tmp/%00"}),
		Entry("query", []string{"file:///tmp/a?"}),
		Entry("fragment", []string{"file:///tmp/a#anchor"}),
	)
})

func MatchFieldsResult(targets ...error) OmegaMatcher {
	return WithTransform(func(r pickResult) error {
		Expect(r.path).To(BeEmpty())
		return r.err
	}, matchErrors(targets))
}

func matchErrors(targets []error) OmegaMatcher {
	matchers := make([]OmegaMatcher, 0, len(targets))
	for _, target := range targets {
		matchers = append(matchers, MatchError(target))
	}
	return And(matchers...)
}
