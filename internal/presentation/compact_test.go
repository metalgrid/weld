package presentation_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Compact presentation subjects", func() {
	decorations := [...]string{"top", "highlight", "shadow", "glow", "fill", "mark"}

	It("keeps compact and decorated hosts and their parts separate across states", func() {
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{
			{Key: "compact", Type: "switch", ID: "compact", States: []presentation.State{engaged}, Parts: []string{"track", "thumb"}, OmitDecorations: true},
			{Key: "decorated", Type: "switch", ID: "decorated", States: []presentation.State{engaged}, Parts: []string{"thumb"}},
		}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sources(`
			#compact { background-color: #110000; }
			#compact:hover:focus:active { background-color: #220000; }
			#compact::part(track) { background-color: #330000; }
			#compact:hover:focus:active::part(track) { background-color: #440000; }
			#compact::part(thumb) { background-color: #550000; }
			#compact:hover:focus:active::part(thumb) { background-color: #660000; }
			#compact::part(top), #compact::part(fill) { background-color: #ff0000; }
			#decorated { background-color: #770000; }
			#decorated::part(top) { background-color: #880000; }
			#decorated::part(highlight) { background-color: #990000; }
			#decorated::part(thumb) { width: 10px; }
			#decorated:hover:focus:active::part(thumb) { width: 20px; }
		`), nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())

		for _, tc := range []struct {
			state              presentation.State
			host, track, thumb uint8
			decoratedThumb     float32
		}{
			{0, 0x11, 0x33, 0x55, 10},
			{engaged, 0x22, 0x44, 0x66, 20},
		} {
			compact := lookup(frame, "compact", tc.state)
			Expect(compact.Slots(presentation.Host).RGBA("background-color").R).To(Equal(tc.host))
			track, ok := compact.PartSlots("track")
			Expect(ok).To(BeTrue())
			Expect(track.RGBA("background-color").R).To(Equal(tc.track))
			thumb, ok := compact.PartSlots("thumb")
			Expect(ok).To(BeTrue())
			Expect(thumb.RGBA("background-color").R).To(Equal(tc.thumb))
			for i, name := range decorations {
				Expect(compact.Slots(presentation.Top+presentation.Part(i))).To(BeZero(), name)
				part, ok := compact.PartSlots(name)
				Expect(ok).To(BeFalse(), name)
				Expect(part).To(BeZero(), name)
			}

			ctx := ui.NewPaintContext(ui.Point{})
			p := surface.Painter{Context: ctx}
			bounds := ui.Rect{Width: 40, Height: 20}
			p.Surface(bounds, compact.Surface())
			p.Fill(bounds, compact.Fill(), .5)
			Expect(ctx.Commands()).To(HaveLen(1))
			Expect(ctx.Commands()[0].Type).To(Equal(ui.PaintRect))
			Expect(ctx.Commands()[0].Color).To(Equal(ui.Color{R: tc.host, A: 255}))

			decorated := lookup(frame, "decorated", tc.state)
			Expect(decorated.Slots(presentation.Host).RGBA("background-color").R).To(Equal(uint8(0x77)))
			Expect(decorated.Slots(presentation.Top).RGBA("background-color").R).To(Equal(uint8(0x88)))
			for _, name := range decorations {
				_, ok := decorated.PartSlots(name)
				Expect(ok).To(BeTrue(), name)
			}
			thumb, ok = decorated.PartSlots("thumb")
			Expect(ok).To(BeTrue())
			Expect(thumb.Pixels("width", 0)).To(Equal(tc.decoratedThumb))
		}
	})

	It("counts the exact registered width per state plus the shared root", func() {
		const decoratedWidth = 7
		// One decorated host, then enough explicit parts over two compact states
		// to hit the subject limit exactly, including each state's host.
		parts := make([]string, (css.MaxSubjects-1-decoratedWidth)/2-1)
		for i := range parts {
			parts[i] = fmt.Sprintf("part-%d", i)
		}
		specs := []presentation.SubjectSpec{
			{Key: "decorated", Type: "button"},
			{Key: "compact", Type: "switch", States: []presentation.State{engaged}, Parts: parts, OmitDecorations: true},
		}
		_, err := presentation.NewSubjects(specs, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		specs = append(specs, presentation.SubjectSpec{Key: "extra", Type: "label", OmitDecorations: true})
		_, err = presentation.NewSubjects(specs, css.ThemeLight)
		Expect(err).To(MatchError(ContainSubstring("subject limit")))
	})

	It("checks the name size of only the parts that are registered", func() {
		spec := presentation.SubjectSpec{Key: "compact", ID: strings.Repeat("x", 4096), OmitDecorations: true}
		_, err := presentation.NewSubjects([]presentation.SubjectSpec{spec}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		spec.Parts = []string{"thumb"}
		_, err = presentation.NewSubjects([]presentation.SubjectSpec{spec}, css.ThemeLight)
		Expect(err).To(MatchError(ContainSubstring("class or name size limit")))
	})

	It("keeps all built-in part names reserved even when omitted", func() {
		for _, name := range decorations {
			spec := presentation.SubjectSpec{Key: "compact", Type: "switch", Parts: []string{name}, OmitDecorations: true}
			_, err := presentation.NewSubjects([]presentation.SubjectSpec{spec}, css.ThemeLight)
			Expect(err).To(MatchError(ContainSubstring(fmt.Sprintf("duplicate part %q", name))))
		}
	})

	It("fits 46 distinct widget IDs and resolves compact lookups without allocations", func() {
		flags := [...]presentation.State{presentation.Hovered, presentation.Focused, presentation.Pressed, presentation.Disabled}
		var interactions, checked []presentation.State
		for i := range 1 << len(flags) {
			var state presentation.State
			for bit, flag := range flags {
				if i&(1<<bit) != 0 {
					state |= flag
				}
			}
			if state != 0 {
				interactions = append(interactions, state)
			}
			checked = append(checked, state|presentation.Checked)
		}
		both := append(append([]presentation.State(nil), interactions...), checked...)
		// 38 ordinary hosts, seven choice hosts, and a switch with two parts:
		// 1 root + 38*16 + 7*32 + 3*32 = 929 subjects.
		specs := make([]presentation.SubjectSpec, 46)
		for i := range specs {
			id := fmt.Sprintf("widget-%d", i)
			spec := presentation.SubjectSpec{Key: id, Type: "button", ID: id, States: interactions, OmitDecorations: true}
			if i >= 38 {
				spec.Type, spec.States = "checkbox", both
			}
			if i == len(specs)-1 {
				spec.Type, spec.Parts = "switch", []string{"track", "thumb"}
			}
			specs[i] = spec
		}
		bindings, err := presentation.NewSubjects(specs, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sources(`
			button { width: 8px; }
			checkbox:checked { width: 10px; }
			switch::part(track) { width: 12px; }
			switch:checked::part(thumb) { width: 14px; }
		`), nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		for _, spec := range specs {
			lookup(frame, spec.Key, 0)
			for _, state := range spec.States {
				lookup(frame, spec.Key, state)
			}
		}
		Expect(lookup(frame, "widget-0", 0).Slots(presentation.Host).Pixels("width", 0)).To(Equal(float32(8)))
		Expect(lookup(frame, "widget-38", presentation.Checked).Slots(presentation.Host).Pixels("width", 0)).To(Equal(float32(10)))
		key, state := specs[len(specs)-1].Key, engaged|presentation.Checked
		var found, trackFound, thumbFound, omittedFound bool
		var trackWidth, thumbWidth float32
		var omitted presentation.Slots
		Expect(testing.AllocsPerRun(100, func() {
			frame, _ := bindings.Snapshot()
			var b presentation.Binding
			b, found = frame.Lookup(key, state)
			track, ok := b.PartSlots("track")
			trackWidth, trackFound = track.Pixels("width", 0), ok
			thumb, ok := b.PartSlots("thumb")
			thumbWidth, thumbFound = thumb.Pixels("width", 0), ok
			_, omittedFound = b.PartSlots("top")
			omitted = b.Slots(presentation.Top)
		})).To(BeZero())
		Expect(found && trackFound && thumbFound).To(BeTrue())
		Expect(trackWidth).To(Equal(float32(12)))
		Expect(thumbWidth).To(Equal(float32(14)))
		Expect(omittedFound).To(BeFalse())
		Expect(omitted).To(BeZero())
	})
})
