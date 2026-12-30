package window

import (
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const nativeDragID = 29

type nativeDragPlatform struct {
	fakePlatform
	id      uint64
	name    string
	record  func(string)
	onStart func(ui.DragData)
}

func (p *nativeDragPlatform) ReceiveDrag(id uint64, limit int64) {
	p.record(fmt.Sprintf("%s:receive:%d:%d", p.name, id, limit))
}

type cancellingDragPlatform struct{ *nativeDragPlatform }

func (p *cancellingDragPlatform) CancelDragResult(id uint64) ui.DragResult {
	p.record(fmt.Sprintf("%s:cancel-result:%d", p.name, id))
	return ui.DragResult{Action: ui.DragMove, Status: ui.DragUnconfirmed}
}

func (p *nativeDragPlatform) Close() error { p.record(p.name + ":close"); return nil }
func (p *nativeDragPlatform) StartDrag(data ui.DragData) uint64 {
	p.record(p.name + ":start")
	if p.onStart != nil {
		p.onStart(data)
	}
	return p.id
}

func (p *nativeDragPlatform) ChooseDrag(id uint64, choice ui.DropChoice) {
	p.record(fmt.Sprintf("%s:choose:%d:%d", p.name, id, choice.Action))
}

func (p *nativeDragPlatform) FinishDrag(id uint64, committed bool) {
	p.record(fmt.Sprintf("%s:finish:%d:%t", p.name, id, committed))
}

func (p *nativeDragPlatform) CancelDrag(id uint64) {
	p.record(fmt.Sprintf("%s:cancel:%d", p.name, id))
}

var _ = Describe("Native private drags", func() {
	var a *application
	var from, to *Handle
	var log []string
	var results []ui.DragResult
	var origin, receiver *nativeDragPlatform
	var receiverHost *widget.OverlayHost
	var accept func(ui.Point) ui.DropChoice
	var drop func(ui.Drop) error
	var begin func()

	record := func(s string) { log = append(log, s) }
	BeforeEach(func() {
		log, results, from, to = nil, nil, nil, nil
		begin = func() {}
		accept = func(ui.Point) ui.DropChoice { return ui.DropChoice{Action: ui.DragMove} }
		drop = func(ui.Drop) error { return nil }
		origin = &nativeDragPlatform{fakePlatform: fakePlatform{size: testViewport}, name: "origin", id: nativeDragID, record: record}
		receiver = &nativeDragPlatform{fakePlatform: fakePlatform{size: testViewport}, name: "receiver", record: record}
		a = newApplication(func(applicationWindowOptions) (applicationPlatform, error) {
			if from == nil {
				return origin, nil
			}
			return receiver, nil
		}, func() error { return nil }, func() bool { return true })
	})

	target := func(child ui.Element) ui.Element {
		return widget.NewDropTarget("target", child, widget.DropOptions{
			Accept: func(o ui.DragOffer, p ui.Point) ui.DropChoice {
				v, ok := ui.DragValue[string](o)
				Expect(ok).To(BeTrue())
				Expect(v).To(Equal("private"))
				Expect(o.HasText()).To(BeTrue())
				record(fmt.Sprintf("hit:%g", p.X))
				return accept(p)
			},
			Feedback: func(_ ui.Point, c ui.DropChoice) {
				if c.Action == ui.DragNone {
					record("clear")
				} else {
					record("show")
				}
			},
			Drop: func(d ui.Drop) error {
				record(fmt.Sprintf("drop:%g", d.At.X))
				return drop(d)
			},
		})
	}
	source := func() ui.Element {
		child := widget.NewButton("button", "Item", widget.DefaultStyle(), func() { record("click") })
		return widget.NewDragSource("source", child, widget.DragOptions{
			Begin: func(ui.Point) (ui.DragData, bool) {
				record("begin")
				begin()
				return ui.DragData{Value: "private", Text: "external", Actions: ui.DragCopy | ui.DragMove}, true
			},
			End: func(r ui.DragResult) { record("end"); results = append(results, r) },
		})
	}
	run := func(loop func() error) {
		GinkgoHelper()
		Expect(a.run(func() (err error) {
			from, err = a.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) { return source(), nil })
			if err != nil {
				return err
			}
			to, err = a.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) {
				base := target(widget.NewButton("button", "Here", widget.DefaultStyle(), nil))
				panel := widget.NewButton("panel", "Modal", widget.DefaultStyle(), nil)
				receiverHost = widget.NewOverlayHost("host", base, widget.Overlay{ID: "modal", Content: panel})
				return receiverHost, nil
			})
			return err
		}, loop)).To(Succeed())
	}
	send := func(h *Handle, result sdl3.EventResult) {
		GinkgoHelper()
		Expect(a.dispatchWindow(h, func(w *window) error { return w.routeNative(result) })).To(Succeed())
	}
	press := func(kind ui.EventType, x float32) sdl3.EventResult {
		return sdl3.EventResult{Event: ui.Event{Type: kind, Pointer: ui.Point{X: x, Y: 5}}, PointerButton: sdl3.PointerButton{Device: 3, Button: uint8(sdl.ButtonLeft)}}
	}
	start := func() {
		send(from, press(ui.EventPointerDown, 5))
		send(from, press(ui.EventPointerMove, 11))
	}
	native := func(h *Handle, id uint64, phase drag.Phase, x float32) {
		GinkgoHelper()
		send(h, sdl3.EventResult{Drag: &drag.Event{ID: id, Phase: phase, At: ui.Point{X: x, Y: 5}}})
	}
	It("commits on the receiving window only at native release", func() {
		run(func() error {
			start()
			send(from, press(ui.EventPointerUp, 11))
			send(from, sdl3.EventResult{MouseLeft: true, FocusLost: true})
			native(to, nativeDragID+1, drag.Enter, 6)
			native(to, nativeDragID, drag.Enter, 7)
			native(from, nativeDragID, drag.Release, 99)
			native(to, nativeDragID, drag.Cancel, 0)
			native(to, nativeDragID+1, drag.Release, 99)
			Expect(results).To(BeEmpty())
			native(to, nativeDragID, drag.Release, 12)
			native(to, nativeDragID, drag.Release, 12)
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:7", "show", "receiver:choose:29:2", "clear", "hit:12", "drop:12", "receiver:finish:29:true", "end"}))
			Expect(results).To(Equal([]ui.DragResult{{Action: ui.DragMove, Status: ui.DragCompleted}}))
			return nil
		})
	})
	It("clears feedback and the receiver's scroll deadline on Leave, then negotiates rejection", func() {
		run(func() error {
			start()
			native(to, nativeDragID, drag.Enter, 7)
			w := to.core.Load()
			Expect(w.deadlines.Next()).NotTo(BeZero())
			native(to, nativeDragID, drag.Leave, 0)
			Expect(w.deadlines.Next()).To(BeZero())
			native(to, nativeDragID, drag.Motion, 99)
			accept = func(ui.Point) ui.DropChoice {
				return ui.DropChoice{Action: ui.DragCopy, Format: "application/x-not-offered"}
			}
			native(to, nativeDragID, drag.Enter, 8)
			native(from, nativeDragID, drag.Cancel, 0)
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:7", "show", "receiver:choose:29:2", "clear", "hit:8", "receiver:choose:29:0", "end"}))
			Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragCancelled}}))
			return nil
		})
	})
	DescribeTable("aborts an active session once before Release", func(stop string) {
		run(func() error {
			start()
			native(to, nativeDragID, drag.Enter, 7)
			switch stop {
			case "Escape":
				send(to, sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Escape"}})
			case "close origin":
				Expect(a.nativeClose(from)).To(Succeed())
			case "close receiver":
				Expect(a.nativeClose(to)).To(Succeed())
			case "disable origin":
				Expect(from.core.Load().router.SetDisabled("source", true)).To(Succeed())
				native(to, nativeDragID, drag.Motion, 8)
			case "disable receiver":
				Expect(to.core.Load().router.SetDisabled("target", true)).To(Succeed())
				native(to, nativeDragID, drag.Motion, 8)
			case "replace receiver":
				Expect(to.core.Load().replaceRoot(&testElement{id: "replacement"})).To(Succeed())
			case "receiver modal":
				_, err := receiverHost.Show("modal")
				Expect(err).NotTo(HaveOccurred())
				native(to, nativeDragID, drag.Motion, 8)
			}
			native(to, nativeDragID, drag.Release, 9)
			Expect(log).To(ContainElements("origin:cancel:29", "clear", "end"))
			Expect(log).NotTo(ContainElement(HavePrefix("drop:")))
			Expect(log).NotTo(ContainElement(ContainSubstring(":finish:")))
			Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragCancelled}}))
			return nil
		})
	}, Entry("Escape in receiver", "Escape"), Entry("origin close", "close origin"), Entry("receiver close", "close receiver"),
		Entry("source disable", "disable origin"), Entry("target disable", "disable receiver"),
		Entry("receiver root replacement", "replace receiver"), Entry("receiver overlay change", "receiver modal"))
	It("rejects Release when the receiver's current bounds no longer contain it", func() {
		run(func() error {
			start()
			native(to, nativeDragID, drag.Enter, 7)
			receiver.size.Width = 8
			send(to, sdl3.EventResult{GeometryChanged: true})
			native(to, nativeDragID, drag.Release, 9)
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:7", "show", "receiver:choose:29:2", "clear", "receiver:finish:29:false", "end"}))
			Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragCancelled}}))
			return nil
		})
	})
	It("rejects a Release whose action changed after negotiation", func() {
		run(func() error {
			start()
			native(to, nativeDragID, drag.Enter, 7)
			accept = func(ui.Point) ui.DropChoice { return ui.DropChoice{Action: ui.DragCopy} }
			native(to, nativeDragID, drag.Release, 9)
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:7", "show", "receiver:choose:29:2", "clear", "hit:9", "receiver:finish:29:false", "end"}))
			Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragCancelled}}))
			return nil
		})
	})
	It("finishes rejected Release once if Accept closes the receiver", func() {
		run(func() error {
			start()
			native(to, nativeDragID, drag.Enter, 7)
			accept = func(ui.Point) ui.DropChoice {
				Expect(to.Close()).To(Succeed())
				return ui.DropChoice{Action: ui.DragMove}
			}
			native(to, nativeDragID, drag.Release, 9)
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:7", "show", "receiver:choose:29:2", "clear", "hit:9", "receiver:finish:29:false", "end", "receiver:close"}))
			Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragCancelled}}))
			return nil
		})
	})
	It("finishes a failed Drop even if the Drop closes the origin", func() {
		run(func() error {
			failure := errors.New("commit rejected")
			drop = func(ui.Drop) error { Expect(from.Close()).To(Succeed()); return failure }
			start()
			native(to, nativeDragID, drag.Enter, 7)
			native(to, nativeDragID, drag.Release, 9)
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:7", "show", "receiver:choose:29:2", "clear", "hit:9", "drop:9", "receiver:finish:29:false", "end", "origin:close"}))
			Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragFailed, Err: failure}}))
			return nil
		})
	})
	It("ends a successful Begin that closed the source without starting native transport", func() {
		run(func() error {
			begin = func() { Expect(from.Close()).To(Succeed()) }
			start()
			Expect(log).To(Equal([]string{"begin", "end", "origin:close"}))
			Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragCancelled}}))
			return nil
		})
	})
	DescribeTable("supports a standalone window", func(id uint64) {
		origin.id = id
		w, err := newWindow(origin, target(source()))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.routeNative(press(ui.EventPointerDown, 5))).To(Succeed())
		Expect(w.routeNative(press(ui.EventPointerMove, 11))).To(Succeed())
		Expect(w.routeNative(press(ui.EventPointerUp, 12))).To(Succeed())
		if id == 0 {
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:11", "show", "clear", "hit:12", "drop:12", "end"}))
		} else {
			Expect(log).To(Equal([]string{"begin", "origin:start"}))
			release := sdl3.EventResult{Drag: &drag.Event{ID: id, Phase: drag.Release, At: ui.Point{X: 12, Y: 5}}}
			drop = func(ui.Drop) error { return w.routeNative(release) }
			Expect(w.routeNative(sdl3.EventResult{Drag: &drag.Event{ID: id, Phase: drag.Enter, At: ui.Point{X: 7, Y: 5}}})).To(Succeed())
			Expect(w.routeNative(release)).To(Succeed())
			Expect(log).To(Equal([]string{"begin", "origin:start", "hit:7", "show", "origin:choose:29:2", "clear", "hit:12", "drop:12", "origin:finish:29:true", "end"}))
		}
		Expect(results).To(Equal([]ui.DragResult{{Status: ui.DragCompleted, Action: ui.DragMove}}))
	}, Entry("native takeover", uint64(nativeDragID)), Entry("fallback when the platform declines takeover", uint64(0)))
})
