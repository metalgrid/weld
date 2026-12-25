package atspi

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

// Run through private-registry-proof.sh, which creates the bus and registry.
// gdbus is a separate process and does not use this package's wire types.
func TestPrivateRegistry(t *testing.T) {
	if os.Getenv("WELD_ATSPI_PRIVATE_PROOF") != "1" {
		t.Skip("run internal/atspi/private-registry-proof.sh to opt in")
	}
	if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("GSETTINGS_BACKEND") != "memory" ||
		os.Getenv("AT_SPI_BUS_ADDRESS") == "" || os.Getenv("AT_SPI_BUS_ADDRESS") != os.Getenv("DBUS_SESSION_BUS_ADDRESS") {
		t.Fatal("not a headless private registry environment; use the proof script")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	client := proofClient{ctx: ctx, t: t}
	registryChildren := func() string {
		return client.call(registryName, string(rootPath), accessibleInterface+".GetChildren")
	}
	if children := registryChildren(); strings.Contains(children, string(rootPath)) {
		t.Fatalf("expected an empty private registry, got %s", children)
	}

	type request struct {
		id     ui.ID
		action semantics.Action
	}
	requests := make(chan request, 8)
	b, err := Open(ctx, "Weld isolated proof", func(_ context.Context, id ui.ID, operation semantics.Action) bool {
		requests <- request{id, operation}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	b.Publish(proofSnapshot(true, false))

	references := regexp.MustCompile(`\('(:[0-9.]+)', (?:objectpath )?'(/[^']+)'\)`)
	app := references.FindStringSubmatch(registryChildren())
	if len(app) != 3 || app[2] != string(rootPath) {
		t.Fatalf("no application root in private registry: %v", app)
	}
	bus, root := app[1], app[2]
	get := func(path, iface, name string) string {
		return client.call(bus, path, propertiesInterface+".Get", iface, name)
	}
	children := func(path string) [][]string {
		return references.FindAllStringSubmatch(client.call(bus, path, accessibleInterface+".GetChildren"), -1)
	}
	client.contains(get(root, accessibleInterface, "Name"), "'Weld isolated proof'")
	client.contains(client.call(bus, root, accessibleInterface+".GetRole"), "uint32 75")
	client.contains(get(root, applicationInterface, "ToolkitName"), "'Weld'")
	client.contains(get(root, accessibleInterface, "Parent"), root)
	client.contains(get(root, applicationInterface, "Id"), "<0>")
	client.denied(bus, root, propertiesInterface+".Set", "AccessDenied", applicationInterface, "Id", "<99>")
	groupRefs := children(root)
	if len(groupRefs) != 1 || groupRefs[0][1] != bus {
		t.Fatalf("bad application children: %v", groupRefs)
	}
	group := groupRefs[0][2]
	client.contains(get(group, accessibleInterface, "ChildCount"), "<5>")
	client.contains(get(group, accessibleInterface, "Parent"), root)
	refs := children(group)
	if len(refs) != 5 {
		t.Fatalf("bad group children: %v", refs)
	}
	password, entry, check, toggle, button := refs[0][2], refs[1][2], refs[2][2], refs[3][2], refs[4][2]
	client.contains(client.call(bus, group, accessibleInterface+".GetChildAtIndex", "4"), button)
	client.contains(client.call(bus, button, accessibleInterface+".GetIndexInParent"), "(4,)")
	client.contains(client.call(bus, button, accessibleInterface+".GetApplication"), root)
	client.contains(client.call(bus, password, accessibleInterface+".GetRole"), "uint32 40")
	client.contains(client.call(bus, entry, accessibleInterface+".GetRole"), "uint32 79")
	client.contains(client.call(bus, check, accessibleInterface+".GetRole"), "uint32 7")
	client.contains(client.call(bus, toggle, accessibleInterface+".GetRole"), "uint32 130")
	client.contains(client.call(bus, button, accessibleInterface+".GetRole"), "uint32 43")
	checkState := func(path string, low, high uint32) {
		client.equal(client.call(bus, path, accessibleInterface+".GetState"), fmt.Sprintf("([uint32 %d, %d],)", low, high))
	}
	const (
		visible   = 1<<25 | 1<<30
		enabled   = 1<<8 | 1<<24
		checked   = 1 << 4
		checkable = 1 << (41 - 32)
	)
	checkState(entry, visible|enabled|1<<11|1<<12, 0)
	checkState(check, visible|enabled|checked, checkable)
	checkState(toggle, visible|enabled, checkable)
	for _, editor := range []struct{ path, label string }{{password, "Password label"}, {entry, "Entry label"}} {
		client.contains(get(editor.path, accessibleInterface, "Name"), editor.label)
		props := client.call(bus, editor.path, propertiesInterface+".GetAll", accessibleInterface)
		keys := regexp.MustCompile(`'([^']+)': <`).FindAllStringSubmatch(props, -1)
		allowed := map[string]bool{"version": true, "Name": true, "Description": true, "Parent": true, "ChildCount": true, "Locale": true, "AccessibleId": true, "HelpText": true}
		if len(keys) != len(allowed) {
			t.Fatalf("unexpected editor property count: %s", props)
		}
		for _, key := range keys {
			if !allowed[key[1]] {
				t.Fatalf("unexpected editor property: %s", key[1])
			}
		}
		wire := client.call(bus, editor.path, introspectInterface+".Introspect")
		for _, unsupported := range []string{"org.a11y.atspi.Text", "org.a11y.atspi.EditableText", "org.a11y.atspi.Value", "Preedit"} {
			if strings.Contains(wire, unsupported) {
				t.Fatalf("editor exposed %s: %s", unsupported, wire)
			}
		}
		client.denied(bus, editor.path, "org.a11y.atspi.Text.GetText", "Unknown", "0", "-1")
		client.denied(bus, editor.path, propertiesInterface+".Get", "Unknown", "org.a11y.atspi.Value", "CurrentValue")
	}
	client.contains(client.call(bus, button, componentInterface+".GetExtents", "1"), "((-3, 7, 51, 21),)")
	client.contains(client.call(bus, button, componentInterface+".GetSize"), "(51, 21)")
	client.denied(bus, button, componentInterface+".GetExtents", "NotSupported", "0")
	client.contains(get(button, actionInterface, "NActions"), "<1>")
	client.contains(client.call(bus, button, actionInterface+".GetActions"), "('activate', 'Activate the control', '')")
	client.contains(client.call(bus, button, actionInterface+".DoAction", "9"), "(false,)")
	client.contains(client.call(bus, button, componentInterface+".GrabFocus"), "(true,)")
	client.contains(client.call(bus, button, actionInterface+".DoAction", "0"), "(true,)")
	for _, want := range []request{{"button", semantics.ActionFocus}, {"button", semantics.ActionActivate}} {
		select {
		case got := <-requests:
			if got != want {
				t.Fatalf("callback received %+v, want %+v", got, want)
			}
		default:
			t.Fatalf("callback did not receive %+v", want)
		}
	}
	b.Publish(proofSnapshot(true, true))
	checkState(check, visible|checked, checkable)
	checkState(toggle, visible, checkable)
	client.contains(get(button, actionInterface, "NActions"), "<0>")
	client.contains(client.call(bus, button, componentInterface+".GrabFocus"), "(false,)")
	client.contains(client.call(bus, button, actionInterface+".DoAction", "0"), "(false,)")
	b.Publish(proofSnapshot(false, false))
	client.contains(get(group, accessibleInterface, "ChildCount"), "<4>")
	client.denied(bus, button, accessibleInterface+".GetRole", "UnknownObject")
	client.contains(client.call(bus, button, componentInterface+".GrabFocus"), "(false,)")
	client.contains(client.call(bus, button, actionInterface+".DoAction", "0"), "(false,)")
	if len(requests) != 0 {
		t.Fatal("a refused action reached the callback")
	}

	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	for strings.Contains(registryChildren(), bus) {
		// The registry processes disconnect asynchronously.
		select {
		case <-ctx.Done():
			t.Fatal("registry did not remove the application")
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Run("startup and disconnect", testPrivateLifecycle)
	if !t.Failed() {
		t.Log("AT_SPI_PRIVATE_PROOF_PASS")
	}
}

func testPrivateLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client := proofClient{ctx: ctx, t: t}
	b := &Bridge{name: "Lifecycle proof", dispatch: func(context.Context, ui.ID, semantics.Action) bool { return true }}
	if err := b.connect(ctx, os.Getenv("AT_SPI_BUS_ADDRESS")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.transport.Close() })
	bus, root := b.conn.Names()[0], string(rootPath)
	button := string(nodeBase) + "/627574746f6e"
	b.Publish(proofSnapshot(true, false))
	// Reception has started and the subtree is exported, but the routing
	// references and registry identity have not been published yet.
	client.denied(bus, root, accessibleInterface+".GetApplication", "UnknownObject")
	client.denied(bus, button, accessibleInterface+".GetRole", "UnknownObject")
	client.contains(client.call(bus, button, componentInterface+".GrabFocus"), "(false,)")
	if err := b.register(ctx); err != nil {
		t.Fatal(err)
	}
	client.contains(client.call(bus, button, accessibleInterface+".GetRole"), "uint32 43")
	client.contains(client.call(bus, button, componentInterface+".GrabFocus"), "(true,)")

	t.Run("already disconnected", func(t *testing.T) {
		// Hit the closed-send branch deterministically, without relying on
		// a disconnect landing between Connected and the Unembed send.
		_ = b.transport.Close()
		_ = b.conn.Close()
		closed := make(chan error, 1)
		go func() { closed <- b.Close() }()
		awaitPrivateClose(t, closed)
	})

	t.Run("disconnect races close", func(t *testing.T) {
		b, err := Open(ctx, "Concurrent close proof", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = b.transport.Close() })
		start := make(chan struct{})
		closed := make(chan error, 3)
		go func() {
			<-start
			_ = b.transport.Close()
			_ = b.conn.Close()
			closed <- nil
		}()
		for range 2 {
			go func() {
				<-start
				closed <- b.Close()
			}()
		}
		close(start)
		awaitPrivateClose(t, closed)
		awaitPrivateClose(t, closed)
		awaitPrivateClose(t, closed)
	})
}

func awaitPrivateClose(t *testing.T, closed <-chan error) {
	t.Helper()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(4 * requestTimeout):
		t.Fatal("Close did not return after disconnect")
	}
}

type proofClient struct {
	ctx context.Context
	t   *testing.T
}

func (c proofClient) run(dest, path, method string, args ...string) (string, error) {
	cmd := append([]string{"call", "--session", "--timeout", "3", "--dest", dest, "--object-path", path, "--method", method, "--"}, args...)
	out, err := exec.CommandContext(c.ctx, "gdbus", cmd...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (c proofClient) call(dest, path, method string, args ...string) string {
	c.t.Helper()
	out, err := c.run(dest, path, method, args...)
	if err != nil {
		c.t.Fatalf("%s %s: %v: %s", path, method, err, out)
	}
	return out
}

func (c proofClient) denied(dest, path, method, reason string, args ...string) {
	c.t.Helper()
	out, err := c.run(dest, path, method, args...)
	if err == nil || !strings.Contains(out, reason) {
		c.t.Fatalf("%s %s: wanted %s error, got %v: %s", path, method, reason, err, out)
	}
}

func (c proofClient) equal(out, want string) {
	c.t.Helper()
	if out != want {
		c.t.Fatalf("got %q, want %q", out, want)
	}
}

func (c proofClient) contains(out, want string) {
	c.t.Helper()
	if !strings.Contains(out, want) {
		c.t.Fatalf("wanted %q in %s", want, out)
	}
}
