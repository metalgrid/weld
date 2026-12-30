package window

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Native drag transfers", func() {
	const mime = "application/x-card-test"
	choice := ui.DropChoice{Action: ui.DragCopy, Format: mime}
	var w *window
	var platform *nativeDragPlatform
	var log []string
	var drops []ui.Drop
	var results []ui.DragResult
	var payload ui.DragData
	var accepted ui.DropChoice
	var failure error
	var offer ui.DragOffer

	BeforeEach(func() {
		log, drops, results = nil, nil, nil
		platform = &nativeDragPlatform{fakePlatform: fakePlatform{size: testViewport}, name: "window", id: nativeDragID, record: func(s string) { log = append(log, s) }}
		payload = ui.DragData{MIME: map[string]func(context.Context, io.Writer) error{
			mime: func(context.Context, io.Writer) error { Fail("the UI must not run MIME providers"); return nil },
		}}
		accepted, failure = choice, nil
		offer = drag.Offer(payload)
	})

	setup := func(limit int64, p applicationPlatform) {
		GinkgoHelper()
		if p == nil {
			p = platform
		}
		options := widget.DropOptions{
			Accept: func(o ui.DragOffer, _ ui.Point) ui.DropChoice {
				Expect(o.HasMIME(mime)).To(BeTrue())
				return accepted
			},
			Feedback: func(_ ui.Point, c ui.DropChoice) {
				if c.Action == ui.DragNone {
					log = append(log, "clear")
				}
			},
			Drop:     func(d ui.Drop) error { drops = append(drops, d); return failure },
			MaxBytes: limit,
		}
		button := widget.NewButton("button", "Item", widget.DefaultStyle(), nil)
		source := widget.NewDragSource("source", button, widget.DragOptions{
			Begin: func(ui.Point) (ui.DragData, bool) { return payload, true },
			End:   func(r ui.DragResult) { results = append(results, r) },
		})
		// The sibling has the same choice but is not the negotiated target.
		root := ui.NewRow("row", widget.NewDropTarget("target", source, options),
			widget.NewDropTarget("sibling", widget.NewButton("other", "Other", widget.DefaultStyle(), nil), options))
		var err error
		w, err = newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
	}
	send := func(phase drag.Phase, x float32, data []byte) {
		GinkgoHelper()
		event := &drag.Event{ID: nativeDragID, Phase: phase, At: ui.Point{X: x, Y: 5}, Data: data}
		if phase == drag.Enter {
			event.Offer = offer
		}
		Expect(w.routeNative(sdl3.EventResult{Drag: event})).To(Succeed())
	}
	start := func() {
		GinkgoHelper()
		for i, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerMove} {
			Expect(w.routeNative(sdl3.EventResult{
				Event:         ui.Event{Type: kind, Pointer: ui.Point{X: float32(5 + i*6), Y: 5}},
				PointerButton: sdl3.PointerButton{Device: 3, Button: uint8(sdl.ButtonLeft)},
			})).To(Succeed())
		}
	}

	It("negotiates a foreign offer, freezes once and decodes the final representation", func() {
		setup(0, nil)
		send(drag.Enter, 6, nil)
		send(drag.Motion, 7, nil)
		send(drag.Receive, 8, nil)
		Expect(w.deadlines.Next()).To(BeZero())
		send(drag.Motion, 5000, nil)
		send(drag.Leave, 5000, nil)
		send(drag.Receive, 8, nil)
		Expect(drops).To(BeEmpty())
		send(drag.Release, 8, []byte("incoming"))
		send(drag.Release, 8, []byte("duplicate"))
		Expect(log).To(Equal([]string{"window:choose:29:1", "window:choose:29:1", "window:receive:29:16777216", "clear", "window:finish:29:true"}))
		Expect(drops).To(HaveLen(1))
		Expect(drops[0]).To(Equal(ui.Drop{At: ui.Point{X: 8, Y: 5}, Offer: offer, Choice: choice, Bytes: []byte("incoming")}))
		Expect(results).To(BeEmpty())
	})

	DescribeTable("finishes a rejected foreign drop exactly once", func(limit int64, prepare, read bool, change func()) {
		setup(limit, nil)
		send(drag.Enter, 7, nil)
		if prepare {
			send(drag.Receive, 7, nil)
		}
		if change != nil {
			change()
		}
		send(drag.Release, 7, []byte("incoming"))
		send(drag.Release, 7, nil)
		Expect(drops).To(BeEmpty())
		var finishes, reads []string
		for _, call := range log {
			if strings.HasPrefix(call, "window:finish:") {
				finishes = append(finishes, call)
			}
			if strings.HasPrefix(call, "window:receive:") {
				reads = append(reads, call)
			}
		}
		Expect(finishes).To(Equal([]string{"window:finish:29:false"}))
		if read {
			Expect(reads).To(HaveLen(1))
		} else {
			Expect(reads).To(BeEmpty())
		}
	},
		Entry("negative limit", int64(-1), true, false, nil),
		Entry("oversized payload", int64(4), true, true, nil),
		Entry("missing Receive", int64(0), false, false, nil),
		Entry("changed acceptance", int64(0), true, true, func() { accepted = ui.DropChoice{} }),
	)

	It("allows a target to raise its byte limit above the default", func() {
		const limit = drag.DefaultLimit + 1
		setup(limit, nil)
		send(drag.Enter, 7, nil)
		send(drag.Receive, 7, nil)
		send(drag.Release, 7, make([]byte, limit))
		Expect(drops).To(HaveLen(1))
		Expect(drops[0].Bytes).To(HaveLen(limit))
		Expect(log).To(Equal([]string{"window:choose:29:1", "window:receive:29:16777217", "clear", "window:finish:29:true"}))
	})

	It("does not deliver data to a different target accepting the same format", func() {
		setup(12, nil)
		send(drag.Enter, 7, nil)
		send(drag.Receive, 7, nil)
		var siblingX float32
		for x := range int(testViewport.Width) {
			if w.dragHit(ui.Point{X: float32(x), Y: 5}, false).id == "sibling" {
				siblingX = float32(x)
				break
			}
		}
		Expect(siblingX).To(BeNumerically(">", 7))
		send(drag.Release, siblingX, []byte("incoming"))
		Expect(drops).To(BeEmpty())
		Expect(log).To(Equal([]string{"window:choose:29:1", "window:receive:29:12", "clear", "window:finish:29:false"}))
	})

	It("clears feedback on foreign Leave or Cancel without calling source hooks", func() {
		setup(12, nil)
		send(drag.Enter, 7, nil)
		send(drag.Leave, 0, nil)
		send(drag.Motion, 9, nil)
		send(drag.Enter, 7, nil)
		send(drag.Receive, 7, nil)
		send(drag.Cancel, 0, nil)
		send(drag.Release, 7, nil)
		Expect(log).To(Equal([]string{"window:choose:29:1", "clear", "window:choose:29:1", "window:receive:29:12", "clear"}))
		Expect(drops).To(BeEmpty())
		Expect(results).To(BeEmpty())
	})

	It("uses the same receive path for MIME between local widgets", func() {
		setup(0, nil)
		platform.onStart = func(d ui.DragData) { Expect(d.MIME).To(HaveKey(mime)) }
		offer = ui.DragOffer{}
		start()
		send(drag.Enter, 7, nil)
		send(drag.Receive, 7, nil)
		failure = errors.New("drop failed")
		send(drag.Release, 7, []byte("from source"))
		Expect(drops).To(HaveLen(1))
		Expect(drops[0].Bytes).To(Equal([]byte("from source")))
		Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragFailed, Err: failure}}))
		Expect(log).To(ContainElement("window:finish:29:false"))
	})

	It("ends a failed local writer while waiting for its data", func() {
		setup(0, nil)
		offer = ui.DragOffer{}
		start()
		send(drag.Enter, 7, nil)
		send(drag.Receive, 7, nil)
		result := ui.DragResult{Status: ui.DragFailed, Err: errors.New("write failed")}
		Expect(w.routeNative(sdl3.EventResult{Drag: &drag.Event{ID: nativeDragID, Phase: drag.Complete, Result: result}})).To(Succeed())
		Expect(results).To(Equal([]ui.DragResult{result}))
		Expect(drops).To(BeEmpty())
		Expect(w.drags.active).To(BeNil())
	})
	It("reports outbound completion once without invoking a local drop", func() {
		setup(0, nil)
		payload.Text, payload.Files, payload.Value = "a caption", []string{"/tmp/item"}, "private"
		platform.onStart = func(d ui.DragData) {
			Expect(d.Text).To(Equal(payload.Text))
			Expect(d.Files).To(Equal(payload.Files))
			Expect(d.Value).To(Equal(payload.Value))
			Expect(d.MIME).To(HaveKey(mime))
		}
		start()
		result := ui.DragResult{Action: ui.DragMove, Status: ui.DragCompleted}
		event := sdl3.EventResult{Drag: &drag.Event{ID: nativeDragID, Phase: drag.Complete, Result: result}}
		Expect(w.routeNative(event)).To(Succeed())
		Expect(w.routeNative(event)).To(Succeed())
		Expect(drops).To(BeEmpty())
		Expect(results).To(Equal([]ui.DragResult{result}))
		Expect(log).To(Equal([]string{"window:start"}))
	})

	It("preserves the transport's result when an outbound transfer is cancelled", func() {
		setup(0, &cancellingDragPlatform{platform})
		start()
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Escape"}})).To(Succeed())
		Expect(results).To(Equal([]ui.DragResult{{Action: ui.DragMove, Status: ui.DragUnconfirmed}}))
		Expect(log).To(Equal([]string{"window:start", "window:cancel-result:29"}))
	})
})
