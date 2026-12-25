package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/atspi"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

// Run through private-registry-proof.sh, which supplies the private registry and
// dummy video driver. gdbus discovers the application without any bridge internals.
func TestPrivateRegistryActions(t *testing.T) {
	if os.Getenv("WELD_ATSPI_ACTION_PROOF") != "1" {
		t.Skip("run cmd/demo/private-registry-proof.sh to opt in")
	}
	address := os.Getenv("AT_SPI_BUS_ADDRESS")
	if !strings.HasPrefix(address, "unix:") || address != os.Getenv("DBUS_SESSION_BUS_ADDRESS") ||
		os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" ||
		os.Getenv("GSETTINGS_BACKEND") != "memory" || os.Getenv("SDL_VIDEODRIVER") != "dummy" ||
		os.Getenv("SDL_VIDEO_DRIVER") != "dummy" {
		t.Fatal("not a headless private registry environment; use the proof script")
	}

	const name = "Weld SDL action proof"
	fixture := newSemanticFixture()
	var request func(context.Context, ui.ID, semantics.Action) bool
	ready := make(chan struct{})
	bridge, err := atspi.Open(t.Context(), name, func(ctx context.Context, id ui.ID, action semantics.Action) bool {
		select {
		case <-ready:
			return request(ctx, id, action)
		case <-ctx.Done():
			return false
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bridge.Close() })
	fixture.publishSnapshot = bridge.Publish
	err = fixture.run(t.Context(), func(ctx context.Context, submit func(context.Context, ui.ID, semantics.Action) bool, _ func() semantics.Snapshot) error {
		request = submit
		close(ready)
		client := semanticRegistryClient{ctx: ctx, address: address}
		return client.verify(name, fixture.focusedPaint)
	})
	err = errors.Join(err, bridge.Close())
	if err != nil {
		if strings.Contains(err.Error(), semanticSecret) {
			t.Fatal("private value reached a fixture error")
		}
		t.Fatal(err)
	}
	if fixture.activations != 1 || fixture.offUIThread {
		t.Fatalf("expected one activation on the SDL UI thread; count=%d, off thread=%t", fixture.activations, fixture.offUIThread)
	}
	if fixture.demo.router.Focused() != semanticButtonID || fixture.demo.router.TextInput() != (ui.TextInputIntent{}) {
		t.Fatal("button focus did not replace the password editor's text input intent")
	}
	if fixture.password.Text() != semanticSecret || !fixture.paintedFocus || !fixture.paintedMask || fixture.paintLeaked {
		t.Fatal("password was changed, not painted with focus and a mask, or leaked into paint")
	}
	t.Log("AT_SPI_SDL_ACTION_PROOF_PASS")
}

type semanticRegistryClient struct {
	ctx     context.Context
	address string
	err     error
}

func (c *semanticRegistryClient) verify(name string, focusedPaint <-chan struct{}) error {
	const (
		root        = "/org/a11y/atspi/accessible/root"
		accessible  = "org.a11y.atspi.Accessible"
		component   = "org.a11y.atspi.Component"
		action      = "org.a11y.atspi.Action"
		properties  = "org.freedesktop.DBus.Properties"
		visible     = 1<<25 | 1<<30        // Showing and visible.
		interactive = 1<<8 | 1<<11 | 1<<24 // Enabled, focusable and sensitive.
		focused     = 1 << 12
	)
	children := c.call("org.a11y.atspi.Registry", root, accessible+".GetChildren")
	if c.err != nil {
		return c.err
	}
	bus, ok := strings.CutPrefix(children, "([(':")
	bus, ended := strings.CutSuffix(bus, "', objectpath '"+root+"')],)")
	if !ok || !ended || bus == "" || strings.ContainsAny(bus, "', ") {
		return fmt.Errorf("semantic proof: expected a single application reference, got %q", children)
	}
	bus = ":" + bus
	c.check(bus, root, properties+".Get", "(<'"+name+"'>,)", accessible, "Name")
	path := func(id ui.ID) string { return fmt.Sprintf("/org/a11y/atspi/accessible/node/%x", string(id)) }
	ref := func(path string) string { return fmt.Sprintf("('%s', objectpath '%s')", bus, path) }
	group, button, disabled, password := path(semanticRootID), path(semanticButtonID), path(semanticDisabledID), path(semanticPasswordID)
	c.check(bus, root, accessible+".GetChildren", "(["+ref(group)+"],)")
	c.check(bus, group, accessible+".GetChildAtIndex", "("+ref(button)+",)", "0")
	c.check(bus, group, accessible+".GetChildAtIndex", "("+ref(disabled)+",)", "1")
	c.check(bus, group, accessible+".GetChildAtIndex", "("+ref(password)+",)", "2")
	c.check(bus, password, accessible+".GetRole", "(uint32 40,)")
	c.check(bus, button, accessible+".GetRole", "(uint32 43,)")
	state := func(path string, bits uint32) {
		c.check(bus, path, accessible+".GetState", fmt.Sprintf("([uint32 %d, 0],)", bits))
	}
	state(password, visible|interactive)
	state(button, visible|interactive)
	state(disabled, visible)
	c.check(bus, password, component+".GrabFocus", "(true,)")
	state(password, visible|interactive|focused)
	state(button, visible|interactive)
	c.check(bus, password, accessible+".GetInterfaces", "(['"+accessible+"', '"+component+"'],)")
	c.checkProperties(bus, password, properties+".GetAll", accessible,
		"'version': <uint32 1>", "'Name': <'Account password'>", "'Parent': <"+ref(group)+">",
		"'ChildCount': <0>", "'AccessibleId': <'semantic-password'>", "'Description': <''>", "'Locale': <''>", "'HelpText': <''>")
	c.check(bus, password, properties+".GetAll", "({'version': <uint32 1>},)", component)
	c.check(bus, password, accessible+".GetAttributes", "(@a{ss} {},)")
	wire := c.call(bus, password, "org.freedesktop.DBus.Introspectable.Introspect")
	for _, unsupported := range []string{"org.a11y.atspi.Text", "org.a11y.atspi.EditableText", "org.a11y.atspi.Value", "Preedit"} {
		if strings.Contains(wire, unsupported) {
			return fmt.Errorf("semantic proof: password introspection exposed %s", unsupported)
		}
	}
	c.deny(bus, password, "org.a11y.atspi.Text.GetText", "UnknownInterface", "0", "-1")
	c.deny(bus, password, properties+".GetAll", "UnknownInterface", "org.a11y.atspi.EditableText")
	c.deny(bus, password, properties+".Get", "UnknownInterface", "org.a11y.atspi.Value", "CurrentValue")
	if c.err != nil {
		return c.err
	}
	// Let the real frame loop paint focused password state before moving focus.
	select {
	case <-focusedPaint:
	case <-c.ctx.Done():
		return c.ctx.Err()
	}

	c.check(bus, button, component+".GrabFocus", "(true,)")
	state(button, visible|interactive|focused)
	state(password, visible|interactive)
	c.check(bus, button, action+".GetActions", "([('activate', 'Activate the control', '')],)")
	c.check(bus, button, action+".DoAction", "(true,)", "0")
	c.check(bus, disabled, properties+".Get", "(<0>,)", action, "NActions")
	c.check(bus, disabled, component+".GrabFocus", "(false,)")
	c.check(bus, disabled, action+".DoAction", "(false,)", "0")
	state(button, visible|interactive|focused)
	state(disabled, visible)
	return c.err
}

// Keep the first error so the driver can return it to the UI test goroutine.
// A private value must never reach test diagnostics, even on a regression.
func (c *semanticRegistryClient) run(bus, path, method string, args ...string) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	argv := append([]string{"call", "--address", c.address, "--timeout", "3", "--dest", bus, "--object-path", path, "--method", method, "--"}, args...)
	out, err := exec.CommandContext(c.ctx, "gdbus", argv...).CombinedOutput()
	if strings.Contains(string(out), semanticSecret) {
		c.err = fmt.Errorf("semantic proof: private value in gdbus output for %s", method)
		return "", c.err
	}
	return strings.TrimSpace(string(out)), err
}

func (c *semanticRegistryClient) call(bus, path, method string, args ...string) string {
	out, err := c.run(bus, path, method, args...)
	if err != nil && c.err == nil {
		c.err = fmt.Errorf("semantic proof: %s %s: %w: %s", path, method, err, out)
	}
	return out
}

func (c *semanticRegistryClient) check(bus, path, method, want string, args ...string) {
	if got := c.call(bus, path, method, args...); c.err == nil && got != want {
		c.err = fmt.Errorf("semantic proof: %s %s: got %q, want %q", path, method, got, want)
	}
}

func (c *semanticRegistryClient) deny(bus, path, method, reason string, args ...string) {
	out, err := c.run(bus, path, method, args...)
	if c.err == nil && (err == nil || !strings.Contains(out, reason)) {
		c.err = fmt.Errorf("semantic proof: %s %s: wanted %s error, got %v: %s", path, method, reason, err, out)
	}
}

func (c *semanticRegistryClient) checkProperties(bus, path, method, iface string, want ...string) {
	out := c.call(bus, path, method, iface)
	if c.err != nil {
		return
	}
	fields, started := strings.CutPrefix(out, "({")
	fields, ended := strings.CutSuffix(fields, "},)")
	// The expected values contain no variant delimiters. Compare exact fields
	// without relying on the dictionary's iteration order.
	got := strings.Split(fields, ">, ")
	for i := range len(got) - 1 {
		got[i] += ">"
	}
	slices.Sort(got)
	slices.Sort(want)
	if !started || !ended || !slices.Equal(got, want) {
		c.err = fmt.Errorf("semantic proof: unexpected password properties: got %q, want %q", out, want)
	}
}
