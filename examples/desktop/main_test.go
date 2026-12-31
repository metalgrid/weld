package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const closeTestChild = "weld-desktop-close-test-child"

func TestMain(m *testing.M) {
	if os.Args[0] != closeTestChild {
		os.Exit(m.Run())
	}
	// Weld runs on the startup thread, which the example locks in init.
	if err := checkDeferredClose(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestDeferredCloseDummy(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe)
	cmd.Args[0] = closeTestChild
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "DISPLAY", "WAYLAND_DISPLAY", "SDL_VIDEO_DRIVER", "SDL_VIDEODRIVER",
			"SDL_RENDER_DRIVER", "AT_SPI_BUS_ADDRESS", "DBUS_SESSION_BUS_ADDRESS", "DBUS_SYSTEM_BUS_ADDRESS":
		default:
			cmd.Env = append(cmd.Env, entry)
		}
	}
	private := t.TempDir()
	cmd.Env = append(cmd.Env, "SDL_VIDEODRIVER=dummy", "SDL_RENDER_DRIVER=software",
		"AT_SPI_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-atspi"),
		"DBUS_SESSION_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-session"),
		"DBUS_SYSTEM_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-system"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("dummy close child: %v (context: %v)\n%s", err, ctx.Err(), out)
	}
}

func checkDeferredClose() error {
	d := &desktop{savedTitle: "Field notes"}
	options := d.options()
	options.Backend = weld.BackendRenderer
	options.AccessibilityName = ""
	onClose := options.OnCloseRequest
	var w *weld.Window
	var vetoed *weld.CloseRequest
	accepted := false
	options.OnCloseRequest = func(request *weld.CloseRequest) weld.CloseDecision {
		decision := onClose(request)
		// Respond only after the close callback returns CloseDefer.
		if err := w.Post(func() error {
			if decision != weld.CloseDefer || d.pendingClose != request || !d.closePrompt.Open() {
				return fmt.Errorf("dirty close did not open a pending prompt: decision %v", decision)
			}
			if vetoed == nil {
				if !activateVisible(d.host, "keep-window") {
					return errors.New("could not activate Keep editing")
				}
				if d.closePrompt.Open() || d.pendingClose != nil || !d.dirtyDraft() || d.draft.Text() != "Unsaved notes" {
					return errors.New("veto did not restore the dirty editor")
				}
				vetoed = request
				// Resolve queues the veto. Wait for its turn before requesting again.
				return w.Post(func() error {
					if !activateVisible(d.host, "request-close") {
						return errors.New("could not request close again after veto")
					}
					return nil
				})
			}
			if err := vetoed.Resolve(true); !errors.Is(err, weld.ErrCloseRequestExpired) {
				return fmt.Errorf("stale close reply: got %v, want ErrCloseRequestExpired", err)
			}
			accepted = activateVisible(d.host, "discard-and-close") && d.pendingClose == nil
			if !accepted || d.savedTitle != "Field notes" {
				return errors.New("Discard and close did not accept the request without saving")
			}
			return nil
		}); err != nil {
			// Test failure: exit the window instead of leaving the child waiting.
			fmt.Fprintln(os.Stderr, err)
			return weld.CloseAccept
		}
		return decision
	}
	if err := weld.Run(options, func(window *weld.Window) (ui.Element, error) {
		w = window
		root, err := d.build(w)
		if err != nil {
			return nil, err
		}
		return root, w.Post(func() error {
			d.editDraft()
			d.draft.SetText("Unsaved notes")
			if !activateVisible(root, "request-close") {
				return errors.New("could not activate Close window")
			}
			return nil
		})
	}); err != nil {
		return err
	}
	if !accepted {
		return errors.New("window exited before a deferred close was accepted")
	}
	return nil
}

func activateVisible(e ui.Element, id ui.ID) bool {
	if e.ID() == id {
		return e.HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Key: "Enter", Target: id})
	}
	activated := false
	if children, ok := e.(ui.InputChildrenProvider); ok {
		children.InputChildren(func(child ui.Element, shown bool) bool {
			activated = shown && activateVisible(child, id)
			return !activated
		})
	}
	return activated
}

func TestDesktopWorkspace(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Desktop workspace")
}

var _ = Describe("Desktop workspace", func() {
	var d *desktop
	var root ui.Element

	BeforeEach(func() {
		d = &desktop{savedTitle: "Field notes"}
		var err error
		root, err = d.build(nil)
		Expect(err).NotTo(HaveOccurred())
	})

	It("keeps named overlay controls in the tree without showing them at startup", func() {
		tree := make(workspaceTree)
		tree.discover(root, true)
		Expect(tree["open-editor"]).To(Equal(workspaceControl{"Edit draft", true}))
		Expect(tree["open-help"]).To(Equal(workspaceControl{"Quick help", true}))
		Expect(tree["draft-input"]).To(Equal(workspaceControl{"Draft title", false}))
		Expect(tree["keep-editing"]).To(Equal(workspaceControl{"Keep editing", false}))
		Expect(tree["request-close"]).To(Equal(workspaceControl{"Close window", false}))
		Expect(tree["keep-window"]).To(Equal(workspaceControl{"Keep editing", false}))
		Expect(tree["discard-and-close"]).To(Equal(workspaceControl{"Discard and close", false}))
		Expect(tree["close-help"]).To(Equal(workspaceControl{"Close help", false}))
	})

	It("lays out all workspace actions at the default window size", func() {
		size := ui.Size{Width: windowWidth, Height: windowHeight}
		_, err := root.Layout(nil, ui.Constraints{Min: size, Max: size})
		Expect(err).NotTo(HaveOccurred())
		frame := ui.NewPaintContext(ui.Point{})
		frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
		frame.EnableAccessibilityBounds()
		root.Paint(frame)
		for _, id := range []ui.ID{"open-editor", "open-help", "palette", "more"} {
			bounds, ok := frame.AccessibilityBounds(id)
			Expect(ok).To(BeTrue(), "%s has no accessible bounds", id)
			Expect(bounds.Width).To(BeNumerically(">=", 100), "%s was clipped", id)
			Expect(bounds.Height).To(BeNumerically(">=", 32), "%s was clipped", id)
		}
		_, visible := frame.AccessibilityBounds("draft-input")
		Expect(visible).To(BeFalse())
	})

	DescribeTable("keeps close controls within the default window",
		func(layer ui.ID, ids ...ui.ID) {
			_, err := d.host.Show(layer)
			Expect(err).NotTo(HaveOccurred())
			size := ui.Size{Width: windowWidth, Height: windowHeight}
			_, err = root.Layout(nil, ui.Constraints{Min: size, Max: size})
			Expect(err).NotTo(HaveOccurred())
			frame := ui.NewPaintContext(ui.Point{})
			frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
			frame.EnableAccessibilityBounds()
			root.Paint(frame)
			for _, id := range ids {
				bounds, ok := frame.AccessibilityBounds(id)
				Expect(ok).To(BeTrue(), "%s has no accessible bounds", id)
				Expect(bounds.Width).To(BeNumerically(">=", 120), "%s was clipped", id)
				Expect(bounds.Height).To(BeNumerically(">=", 32), "%s was clipped", id)
			}
		},
		Entry("editor", ui.ID(editLayer), ui.ID("request-close")),
		Entry("confirmation", ui.ID(closeLayer), ui.ID("keep-window"), ui.ID("discard-and-close")),
	)

	It("accepts a close without prompting when there are no unsaved changes", func() {
		Expect(d.options().OnCloseRequest(nil)).To(Equal(weld.CloseAccept))
		d.editDraft()
		Expect(d.options().OnCloseRequest(nil)).To(Equal(weld.CloseAccept))
		Expect(d.closePrompt).To(BeNil())
	})

	It("shows both picker actions in the existing More menu", func() {
		size := ui.Size{Width: windowWidth, Height: windowHeight}
		constraints := ui.Constraints{Min: size, Max: size}
		_, err := root.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		_, err = d.host.Show("actions")
		Expect(err).NotTo(HaveOccurred())
		_, err = root.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		tree := make(workspaceTree)
		tree.discover(root, true)
		Expect(tree).To(ContainElements(
			workspaceControl{"Pick file…", true},
			workspaceControl{"Pick directory…", true},
		))
	})

	DescribeTable("displays only a safe name for a picker selection", func(kind, path, want string) {
		var finish func(string, error)
		d.pick(kind, func(done func(string, error)) error {
			finish = done
			return nil
		})
		Expect(d.status.Accessibility().Name).To(Equal("Opening " + kind + " picker…"))
		Expect(finish).NotTo(BeNil())
		finish(path, nil)
		status := d.status.Accessibility().Name
		Expect(status).To(Equal(want))
		Expect(utf8.ValidString(status)).To(BeTrue())
		Expect(len(status)).To(BeNumerically("<=", 256))
		Expect(d.savedTitle).To(Equal("Field notes"))
	},
		Entry("file", "file", "/private/work/notes.txt", "Selected file: notes.txt"),
		Entry("directory", "directory", "/private/work/archive/", "Selected directory: archive"),
		Entry("filesystem root", "directory", "/", "Selected directory."),
		Entry("controls and invalid UTF-8", "file", "/private/work/notes\n\x1b\u202e\\\xff.txt", "Selected file: notes�����.txt"),
		Entry("long multibyte name", "directory", "/private/"+strings.Repeat("𐍈", 49), "Selected directory: "+strings.Repeat("𐍈", 48)+"…"),
		Entry("invalid relative result", "file", "private/notes.txt", "Could not pick a file."),
	)

	DescribeTable("reports picker failures without disclosing paths or error text", func(failure error, want string) {
		failure = fmt.Errorf("/private/notes.txt: %w", failure)
		d.pick("file", func(func(string, error)) error { return failure })
		Expect(d.status.Accessibility().Name).To(Equal(want))

		var finish func(string, error)
		d.pick("file", func(done func(string, error)) error {
			finish = done
			return nil
		})
		Expect(finish).NotTo(BeNil())
		finish("/private/notes.txt", failure)
		Expect(d.status.Accessibility().Name).To(Equal(want))
	},
		Entry("cancelled", weld.ErrPickerCancelled, "Selection cancelled."),
		Entry("unavailable", weld.ErrPickerUnavailable, "Picker unavailable."),
		Entry("busy", weld.ErrPickerBusy, "A picker is already open."),
		Entry("other failure", errors.New("private detail"), "Could not pick a file."),
	)

	It("centers draft text vertically in both palettes", func() {
		d.editDraft()
		const title = "A revised title"
		d.draft.SetText(title)
		size := ui.Size{Width: windowWidth, Height: windowHeight}
		for _, height := range []float32{18, 20} {
			layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
				return ui.Size{Width: float32(len(text)) * 7, Height: height}, nil
			}}
			_, err := root.Layout(layout, ui.Constraints{Min: size, Max: size})
			Expect(err).NotTo(HaveOccurred())
			frame := ui.NewPaintContext(ui.Point{})
			frame.EnableAccessibilityBounds()
			root.Paint(frame)
			field, ok := frame.AccessibilityBounds("draft-input")
			Expect(ok).To(BeTrue())
			var run ui.Rect
			for _, cmd := range frame.Commands() {
				if cmd.Type == ui.PaintText && cmd.Text == title {
					run = cmd.Rect
				}
			}
			Expect(run.Height).To(Equal(height))
			top := run.Y - field.Y
			bottom := field.Y + field.Height - run.Y - run.Height
			Expect(top).To(BeNumerically(">", 0))
			Expect(top).To(Equal(bottom))
			d.toggleTheme()
		}
	})

	It("keeps oversized drafts editable and saves a corrected title", func() {
		d.editDraft()
		d.draft.SetText(strings.Repeat("x", 257))
		d.saveDraft()
		Expect(d.edit.Open()).To(BeTrue())
		Expect(d.savedTitle).To(Equal("Field notes"))
		d.draft.SetText("  Revised  ")
		d.saveDraft()
		Expect(d.edit).To(BeNil())
		Expect(d.savedTitle).To(Equal("Revised"))
	})
	It("switches the CSS palette and updates the accessible toggle caption", func() {
		light, err := d.theme.HostStyle(d.palette)
		Expect(err).NotTo(HaveOccurred())
		d.toggleTheme()
		dark, err := d.theme.HostStyle(d.palette)
		Expect(err).NotTo(HaveOccurred())
		Expect(dark.BackgroundColor).NotTo(Equal(light.BackgroundColor))
		Expect(d.palette.Accessibility().Name).To(Equal("Use light theme"))
		Expect(d.status.Accessibility().Name).To(Equal("Dark theme active."))

		d.toggleTheme()
		again, err := d.theme.HostStyle(d.palette)
		Expect(err).NotTo(HaveOccurred())
		Expect(again.BackgroundColor).To(Equal(light.BackgroundColor))
		Expect(d.palette.Accessibility().Name).To(Equal("Use dark theme"))
	})
})

type workspaceControl struct {
	name    string
	visible bool
}

type workspaceTree map[ui.ID]workspaceControl

func (t workspaceTree) discover(e ui.Element, visible bool) {
	Expect(t).NotTo(HaveKey(e.ID()), "duplicate element ID %q", e.ID())
	control := workspaceControl{visible: visible}
	if accessible, ok := e.(ui.AccessibilityProvider); ok {
		control.name = accessible.Accessibility().Name
	}
	t[e.ID()] = control
	if children, ok := e.(ui.InputChildrenProvider); ok {
		children.InputChildren(func(child ui.Element, shown bool) bool {
			t.discover(child, visible && shown)
			return true
		})
	}
}
