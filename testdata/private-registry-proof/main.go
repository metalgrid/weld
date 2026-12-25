// Command private-registry-proof exercises a public Weld window through AT-SPI.
// Run it only through the repository's private-registry-proof.sh.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	appName = "Weld public registry proof"
	secret  = "weld-public-password-probe-7fd591b2"

	rootPath   = "/org/a11y/atspi/accessible/root"
	accessible = "org.a11y.atspi.Accessible"
	component  = "org.a11y.atspi.Component"
	action     = "org.a11y.atspi.Action"
	properties = "org.freedesktop.DBus.Properties"
)

func init() { runtime.LockOSThread() }

func main() {
	p := proof{address: os.Getenv("AT_SPI_BUS_ADDRESS")}
	if err := p.run(); err != nil {
		if strings.Contains(err.Error(), secret) {
			err = errors.New("private value reached a proof error")
		}
		fmt.Fprintln(os.Stderr, "public registry proof:", err)
		os.Exit(1)
	}
	fmt.Println("AT_SPI_PUBLIC_WELD_PROOF_PASS")
}

type proof struct {
	address                    string
	password                   *widget.TextState
	checked                    *widget.CheckboxState
	applies, toggles, rejected int
}

func (p *proof) run() error {
	_, display := os.LookupEnv("DISPLAY")
	_, wayland := os.LookupEnv("WAYLAND_DISPLAY")
	if os.Getenv("WELD_ATSPI_PUBLIC_PROOF") != "1" || !strings.HasPrefix(p.address, "unix:") ||
		p.address != os.Getenv("DBUS_SESSION_BUS_ADDRESS") || display || wayland ||
		os.Getenv("GSETTINGS_BACKEND") != "memory" || os.Getenv("SDL_VIDEODRIVER") != "dummy" ||
		os.Getenv("SDL_VIDEO_DRIVER") != "dummy" || os.Getenv("SDL_RENDER_DRIVER") != "software" {
		return errors.New("not a headless private registry environment; use private-registry-proof.sh")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	err := weld.Run(weld.Options{
		Title: "Public proof window", Width: 240, Height: 200,
		Backend: weld.BackendRenderer, AccessibilityName: appName,
	}, func(w *weld.Window) (ui.Element, error) {
		root := p.build()
		go func() {
			c := registryClient{ctx: ctx, address: p.address}
			done <- errors.Join(c.verify(), w.Close())
		}()
		return root, nil
	})
	if err != nil {
		return err
	}
	if err := <-done; err != nil {
		return err
	}
	// Read widget-owned state only after Run returns and UI callbacks are done.
	if p.applies != 1 || p.toggles != 1 || !p.checked.Checked() || p.rejected != 0 {
		return fmt.Errorf("unexpected callbacks or state: apply=%d toggle=%d checked=%t disabled=%d", p.applies, p.toggles, p.checked.Checked(), p.rejected)
	}
	if p.password.Text() != secret {
		return errors.New("the password changed")
	}
	c := registryClient{ctx: ctx, address: p.address}
	c.waitChildren(registry, false)
	return c.err
}

func (p *proof) build() ui.Element {
	style := widget.DefaultStyle()
	apply := widget.NewButton("apply", "Apply changes", style, func() { p.applies++ })
	p.checked = widget.NewCheckboxState()
	check := widget.NewCheckbox("remember", "Remember account", p.checked, style, func(bool) { p.toggles++ })
	disabled := widget.NewButton("disabled", "Unavailable", style, func() { p.rejected++ })
	disabled.SetStateMetadata(ui.StateMetadata{Disabled: true})
	entry := widget.NewInputBox("email", widget.NewTextState(), style, nil)
	entry.SetAccessibleName("Email address")
	p.password = widget.NewTextState()
	p.password.SetText(secret)
	password := widget.NewPasswordBox("password", p.password, style, nil)
	password.SetAccessibleName("Account password")

	return &clippedGrid{Grid: ui.NewGrid("proof", 5, 1,
		ui.GridCell{Row: 0, Element: apply},
		ui.GridCell{Row: 1, Element: check},
		ui.GridCell{Row: 2, Element: disabled},
		ui.GridCell{Row: 3, Element: entry},
		ui.GridCell{Row: 4, Element: password},
	)}
}

// The grid gives each row a 240×40 box. This paint-only viewport cuts the
// first row at the left, right and top without shrinking its layout box.
type clippedGrid struct{ *ui.Grid }

func (g *clippedGrid) Paint(frame *ui.PaintContext) {
	view := frame.Child(ui.Point{})
	view.SetClip(ui.Rect{X: 12, Y: 6, Width: 180, Height: 190})
	g.Grid.Paint(view)
	frame.Append(view.Commands())
}

type objectRef struct{ bus, path string }

var (
	registry  = objectRef{"org.a11y.atspi.Registry", rootPath}
	reference = regexp.MustCompile(`^\('(:[0-9]+\.[0-9]+)', objectpath '(/[A-Za-z0-9_/]+)'\)$`)
)

// The client learns the application's bus name and object paths from AT-SPI,
// not from the application or from Weld's object path encoding.
type registryClient struct {
	ctx     context.Context
	address string
	err     error
}

func (c *registryClient) verify() error {
	app := c.parseRef(c.waitChildren(registry, true), "([", "],)")
	if c.err == nil && app.path != rootPath {
		return fmt.Errorf("unexpected application root %q", app.path)
	}
	c.expect(app, properties+".Get", "(<'"+appName+"'>,)", accessible, "Name")
	group := c.parseRef(c.waitChildren(app, true), "([", "],)")
	if c.err == nil && group.bus != app.bus {
		return errors.New("application returned a child on a different bus name")
	}
	// The group can appear before the first presented frame exposes its controls.
	c.waitChildren(group, true)
	c.expect(group, properties+".Get", "(<5>,)", accessible, "ChildCount")
	var nodes [5]objectRef
	for i, name := range []string{"Apply changes", "Remember account", "Unavailable", "Email address", "Account password"} {
		node := c.parseRef(c.call(group, accessible+".GetChildAtIndex", fmt.Sprint(i)), "(", ",)")
		if c.err == nil && node.bus != app.bus {
			return fmt.Errorf("control %d has a different bus name", i)
		}
		c.expect(node, properties+".Get", "(<'"+name+"'>,)", accessible, "Name")
		nodes[i] = node
	}
	apply, check, disabled, entry, password := nodes[0], nodes[1], nodes[2], nodes[3], nodes[4]
	c.expect(entry, accessible+".GetRole", "(uint32 79,)")
	c.expect(password, accessible+".GetRole", "(uint32 40,)")
	c.expect(check, accessible+".GetRole", "(uint32 7,)")
	c.expect(apply, component+".GetExtents", "((12, 6, 180, 34),)", "1")

	const visible = 1<<25 | 1<<30 // Showing and visible.
	const interactive = visible | 1<<8 | 1<<11 | 1<<24
	const focused, checked, checkable = 1 << 12, 1 << 4, 1 << (41 - 32)
	c.state(password, interactive, 0)
	c.expect(password, component+".GrabFocus", "(true,)")
	c.state(password, interactive|focused, 0)
	c.expect(password, accessible+".GetInterfaces", "(['"+accessible+"', '"+component+"'],)")
	c.expect(password, accessible+".GetAttributes", "(@a{ss} {},)")
	c.call(password, properties+".GetAll", accessible)
	wire := c.call(password, "org.freedesktop.DBus.Introspectable.Introspect")
	for _, suffix := range []string{"Text", "EditableText", "Value"} {
		iface := "org.a11y.atspi." + suffix
		if strings.Contains(wire, iface) {
			return fmt.Errorf("password introspection exposed %s", iface)
		}
		c.deny(password, properties+".GetAll", []string{iface}, "UnknownInterface")
	}
	// A direct call to the unexported Text API can fail at interface or method lookup.
	c.deny(password, "org.a11y.atspi.Text.GetText", []string{"0", "-1"}, "UnknownInterface", "UnknownMethod")

	c.expect(apply, component+".GrabFocus", "(true,)")
	c.state(apply, interactive|focused, 0)
	c.state(password, interactive, 0)
	c.expect(apply, action+".DoAction", "(true,)", "0")
	c.state(check, interactive, checkable)
	c.expect(check, action+".DoAction", "(true,)", "0")
	c.state(check, interactive|checked, checkable)
	c.state(disabled, visible, 0)
	c.expect(disabled, properties+".Get", "(<0>,)", action, "NActions")
	c.expect(disabled, component+".GrabFocus", "(false,)")
	c.expect(disabled, action+".DoAction", "(false,)", "0")
	return c.err
}

func (c *registryClient) waitChildren(node objectRef, present bool) string {
	for c.err == nil {
		out := c.call(node, accessible+".GetChildren")
		if c.err != nil || (out != "(@a(so) [],)") == present {
			return out
		}
		select {
		case <-c.ctx.Done():
			c.err = fmt.Errorf("waiting for children of %s %s (present=%t): %w", node.bus, node.path, present, c.ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
	return ""
}

func (c *registryClient) parseRef(out, prefix, suffix string) objectRef {
	if c.err == nil {
		inner, started := strings.CutPrefix(out, prefix)
		inner, ended := strings.CutSuffix(inner, suffix)
		if match := reference.FindStringSubmatch(inner); started && ended && match != nil {
			return objectRef{match[1], match[2]}
		}
		c.err = fmt.Errorf("expected one accessible reference, got %q", out)
	}
	return objectRef{}
}

func (c *registryClient) state(node objectRef, low, high uint32) {
	c.expect(node, accessible+".GetState", fmt.Sprintf("([uint32 %d, %d],)", low, high))
}

func (c *registryClient) expect(node objectRef, method, want string, args ...string) {
	if got := c.call(node, method, args...); c.err == nil && got != want {
		c.err = fmt.Errorf("%s %s: got %q, want %q", node.path, method, got, want)
	}
}

func (c *registryClient) call(node objectRef, method string, args ...string) string {
	out, err := c.exec(node, method, args...)
	if c.err == nil && err != nil {
		c.err = fmt.Errorf("%s %s: %w: %s", node.path, method, err, out)
	}
	return out
}

func (c *registryClient) deny(node objectRef, method string, args []string, want ...string) {
	out, err := c.exec(node, method, args...)
	if c.err != nil {
		return
	}
	remote, prefix := strings.CutPrefix(out, "Error: GDBus.Error:org.freedesktop.DBus.Error.")
	name, _, separator := strings.Cut(remote, ":")
	if err == nil || !prefix || !separator || !slices.Contains(want, name) {
		c.err = fmt.Errorf("%s %s %v: expected one of %v, got %v: %s", node.path, method, args, want, err, out)
	}
}

func (c *registryClient) exec(node objectRef, method string, args ...string) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	argv := append([]string{"call", "--address", c.address, "--timeout", "3", "--dest", node.bus,
		"--object-path", node.path, "--method", method, "--"}, args...)
	out, err := exec.CommandContext(c.ctx, "gdbus", argv...).CombinedOutput()
	if strings.Contains(string(out), secret) {
		c.err = fmt.Errorf("%s exposed a private value", method)
		return "", c.err
	}
	return strings.TrimSpace(string(out)), err
}
