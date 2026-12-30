package main

import (
	"embed"
	"fmt"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

//go:embed theme/*.css
var styles embed.FS

type laneTree struct {
	root   ui.Element
	scroll *widget.ScrollView
	status *widget.Label
}

func (v *laneView) build(w *weld.Window) (ui.Element, error) {
	v.window = w
	tree, err := v.buildTree("Ready to move cards.")
	if err != nil {
		return nil, err
	}
	v.tree = tree
	return tree.root, v.bindCommands()
}

func (v *laneView) buildTree(message string) (laneTree, error) {
	name := laneNames[v.lane]
	rows := v.board.model.rows[v.lane]
	style := widget.DefaultStyle()
	var themed []ui.Element
	label := func(class, text string) *widget.Label {
		l := widget.NewLabel(v.id(class), text, style)
		l.SetStyleClasses(class)
		themed = append(themed, l)
		return l
	}

	kicker := label("kicker", fmt.Sprintf("EXHIBIT BOARD  /  %02d", v.lane+1))
	heading := label("heading", name)
	count := label("count", fmt.Sprintf("%d cards  /  Other window: %s", len(rows), laneNames[1-v.lane]))
	pointerHelp := label("pointer-help", "Drag onto a card to insert before it. Esc cancels.")
	keyHelp := label("key-help", "Tab to a card · Ctrl+↑/↓ reorder · Ctrl+T transfer")
	status := label("status", message)

	cards := make([]ui.Element, 0, len(rows)+1)
	for _, row := range rows {
		ref := cardRef{v.lane, row.id}
		button := widget.NewButton(focusID(row.id), fmt.Sprintf("%s   /   %s", row.id, row.title), style, nil)
		button.SetStyleClasses("card")
		button.SetAccessibleName(fmt.Sprintf("Card %s: %s", row.id, row.title))
		themed = append(themed, button)
		source := widget.NewDragSource(ui.ID("drag-"+row.id), button, widget.DragOptions{
			Begin: func(ui.Point) (ui.DragData, bool) { return v.board.begin(ref) },
			End:   func(r ui.DragResult) { v.board.end(ref, r) },
		})
		cards = append(cards, v.dropSlot(ui.ID("before-"+row.id), source, row.id))
	}
	end := label("end", "＋   Drop here to append")
	cards = append(cards, v.dropSlot(v.id("append"), end, ""))
	scroll := widget.NewScrollView(v.id("scroll"), ui.NewColumn(v.id("cards"), cards...), style)
	themed = append(themed, scroll)

	theme, err := widget.LoadThemeFS(styles, "theme/base.css", "theme/light.css", "theme/dark.css", themed...)
	if err != nil {
		return laneTree{}, fmt.Errorf("dragdrop: load embedded theme: %w", err)
	}
	if err := theme.SetDark(true); err != nil {
		return laneTree{}, fmt.Errorf("dragdrop: apply dark palette: %w", err)
	}
	root := ui.NewSpaced(ui.NewColumn(v.id("board"), kicker, heading, count, pointerHelp, keyHelp, status, scroll),
		ui.Edges{Top: 20, Right: 20, Bottom: 20, Left: 20}, ui.Edges{})
	return laneTree{root: root, scroll: scroll, status: status}, nil
}

func (v *laneView) id(part string) ui.ID { return ui.ID(laneNames[v.lane] + "-" + part) }

func focusID(id cardID) ui.ID { return ui.ID("card-" + id) }

func (v *laneView) dropSlot(id ui.ID, child ui.Element, before cardID) *dropSlot {
	slot := &dropSlot{}
	target := insertion{v.lane, before}
	slot.DropTarget = widget.NewDropTarget(id, child, widget.DropOptions{
		Accept: func(offer ui.DragOffer, _ ui.Point) ui.DropChoice {
			if _, ok := v.board.offeredMove(offer, target); ok {
				return ui.DropChoice{Action: ui.DragMove}
			}
			return ui.DropChoice{}
		},
		Feedback: func(_ ui.Point, choice ui.DropChoice) { slot.highlight = choice.Action == ui.DragMove },
		Drop:     func(drop ui.Drop) error { return v.board.drop(drop, target) },
	})
	return slot
}

// dropSlot keeps the same target mounted while feedback changes. The line
// does not take input or change the row's layout, even inside a ScrollView.
type dropSlot struct {
	*widget.DropTarget
	size      ui.Size
	highlight bool
}

func (s *dropSlot) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	size, err := s.DropTarget.Layout(ctx, c)
	s.size = size
	return size, err
}

func (s *dropSlot) Paint(ctx *ui.PaintContext) {
	s.DropTarget.Paint(ctx)
	if s.highlight && s.size.Width > 12 && s.size.Height >= 4 {
		ctx.Add(ui.PaintCommand{Type: ui.PaintRect,
			Rect:  ui.Rect{X: 6, Y: 2, Width: s.size.Width - 12, Height: 3},
			Color: ui.Color{R: 111, G: 244, B: 204, A: 255},
		})
	}
}
