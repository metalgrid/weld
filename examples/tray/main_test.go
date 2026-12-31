package main

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestTray(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Tray Example")
}

var _ = Describe("Tray menu", func() {
	It("keeps activation and keep-alive when replacing and restoring the menu", func() {
		icon, err := trayIcon()
		Expect(err).NotTo(HaveOccurred())
		Expect(icon.Size()).To(Equal(image.Pt(24, 24)))
		var current *weld.TrayOptions
		opens := 0
		menu := trayMenu{
			icon: icon,
			set: func(options *weld.TrayOptions) error {
				current = options
				return nil
			},
			activate: func() { opens++ },
		}

		Expect(menu.replace(false)).To(Succeed())
		full := current
		Expect(full.Menu).To(HaveLen(3))
		Expect(full.Menu[0].Label).To(Equal("Open another window"))
		Expect(full.Menu[1]).To(Equal(weld.TrayItem{Separator: true}))
		Expect(full.Menu[2].Label).To(Equal("Use compact menu"))
		full.Menu[0].Execute()
		full.Menu[2].Execute()

		compact := current
		Expect(compact).NotTo(BeIdenticalTo(full))
		Expect(compact.Menu).To(HaveLen(1))
		Expect(compact.Menu[0].Label).To(Equal("Restore full menu"))
		compact.Activate()
		compact.Menu[0].Execute()
		Expect(current.Menu).To(HaveLen(3))
		Expect(opens).To(Equal(2))

		for _, options := range []*weld.TrayOptions{full, compact, current} {
			Expect(options.KeepAlive).To(BeTrue())
			Expect(options.Title).To(Equal(title))
			Expect(options.Icon).To(Equal(icon))
			seen := map[string]bool{"Open": true, "Quit": true}
			for i, item := range options.Menu {
				if item.Separator {
					Expect(i).To(BeNumerically(">", 0))
					Expect(i).To(BeNumerically("<", len(options.Menu)-1))
					Expect(options.Menu[i-1].Separator).To(BeFalse())
					continue
				}
				Expect(item.Label).NotTo(BeEmpty())
				Expect(seen[item.Label]).To(BeFalse(), "duplicate or reserved label: %s", item.Label)
				seen[item.Label] = true
				Expect(item.Execute).NotTo(BeNil())
			}
		}
	})

	It("does not switch modes when a replacement fails", func() {
		failure := errors.New("test tray failure")
		menu := trayMenu{set: func(*weld.TrayOptions) error { return failure }}
		Expect(menu.replace(true)).To(MatchError(failure))
		Expect(menu.compact).To(BeFalse())
	})
})

var _ = Describe("Tray window", func() {
	DescribeTable("loads local CSS and keeps Quit available", func(installed bool) {
		d := demo{themeDir: "theme"}
		if installed {
			d.tray = &trayMenu{}
		}
		root, err := d.buildWindow(nil)
		Expect(err).NotTo(HaveOccurred())
		size := ui.Size{Width: 460, Height: 260}
		_, err = root.Layout(nil, ui.Constraints{Min: size, Max: size})
		Expect(err).NotTo(HaveOccurred())
		frame := ui.NewPaintContext(ui.Point{})
		frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
		frame.EnableAccessibilityBounds()
		root.Paint(frame)
		quit, ok := frame.AccessibilityBounds("quit")
		Expect(ok).To(BeTrue())
		Expect(quit.Width).To(BeNumerically(">", 0))
		Expect(quit.X + quit.Width).To(BeNumerically("<=", size.Width))
		Expect(slices.ContainsFunc(frame.Commands(), func(cmd ui.PaintCommand) bool {
			return cmd.Type == ui.PaintText && cmd.FontSize == 28 &&
				cmd.Color == (ui.Color{R: 82, G: 233, B: 207, A: 255})
		})).To(BeTrue(), "expected the heading color and size from base.css")
		Expect(quit.Y + quit.Height).To(BeNumerically("<=", size.Height))
		_, ok = frame.AccessibilityBounds("switch-menu")
		Expect(ok).To(Equal(installed))
	},
		Entry("with the tray installed", true),
		Entry("after a tray setup failure", false),
	)
})
