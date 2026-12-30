package drag_test

import (
	"context"
	"io"
	"testing"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
)

func TestPrivateOffer(t *testing.T) {
	type row struct{ ID int }
	v := &row{42}
	data := ui.DragData{Value: v, Files: []string{"/tmp/item"}, Text: "title", MIME: map[string]func(context.Context, io.Writer) error{"image/png": func(context.Context, io.Writer) error { return nil }}}
	offer := drag.Offer(data)
	delete(data.MIME, "image/png")
	got, ok := ui.DragValue[*row](offer)
	if !ok || got != v || offer.Actions() != ui.DragCopy || !offer.HasFiles() || !offer.HasText() || !offer.HasMIME("image/png") {
		t.Fatal("lost offer metadata or private identity")
	}
	if _, ok := ui.DragValue[row](offer); ok {
		t.Fatal("unexpected type conversion")
	}
	if drag.Allows(offer, ui.DropChoice{Action: ui.DragMove}) || !drag.Allows(offer, ui.DropChoice{Action: ui.DragCopy}) {
		t.Fatal("wrong default action")
	}
}

func TestChoice(t *testing.T) {
	offer := drag.Offer(ui.DragData{Text: "hello", Actions: ui.DragMove | ui.DragCopy})
	for _, choice := range []ui.DropChoice{{}, {Action: ui.DragCopy}, {Action: ui.DragMove, Format: ui.DropFiles}, {Action: ui.DragCopy | ui.DragMove, Format: ui.DropText}, {Action: ui.DragCopy, Format: "image/png"}} {
		if drag.Allows(offer, choice) {
			t.Errorf("accepted unavailable choice %+v", choice)
		}
	}
	if !drag.Allows(offer, ui.DropChoice{Action: ui.DragMove, Format: ui.DropText}) {
		t.Fatal("refused available text move")
	}
}
