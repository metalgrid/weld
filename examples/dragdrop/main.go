// Command dragdrop shows application-owned moves between two Weld windows.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	flag.Parse()

	b := &board{model: newBoardModel()}
	if err := weld.RunApp(func(app *weld.Application) error {
		return b.open(app, weld.Backend(*backend))
	}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type board struct {
	model boardModel
	views [laneCount]*laneView
	drag  *gesture
}

type gesture struct {
	source    cardRef
	committed bool
}

type laneView struct {
	board  *board
	lane   lane
	window *weld.Window
	tree   laneTree

	pending *refresh
	queued  bool
}

type refresh struct {
	status string
	focus  cardID
}

func (b *board) open(app *weld.Application, backend weld.Backend) error {
	for where, name := range laneNames {
		v := &laneView{board: b, lane: lane(where)}
		b.views[where] = v
		_, err := app.NewWindow(weld.Options{
			Title: "Exhibit board / " + name, Width: 456, Height: 536, Backend: backend,
			Background: ui.Color{R: 17, G: 24, B: 39, A: 255}, AccessibilityName: "Exhibit board",
		}, v.build)
		if err != nil {
			return fmt.Errorf("dragdrop: open %s: %w", name, err)
		}
	}
	return nil
}

func (b *board) begin(source cardRef) (ui.DragData, bool) {
	if b.drag != nil || b.model.index(source) < 0 || b.views[source.lane].pending != nil {
		return ui.DragData{}, false
	}
	b.drag = &gesture{source: source}
	return ui.DragData{Value: b.drag, Actions: ui.DragMove}, true
}

func (b *board) offeredMove(offer ui.DragOffer, target insertion) (*gesture, bool) {
	g, ok := ui.DragValue[*gesture](offer)
	if !ok || g == nil || g != b.drag || g.committed || offer.Actions()&ui.DragMove == 0 {
		return nil, false
	}
	return g, b.model.canMove(g.source, target) && b.ready(g.source.lane, target.lane)
}

func (b *board) ready(src, dst lane) bool {
	return b.views[src].pending == nil && b.views[dst].pending == nil
}

func (b *board) drop(drop ui.Drop, target insertion) error {
	g, ok := b.offeredMove(drop.Offer, target)
	if !ok || drop.Choice != (ui.DropChoice{Action: ui.DragMove}) {
		return errors.New("dragdrop: drop no longer offers a valid card move")
	}
	if err := b.commit(g.source, target); err != nil {
		return err
	}
	g.committed = true
	return nil
}

func (b *board) end(source cardRef, result ui.DragResult) {
	g := b.drag
	if g == nil || g.source != source {
		return
	}
	b.drag = nil
	if !g.committed {
		status := "No move made."
		if result.Err != nil {
			status = "Drop refused. The board did not change."
			fmt.Fprintln(os.Stderr, result.Err)
		}
		b.views[source.lane].tree.status.SetText(status)
	}
	// End never changes the model. A refresh posted by Drop may have waited
	// for this callback so the runtime can finish with the old tree first.
	for _, v := range b.views {
		if v.pending != nil {
			if err := v.queueRefresh(); err != nil && !errors.Is(err, weld.ErrWindowClosed) {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
}

func (b *board) commit(source cardRef, target insertion) error {
	if !b.model.canMove(source, target) || !b.ready(source.lane, target.lane) {
		return errors.New("dragdrop: card or insertion point changed")
	}
	src, dst := b.views[source.lane], b.views[target.lane]
	// Post never runs inline. Reserve both updates before touching the model;
	// a closed destination must not make a keyboard transfer lose its row.
	if err := dst.queueRefresh(); err != nil {
		return err
	}
	oldIndex := b.model.index(source)
	if src != dst {
		if err := src.queueRefresh(); err != nil {
			return err
		}
	}
	if !b.model.move(source, target) {
		return errors.New("dragdrop: card or insertion point changed")
	}

	name := laneNames[target.lane]
	if src != dst {
		src.pending = &refresh{status: fmt.Sprintf("Card %s moved to %s.", source.id, name)}
		if rows := b.model.rows[source.lane]; len(rows) > 0 {
			src.pending.focus = rows[min(oldIndex, len(rows)-1)].id
		}
	}
	dst.pending = &refresh{status: fmt.Sprintf("Card %s placed in %s.", source.id, name), focus: source.id}
	return nil
}

func (v *laneView) queueRefresh() error {
	if v.queued {
		return nil
	}
	if err := v.window.Post(v.refresh); err != nil {
		return fmt.Errorf("dragdrop: queue %s update: %w", laneNames[v.lane], err)
	}
	v.queued = true
	return nil
}

func (v *laneView) refresh() error {
	v.queued = false
	change := v.pending
	if change == nil || v.board.drag != nil {
		return nil
	}
	updated, err := v.buildTree(change.status)
	if err != nil {
		return err
	}
	if err := v.window.SetRoot(updated.root); err != nil {
		return fmt.Errorf("dragdrop: replace %s tree: %w", laneNames[v.lane], err)
	}
	v.tree, v.pending = updated, nil
	if err := v.bindCommands(); err != nil {
		return err
	}
	if change.focus != "" {
		if err := v.window.RequestFocus(focusID(change.focus)); err != nil {
			return fmt.Errorf("dragdrop: restore card focus: %w", err)
		}
	}
	return nil
}

func (v *laneView) bindCommands() error {
	for _, row := range v.board.model.rows[v.lane] {
		scope := v.window.ShortcutsFor(focusID(row.id))
		for _, cmd := range v.commands(cardRef{v.lane, row.id}) {
			if err := scope.RegisterCommand(cmd); err != nil {
				return fmt.Errorf("dragdrop: bind %s for card %s: %w", cmd.Shortcut, row.id, err)
			}
		}
	}
	return nil
}

func (v *laneView) commands(source cardRef) []weld.Command {
	var commands []weld.Command
	for _, spec := range [...]struct {
		op               operation
		id, label, chord string
	}{
		{moveUp, "raise", "Move card up", "Ctrl+ArrowUp"},
		{moveDown, "lower", "Move card down", "Ctrl+ArrowDown"},
		{transfer, "transfer", "Move card to other window", "Ctrl+T"},
	} {
		commands = append(commands, weld.Command{
			ID: spec.id, Label: spec.label, Shortcut: spec.chord,
			Enabled: func() bool {
				_, ok := v.keyboardTarget(source, spec.op)
				return ok
			},
			Execute: func() {
				if target, ok := v.keyboardTarget(source, spec.op); ok {
					if err := v.board.commit(source, target); err != nil {
						v.tree.status.SetText("Move unavailable. The board did not change.")
						fmt.Fprintln(os.Stderr, err)
					}
				}
			},
		})
	}
	return commands
}

func (v *laneView) keyboardTarget(source cardRef, op operation) (insertion, bool) {
	b := v.board
	target, ok := b.model.commandTarget(source, op)
	return target, ok && b.drag == nil && b.ready(source.lane, target.lane)
}
