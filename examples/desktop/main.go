// Command desktop demonstrates Weld's public desktop interaction APIs.
package main

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

//go:embed theme/*.css
var styles embed.FS

const (
	workspaceName = "Weld Desktop Workspace"
	windowWidth   = 640
	windowHeight  = 360
	editLayer     = "edit-draft"
	confirmLayer  = "confirm-discard"
	closeLayer    = "confirm-close"
	helpLayer     = "quick-help"
)

func init() { runtime.LockOSThread() }

func main() {
	d := &desktop{savedTitle: "Field notes"}
	if err := weld.Run(d.options(), d.build); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type desktop struct {
	host                   *widget.OverlayHost
	edit, confirm, help    *widget.OverlayHandle
	closePrompt            *widget.OverlayHandle
	pendingClose           *weld.CloseRequest
	theme                  *widget.FileTheme
	dark                   bool
	palette                *widget.Button
	draft                  widget.TextState
	savedTitle             string
	title, status, caption *widget.Label
}

func (d *desktop) options() weld.Options {
	return weld.Options{
		Title: workspaceName, AccessibilityName: workspaceName,
		Width: windowWidth, Height: windowHeight,
		OnCloseRequest: d.onCloseRequest,
	}
}

func (d *desktop) build(w *weld.Window) (ui.Element, error) {
	style := widget.DefaultStyle()
	var themed []ui.Element
	label := func(id ui.ID, text string) *widget.Label {
		l := widget.NewLabel(id, text, style)
		l.SetAccessibleName(text)
		themed = append(themed, l)
		return l
	}
	button := func(id ui.ID, text string, action func()) *widget.Button {
		b := widget.NewButton(id, text, style, action)
		themed = append(themed, b)
		return b
	}
	panel := func(id ui.ID, children ...ui.Element) *widget.ScrollView {
		p := widget.NewScrollView(id, ui.NewColumn(id+"-body", children...), style)
		themed = append(themed, p)
		return p
	}

	d.title = label("draft-title", d.savedTitle)
	d.status = label("status", "Ready to edit.")
	d.palette = button("palette", "Use dark theme", d.toggleTheme)
	helpButton := button("open-help", "Quick help", func() { d.show(helpLayer, &d.help) })
	anchor := widget.NewAnchor("help-anchor", helpButton)
	actions := widget.NewMenu("draft-menu", style,
		widget.MenuItem{ID: "edit", Label: "Edit draft", Execute: d.editDraft},
		widget.MenuItem{ID: "history", Label: "Version history", Enabled: func() bool { return false }},
		widget.MenuItem{Separator: true},
		widget.MenuItem{ID: "theme", Label: "Switch theme", Execute: d.toggleTheme},
		widget.MenuItem{ID: "pick-file", Label: "Pick file…", Execute: func() { d.pick("file", w.PickFile) }},
		widget.MenuItem{ID: "pick-directory", Label: "Pick directory…", Execute: func() { d.pick("directory", w.PickDirectory) }},
	)
	themed = append(themed, actions)
	more := widget.NewAnchor("more-anchor", button("more", "More actions", func() {
		if _, err := d.host.Show("actions"); err != nil {
			d.report(err)
		}
	}))
	base := panel("workspace",
		label("masthead", "WELD  /  DESKTOP WORKSPACE"),
		label("workspace-title", "Draft studio"),
		label("intro", "Edit a local draft or explore keyboard shortcuts."),
		label("draft-caption", "CURRENT DRAFT"), d.title,
		ui.NewRow("workspace-actions", button("open-editor", "Edit draft", d.editDraft), anchor, d.palette, more),
		d.status,
	)

	field := widget.NewInputBox("draft-input", &d.draft, style, nil)
	field.SetAccessibleName("Draft title")
	themed = append(themed, field)
	d.caption = label("input-caption", "Draft title")
	dialog := panel("editor",
		label("editor-title", "Edit draft"),
		d.caption, field,
		ui.NewRow("edit-actions",
			button("save", "Save draft", d.saveDraft),
			button("review-discard", "Discard…", func() { d.show(confirmLayer, &d.confirm) }),
			button("request-close", "Close window", func() {
				if err := w.RequestClose(); err != nil {
					d.report(fmt.Errorf("desktop: request close: %w", err))
				}
			})),
	)
	keep := button("keep-editing", "Keep editing", func() { d.confirm.Close() })
	confirmation := panel("confirmation",
		label("confirm-title", "Discard changes?"),
		label("confirm-message", "The saved title will stay as it is."),
		ui.NewRow("confirm-actions", keep, button("discard", "Discard changes", d.discardDraft)),
	)
	keepWindow := button("keep-window", "Keep editing", func() { d.answerClose(false) })
	closeConfirmation := panel("close-confirmation",
		label("close-title", "Close without saving?"),
		label("close-message", "Unsaved changes to this draft will be lost."),
		ui.NewRow("close-actions", keepWindow,
			button("discard-and-close", "Discard and close", func() { d.answerClose(true) })),
	)
	closeHelp := button("close-help", "Close help", func() { d.help.Close() })
	help := widget.NewPopover("help", ui.NewColumn("help-body",
		label("help-title", "Keyboard shortcuts"),
		label("help-tab", "Tab moves between controls."),
		label("help-escape", "Esc closes the top layer."),
		closeHelp,
	), style)
	themed = append(themed, help)

	// The same tree stays mounted as layers open and close.
	d.host = widget.NewOverlayHost("desktop", base,
		widget.Overlay{ID: "actions", Content: actions, Anchor: more, Context: true},
		widget.Overlay{ID: editLayer, Content: dialog, InitialFocus: field.ID(),
			CanDismiss: func() bool { return !d.dirtyDraft() },
			OnDismiss:  func() { d.edit = nil }},
		widget.Overlay{ID: confirmLayer, Content: confirmation, InitialFocus: keep.ID(),
			OnDismiss: func() { d.confirm = nil }},
		widget.Overlay{ID: closeLayer, Content: closeConfirmation, InitialFocus: keepWindow.ID(),
			CanDismiss: func() bool { return d.resolveClose(false) },
			OnDismiss:  func() { d.closePrompt = nil }},
		widget.Overlay{ID: helpLayer, Content: help, InitialFocus: closeHelp.ID(), Anchor: anchor,
			OnDismiss: func() { d.help = nil }},
	)
	theme, err := widget.LoadThemeFS(styles, "theme/base.css", "theme/light.css", "theme/dark.css", append(themed, d.host)...)
	if err != nil {
		return nil, fmt.Errorf("desktop: load theme: %w", err)
	}
	d.theme = theme
	return d.host, nil
}

func (d *desktop) show(id ui.ID, handle **widget.OverlayHandle) bool {
	opened, err := d.host.Show(id)
	if err != nil {
		d.report(fmt.Errorf("desktop: open %s: %w", id, err))
		return false
	}
	*handle = opened
	return true
}

func (d *desktop) editDraft() {
	if d.show(editLayer, &d.edit) {
		d.draft.SetText(d.savedTitle)
		d.setCaption("Draft title")
	}
}

func (d *desktop) dirtyDraft() bool {
	return d.edit.Open() && d.draft.Text() != d.savedTitle
}

func (d *desktop) onCloseRequest(request *weld.CloseRequest) weld.CloseDecision {
	if !d.dirtyDraft() {
		return weld.CloseAccept
	}
	if d.pendingClose != nil || !d.show(closeLayer, &d.closePrompt) {
		return weld.CloseVeto
	}
	d.pendingClose = request
	return weld.CloseDefer
}

func (d *desktop) answerClose(accept bool) {
	if d.resolveClose(accept) {
		d.closePrompt.Close()
	}
}

func (d *desktop) resolveClose(accept bool) bool {
	if d.pendingClose == nil {
		return true
	}
	// Only Resolve is goroutine-safe. The buttons and dismissal guard keep
	// the overlay and its pending request on the UI thread.
	if err := d.pendingClose.Resolve(accept); err != nil && !errors.Is(err, weld.ErrCloseRequestExpired) {
		d.report(fmt.Errorf("desktop: resolve close: %w", err))
		return false
	}
	// A stale request cannot close the window; its prompt is no longer useful.
	d.pendingClose = nil
	return true
}

func (d *desktop) setCaption(text string) {
	d.caption.SetText(text)
	d.caption.SetAccessibleName(text)
}

func (d *desktop) saveDraft() {
	title := strings.TrimSpace(d.draft.Text())
	// A single GPU label accepts up to 256 UTF-8 bytes.
	if utf8.RuneCountInString(title) > 64 {
		d.setCaption("Draft title: use at most 64 characters.")
		return
	}
	if d.edit.Close() {
		d.savedTitle = cmp.Or(strings.Clone(title), "Untitled draft")
		d.title.SetText(d.savedTitle)
		d.title.SetAccessibleName(d.savedTitle)
		d.setStatus("Draft saved.")
	}
}

func (d *desktop) discardDraft() {
	if d.confirm.Close() && d.edit.Close() {
		d.setStatus("Changes discarded.")
	}
}

func (d *desktop) toggleTheme() {
	if err := d.theme.SetDark(!d.dark); err != nil {
		d.report(fmt.Errorf("desktop: switch palette: %w", err))
		return
	}
	d.dark = !d.dark
	if d.dark {
		d.palette.SetText("Use light theme")
		d.setStatus("Dark theme active.")
	} else {
		d.palette.SetText("Use dark theme")
		d.setStatus("Light theme active.")
	}
}

func (d *desktop) pick(kind string, start func(func(string, error)) error) {
	finish := func(path string, err error) {
		// Picker errors may contain private paths. Show fixed messages, not the error text.
		switch {
		case errors.Is(err, weld.ErrPickerCancelled):
			d.setStatus("Selection cancelled.")
		case errors.Is(err, weld.ErrPickerUnavailable):
			d.setStatus("Picker unavailable.")
		case errors.Is(err, weld.ErrPickerBusy):
			d.setStatus("A picker is already open.")
		case err != nil || !filepath.IsAbs(path):
			d.setStatus("Could not pick a " + kind + ".")
		default:
			if name := pickerBasename(path); name != "" {
				d.setStatus("Selected " + kind + ": " + name)
			} else {
				d.setStatus("Selected " + kind + ".")
			}
		}
	}
	d.setStatus("Opening " + kind + " picker…")
	if err := start(finish); err != nil {
		finish("", err)
	}
}

func pickerBasename(path string) string {
	base := filepath.Base(path)
	if base == string(filepath.Separator) || base == "." || base == ".." {
		return ""
	}
	// Leave room for the status prefix in the GPU label's 256-byte budget.
	const maxRunes = 48
	var name strings.Builder
	count := 0
	for _, r := range base {
		if count == maxRunes {
			name.WriteRune('…')
			break
		}
		if !unicode.IsPrint(r) || r == '\\' {
			r = '�'
		}
		name.WriteRune(r)
		count++
	}
	return name.String()
}

func (d *desktop) report(err error) {
	fmt.Fprintln(os.Stderr, err)
	d.setStatus(err.Error())
}

func (d *desktop) setStatus(text string) {
	d.status.SetText(text)
	d.status.SetAccessibleName(text)
}
