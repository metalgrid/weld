// Command private-registry-proof exercises public Weld through AT-SPI.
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
	var err error
	marker := "AT_SPI_PUBLIC_WELD_PROOF_PASS"
	if err = p.checkEnvironment(); err == nil {
		switch {
		case len(os.Args) == 1:
			err = p.run()
		case slices.Equal(os.Args[1:], []string{"--multiwindow"}):
			marker = "AT_SPI_MULTIWINDOW_PROOF_PASS"
			err = p.runMultiwindow()
		default:
			err = errors.New("unexpected proof arguments")
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), secret) {
			err = errors.New("private value reached a proof error")
		}
		fmt.Fprintln(os.Stderr, "public registry proof:", err)
		os.Exit(1)
	}
	fmt.Println(marker)
}

type proof struct {
	address                    string
	password                   *widget.TextState
	checked                    *widget.CheckboxState
	applies, toggles, rejected int
}

func (p *proof) checkEnvironment() error {
	_, display := os.LookupEnv("DISPLAY")
	_, wayland := os.LookupEnv("WAYLAND_DISPLAY")
	if os.Getenv("WELD_ATSPI_PUBLIC_PROOF") != "1" || !strings.HasPrefix(p.address, "unix:") ||
		p.address != os.Getenv("DBUS_SESSION_BUS_ADDRESS") || display || wayland ||
		os.Getenv("GSETTINGS_BACKEND") != "memory" || os.Getenv("SDL_VIDEODRIVER") != "dummy" ||
		os.Getenv("SDL_VIDEO_DRIVER") != "dummy" || os.Getenv("SDL_RENDER_DRIVER") != "software" {
		return errors.New("not a headless private registry environment; use private-registry-proof.sh")
	}
	return nil
}

func (p *proof) run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	err := weld.Run(weld.Options{
		Title: "Public proof window", Width: 240, Height: 240,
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

type proofRows []ui.ID

func (m proofRows) RowCount() int                { return len(m) }
func (m proofRows) RowID(i int) ui.ID            { return m[i] }
func (m proofRows) IndexOf(id ui.ID) (int, bool) { i := slices.Index(m, id); return i, i >= 0 }
func (proofRows) CellText(int, int) string       { return secret }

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

	table := widget.NewTable("table", []widget.TableColumn{{ID: "column", Title: secret}}, proofRows{"one", "two"}, style, widget.TableOptions{AccessibilityName: "Stock"})
	if err := table.Select(widget.TableCell{Row: "two", Column: "column"}); err != nil {
		panic(err)
	}
	return &clippedGrid{Grid: ui.NewGrid("proof", 6, 1,
		ui.GridCell{Row: 0, Element: apply},
		ui.GridCell{Row: 1, Element: check},
		ui.GridCell{Row: 2, Element: disabled},
		ui.GridCell{Row: 3, Element: entry},
		ui.GridCell{Row: 4, Element: password},
		ui.GridCell{Row: 5, Element: table},
	)}
}

// The grid gives each row a 240×40 box. This paint-only viewport cuts the
// first row at the left, right and top without shrinking its layout box.
type clippedGrid struct{ *ui.Grid }

func (g *clippedGrid) Paint(frame *ui.PaintContext) {
	view := frame.Child(ui.Point{})
	view.SetClip(ui.Rect{X: 12, Y: 6, Width: 180, Height: 230})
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
	c.expect(group, properties+".Get", "(<6>,)", accessible, "ChildCount")
	var nodes [6]objectRef
	for i, name := range []string{"Apply changes", "Remember account", "Unavailable", "Email address", "Account password", "Stock"} {
		node := c.parseRef(c.call(group, accessible+".GetChildAtIndex", fmt.Sprint(i)), "(", ",)")
		if c.err == nil && node.bus != app.bus {
			return fmt.Errorf("control %d has a different bus name", i)
		}
		c.expect(node, properties+".Get", "(<'"+name+"'>,)", accessible, "Name")
		nodes[i] = node
	}
	apply, check, disabled, entry, password := nodes[0], nodes[1], nodes[2], nodes[3], nodes[4]
	table := nodes[5]
	c.expect(table, accessible+".GetRole", "(uint32 55,)")
	c.expect(table, properties+".Get", "(<'Selected row 2, column 1'>,)", accessible, "Description")
	c.expect(table, component+".GrabFocus", "(true,)")
	c.expect(table, accessible+".GetInterfaces", "(['"+accessible+"', '"+component+"'],)")
	c.call(table, properties+".GetAll", accessible)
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

const multiAppName = "Weld multi-window registry proof"

type proofWindow struct {
	title         string
	width, height int
}

func (w proofWindow) open(app *weld.Application, name string, activate func()) (*weld.Window, error) {
	return app.NewWindow(weld.Options{
		Title: w.title, Width: w.width, Height: w.height,
		Backend: weld.BackendRenderer, AccessibilityName: name,
	}, func(*weld.Window) (ui.Element, error) {
		return w.root(activate), nil
	})
}

func (w proofWindow) root(activate func()) ui.Element {
	button := widget.NewButton("shared-action", w.title+" action", widget.DefaultStyle(), activate)
	return ui.NewGrid("shared-grid", 2, 1, ui.GridCell{Row: 1, Element: button})
}

func (p *proof) runMultiwindow() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	first := proofWindow{"First proof window", 240, 160}
	sibling := proofWindow{"Sibling proof window", 320, 220}
	replacement := proofWindow{"Replacement proof window", 280, 180}
	hidden := proofWindow{"Opted-out proof window", 200, 140}
	var activations []string // Written by UI callbacks and read after RunApp returns.
	done := make(chan error, 1)
	err := weld.RunApp(func(app *weld.Application) error {
		a, err := first.open(app, multiAppName, func() { activations = append(activations, first.title) })
		if err != nil {
			return err
		}
		if _, err := hidden.open(app, "", func() { activations = append(activations, hidden.title) }); err != nil {
			return err
		}
		b, err := sibling.open(app, multiAppName, func() { activations = append(activations, sibling.title) })
		if err != nil {
			return err
		}

		go func() {
			c := registryClient{ctx: ctx, address: p.address}
			verifyErr := c.verifyMultiwindow(first, sibling, replacement, func() error {
				swapped := make(chan error, 1)
				if err := a.Post(func() error {
					var host *widget.OverlayHost
					var handle *widget.OverlayHandle
					base := first.root(func() {
						activations = append(activations, "new tree")
						var err error
						handle, err = host.Show("dialog")
						if err != nil {
							activations = append(activations, "open failed")
						}
					})
					menu := widget.NewMenu("proof-menu", widget.DefaultStyle(),
						widget.MenuItem{ID: "dismiss", Label: "Dismiss proof", Execute: func() {
							if !handle.Open() {
								activations = append(activations, "dismiss")
							}
						}},
						widget.MenuItem{Separator: true},
						widget.MenuItem{ID: "disabled", Label: "Unavailable", Enabled: func() bool { return false }, Execute: func() { activations = append(activations, "disabled") }},
					)
					host = widget.NewOverlayHost("layers", base, widget.Overlay{ID: "dialog", Content: menu})
					swapped <- a.SetRoot(host)
					return nil
				}); err != nil {
					return err
				}
				select {
				case err := <-swapped:
					return err
				case <-ctx.Done():
					return ctx.Err()
				}
			}, a.Close, func() error {
				// Creating the replacement must happen on the UI thread, not the client goroutine.
				created := make(chan error, 1)
				if err := b.Post(func() error {
					_, err := replacement.open(app, multiAppName, func() { activations = append(activations, replacement.title) })
					created <- err
					return nil
				}); err != nil {
					return err
				}
				select {
				case err := <-created:
					return err
				case <-ctx.Done():
					return ctx.Err()
				}
			})
			done <- errors.Join(verifyErr, app.Quit())
		}()
		return nil
	})
	if err != nil {
		return err
	}
	select {
	case err := <-done:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return fmt.Errorf("waiting for multi-window client: %w", ctx.Err())
	}
	want := []string{first.title, sibling.title, "new tree", sibling.title, "dismiss", sibling.title, replacement.title, sibling.title}
	if !slices.Equal(activations, want) {
		return fmt.Errorf("action callbacks: got %q, want %q", activations, want)
	}
	c := registryClient{ctx: ctx, address: p.address}
	c.waitChildren(registry, false)
	return c.err
}

func (c *registryClient) verifyMultiwindow(first, sibling, replacement proofWindow, swapRoot, closeFirst, replaceFirst func() error) error {
	app := c.parseRef(c.waitChildren(registry, true), "([", "],)")
	if c.err == nil && app.path != rootPath {
		return fmt.Errorf("unexpected application root %q", app.path)
	}
	c.expect(app, properties+".Get", "(<'"+multiAppName+"'>,)", accessible, "Name")
	c.expect(app, accessible+".GetRole", "(uint32 75,)")
	c.expect(app, properties+".Get", "(<'Weld'>,)", "org.a11y.atspi.Application", "ToolkitName")
	c.waitChildCount(app, 2)
	a := c.child(app, 0)
	b := c.child(app, 1)
	c.expectChildren(app, a, b) // The opted-out window must not have a frame here.
	aButton := c.verifyFrame(app, a, first, 0)
	bButton := c.verifyFrame(app, b, sibling, 1)
	if c.err == nil && (a == b || aButton == bButton) {
		return errors.New("windows with the same widget IDs shared an accessible path")
	}
	c.expect(aButton, action+".DoAction", "(true,)", "0")
	c.expect(bButton, action+".DoAction", "(true,)", "0")
	if c.err != nil {
		return c.err
	}
	if err := swapRoot(); err != nil {
		return fmt.Errorf("replace first tree: %w", err)
	}
	c.expectRetired(a, aButton)
	a = c.child(app, 0)
	c.expectChildren(app, a, b)
	aButton = c.verifyFrame(app, a, first, 0)
	if id := c.call(aButton, properties+".Get", accessible, "AccessibleId"); !strings.Contains(id, "shared-action") {
		return fmt.Errorf("missing replacement AccessibleId: %q", id)
	}
	c.expect(aButton, action+".DoAction", "(true,)", "0")
	// A covered action must not survive the transition, even after dismissal.
	c.expectRetired(a, aButton)
	dialog := c.child(app, 0)
	c.waitChildCount(dialog, 2)
	dismiss, disabled := c.child(dialog, 0), c.child(dialog, 1)
	c.expect(dismiss, accessible+".GetRole", "(uint32 43,)")
	c.expect(dismiss, properties+".Get", "(<1>,)", action, "NActions")
	c.expect(disabled, properties+".Get", "(<'Unavailable'>,)", accessible, "Name")
	c.expect(disabled, properties+".Get", "(<0>,)", action, "NActions")
	c.expect(disabled, action+".DoAction", "(false,)", "0")
	c.expect(dismiss, properties+".Get", "(<'Dismiss proof'>,)", accessible, "Name")
	c.expectChildren(b, bButton)
	c.expect(bButton, action+".DoAction", "(true,)", "0")
	c.expect(dismiss, action+".DoAction", "(true,)", "0")
	c.expectRetired(dialog, dismiss)
	c.expect(aButton, action+".DoAction", "(false,)", "0")
	a = c.child(app, 0)
	aButton = c.verifyFrame(app, a, first, 0)
	c.expectChildren(b, bButton)
	if c.err != nil {
		return c.err
	}
	if err := closeFirst(); err != nil {
		return fmt.Errorf("close first window: %w", err)
	}
	c.waitChildCount(app, 1)
	c.expectChildren(registry, app)
	c.expectChildren(app, b)
	c.expectChildren(b, bButton)
	c.expect(b, accessible+".GetIndexInParent", "(0,)")
	c.expectRetired(a, aButton)
	c.expect(bButton, action+".DoAction", "(true,)", "0")
	if c.err != nil {
		return c.err
	}
	if err := replaceFirst(); err != nil {
		return fmt.Errorf("create replacement window: %w", err)
	}
	c.waitChildCount(app, 2)
	r := c.child(app, 1)
	c.expectChildren(registry, app)
	c.expectChildren(app, b, r)
	rButton := c.verifyFrame(app, r, replacement, 1)
	if c.err == nil && (r == a || r == b || rButton == aButton || rButton == bButton) {
		return errors.New("replacement reused a live or retired accessible path")
	}
	c.expectRetired(a, aButton)
	c.expect(rButton, action+".DoAction", "(true,)", "0")
	c.expectChildren(b, bButton)
	c.expect(bButton, action+".DoAction", "(true,)", "0")
	return c.err
}

func (c *registryClient) expectRetired(frame, button objectRef) {
	c.deny(frame, accessible+".GetRole", nil, "UnknownObject")
	c.deny(button, accessible+".GetRole", nil, "UnknownObject")
	c.expect(button, action+".DoAction", "(false,)", "0")
}

func (c *registryClient) verifyFrame(app, frame objectRef, window proofWindow, index int) objectRef {
	c.expect(frame, properties+".Get", "(<'"+window.title+"'>,)", accessible, "Name")
	c.expect(frame, properties+".Get", "(<"+app.variant()+">,)", accessible, "Parent")
	c.expect(frame, accessible+".GetApplication", "("+app.variant()+",)")
	c.expect(frame, accessible+".GetRole", "(uint32 23,)")
	c.expect(frame, accessible+".GetIndexInParent", fmt.Sprintf("(%d,)", index))
	// The frame can be published before the first paint supplies the button and bounds.
	c.waitChildCount(frame, 1)
	c.expect(frame, component+".GetExtents", fmt.Sprintf("((0, 0, %d, %d),)", window.width, window.height), "1")
	button := c.child(frame, 0)
	c.expectChildren(frame, button)
	c.expect(button, properties+".Get", "(<'"+window.title+" action'>,)", accessible, "Name")
	c.expect(button, properties+".Get", "(<"+frame.variant()+">,)", accessible, "Parent")
	c.expect(button, accessible+".GetApplication", "("+app.variant()+",)")
	c.expect(button, accessible+".GetRole", "(uint32 43,)")
	c.expect(button, component+".GetExtents", fmt.Sprintf("((0, %d, %d, %d),)", window.height/2, window.width, window.height/2), "1")
	c.expect(button, properties+".Get", "(<1>,)", action, "NActions")
	return button
}

func (c *registryClient) child(parent objectRef, index int) objectRef {
	child := c.parseRef(c.call(parent, accessible+".GetChildAtIndex", fmt.Sprint(index)), "(", ",)")
	if c.err == nil && (child.bus != parent.bus || child.path == rootPath) {
		c.err = fmt.Errorf("%s child %d: unexpected accessible reference %v", parent.path, index, child)
	}
	return child
}

func (ref objectRef) variant() string {
	return fmt.Sprintf("('%s', objectpath '%s')", ref.bus, ref.path)
}

func (c *registryClient) expectChildren(parent objectRef, children ...objectRef) {
	items := make([]string, len(children))
	for i, child := range children {
		items[i] = child.variant()
		if i > 0 {
			// gdbus prints the objectpath type only on the first tuple in an array.
			items[i] = strings.Replace(items[i], "objectpath ", "", 1)
		}
	}
	c.expect(parent, accessible+".GetChildren", "(["+strings.Join(items, ", ")+"],)")
}

func (c *registryClient) waitChildCount(node objectRef, count int) {
	want := fmt.Sprintf("(<%d>,)", count)
	for c.err == nil {
		got := c.call(node, properties+".Get", accessible, "ChildCount")
		if c.err != nil || got == want {
			return
		}
		select {
		case <-c.ctx.Done():
			c.err = fmt.Errorf("waiting for %s ChildCount: got %s, want %s: %w", node.path, got, want, c.ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
}
