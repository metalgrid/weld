package shortcut

import (
	"errors"
	"math/rand/v2"
	"sync"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Shortcut registry", func() {
	var (
		registry *Registry
		save     Command
		chord    Chord
	)

	BeforeEach(func() {
		registry = &Registry{}
		save = Command{ID: "save", Label: "Save file", Shortcut: "shift+ctrl+s", Execute: func() {}}
		chord = FromKey("S", Ctrl|Shift)
	})

	It("starts empty and accepts named commands with and without shortcuts", func() {
		Expect(registry.Lookup(chord)).To(BeZero())
		snapshot, current, ok := registry.LookupCurrent(chord)
		Expect(snapshot).To(BeZero())
		Expect(current).To(BeNil())
		Expect(ok).To(BeFalse())
		Expect(registry.LookupID(save.ID)).To(BeZero())
		Expect(registry.Unbind(chord)).To(BeFalse())
		Expect(registry.Remove(save.ID)).To(BeFalse())

		Expect(registry.Register(save, false)).To(Succeed())
		byChord, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(byChord.ID).To(Equal(save.ID))
		Expect(byChord.Label).To(Equal(save.Label))
		Expect(byChord.Shortcut).To(Equal("Ctrl+Shift+S"))
		Expect(byChord.Enabled).To(BeNil())
		Expect(registry.Lookup(FromKey("S", Ctrl))).To(BeZero())

		other := Command{ID: "open", Execute: func() {}}
		Expect(registry.Register(other, false)).To(Succeed())
		byID, ok := registry.LookupID(other.ID)
		Expect(ok).To(BeTrue())
		Expect(byID.Shortcut).To(BeEmpty())
		Expect(registry.Lookup(Chord{})).To(BeZero())
	})

	It("is empty only after the last named command and anonymous binding are gone", func() {
		Expect(registry.Empty()).To(BeTrue())
		Expect(registry.Register(save, false)).To(Succeed())
		Expect(registry.Unbind(chord)).To(BeTrue())
		Expect(registry.Empty()).To(BeFalse())
		Expect(registry.Bind(save.Shortcut, func() {}, false)).To(Succeed())
		Expect(registry.Remove(save.ID)).To(BeTrue())
		Expect(registry.Empty()).To(BeFalse())
		Expect(registry.Unbind(chord)).To(BeTrue())
		Expect(registry.Empty()).To(BeTrue())
	})

	It("replaces the same named owner without an override and drops the stale chord", func() {
		Expect(registry.Register(save, false)).To(Succeed())
		save.Label = "Save all"
		save.Shortcut = "Ctrl+Shift+S"
		Expect(registry.Register(save, false)).To(Succeed())
		byChord, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(byChord.Label).To(Equal("Save all"))

		save.Shortcut = "F2"
		Expect(registry.Register(save, false)).To(Succeed())
		Expect(registry.Lookup(chord)).To(BeZero())
		byChord, ok = registry.Lookup(FromKey("F2", 0))
		Expect(ok).To(BeTrue())
		Expect(byChord.ID).To(Equal(save.ID))

		save.Shortcut = ""
		Expect(registry.Register(save, false)).To(Succeed())
		Expect(registry.Lookup(FromKey("F2", 0))).To(BeZero())
		byID, ok := registry.LookupID(save.ID)
		Expect(ok).To(BeTrue())
		Expect(byID.Shortcut).To(BeEmpty())
	})

	DescribeTable("rejects invalid named replacements without changing the existing command", func(change func(*Command), reason string) {
		Expect(registry.Register(save, false)).To(Succeed())
		_, current, _ := registry.LookupCurrent(chord)
		change(&save)
		Expect(registry.Register(save, true)).To(MatchError(ContainSubstring(reason)))
		Expect(current()).To(BeTrue())
		byChord, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(byChord.Label).To(Equal("Save file"))
		byID, ok := registry.LookupID("save")
		Expect(ok).To(BeTrue())
		Expect(byID.Shortcut).To(Equal("Ctrl+Shift+S"))
	},
		Entry("a malformed shortcut", func(c *Command) { c.Shortcut = "Ctrl++S" }, "empty token"),
		Entry("a missing callback", func(c *Command) { c.Execute = nil }, "execute callback"),
		Entry("an empty named ID", func(c *Command) { c.ID = "" }, "command ID"),
	)

	It("rejects a conflicting move atomically and displaces only the shortcut on explicit override", func() {
		Expect(registry.Register(save, false)).To(Succeed())
		open := Command{ID: "open", Label: "Open file", Shortcut: "F2", Execute: func() {}}
		Expect(registry.Register(open, false)).To(Succeed())
		oldChord := FromKey("F2", 0)
		_, saveCurrent, _ := registry.LookupCurrent(chord)
		_, openCurrent, _ := registry.LookupCurrent(oldChord)
		open.Shortcut = "ctrl+shift+s"
		open.Label = "Open folder"
		err := registry.Register(open, false)
		conflict, ok := errors.AsType[*Conflict](err)
		Expect(ok).To(BeTrue())
		Expect(conflict).To(Equal(&Conflict{Chord: chord, PreviousID: "save", NewID: "open"}))
		Expect(err).To(MatchError(ContainSubstring(chord.String())))
		Expect(saveCurrent()).To(BeTrue())
		Expect(openCurrent()).To(BeTrue())
		unchanged, ok := registry.LookupID(open.ID)
		Expect(ok).To(BeTrue())
		Expect(unchanged.Label).To(Equal("Open file"))
		Expect(unchanged.Shortcut).To(Equal("F2"))

		Expect(registry.Register(open, true)).To(Succeed())
		Expect(saveCurrent()).To(BeFalse())
		Expect(openCurrent()).To(BeFalse())
		Expect(registry.Lookup(FromKey("F2", 0))).To(BeZero())
		byChord, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(byChord.ID).To(Equal("open"))
		byID, ok := registry.LookupID("save")
		Expect(ok).To(BeTrue())
		Expect(byID.Label).To(Equal("Save file"))
		Expect(byID.Execute).NotTo(BeNil())
		Expect(byID.Shortcut).To(BeEmpty())
		Expect(registry.Remove("open")).To(BeTrue())
		Expect(registry.LookupID("open")).To(BeZero())
		Expect(registry.Lookup(chord)).To(BeZero())
	})

	It("does not remove another owner's chord when a displaced named command changes or is removed", func() {
		Expect(registry.Register(save, false)).To(Succeed())
		Expect(registry.Bind(save.Shortcut, func() {}, false)).To(MatchError(&Conflict{Chord: chord, PreviousID: "save"}))
		bound, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(bound.ID).To(Equal(save.ID))
		Expect(registry.Bind(save.Shortcut, func() {}, true)).To(Succeed())
		Expect(registry.LookupID("")).To(BeZero())
		Expect(registry.Remove("")).To(BeFalse())
		save.Shortcut = "F2"
		Expect(registry.Register(save, false)).To(Succeed())
		Expect(registry.Remove(save.ID)).To(BeTrue())
		Expect(registry.Lookup(FromKey("F2", 0))).To(BeZero())
		anonymous, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(anonymous.ID).To(BeEmpty())
		Expect(anonymous.Shortcut).To(Equal("Ctrl+Shift+S"))
	})

	It("requires override even between anonymous actions and never indexes them by ID", func() {
		Expect(registry.Bind(save.Shortcut, func() { save.Label = "First" }, false)).To(Succeed())
		_, firstCurrent, _ := registry.LookupCurrent(chord)
		second := func() { save.Label = "Second" }
		Expect(registry.Bind("Ctrl+Shift+S", second, false)).To(MatchError(&Conflict{Chord: chord}))
		first, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(firstCurrent()).To(BeTrue())
		first.Execute()
		Expect(save.Label).To(Equal("First"))
		Expect(registry.Bind("Ctrl+Shift+S", second, true)).To(Succeed())
		Expect(firstCurrent()).To(BeFalse())
		Expect(registry.LookupID("")).To(BeZero())
		anonymous, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		anonymous.Execute()
		Expect(save.Label).To(Equal("Second"))
		Expect(registry.Register(save, false)).To(MatchError(&Conflict{Chord: chord, NewID: "save"}))
		Expect(registry.LookupID(save.ID)).To(BeZero())
		Expect(registry.Register(save, true)).To(Succeed())
		named, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(named.ID).To(Equal("save"))
	})

	DescribeTable("rejects invalid anonymous binds without displacing the current owner", func(shortcut string, execute func(), reason string) {
		Expect(registry.Register(save, false)).To(Succeed())
		_, stillCurrent, _ := registry.LookupCurrent(chord)
		Expect(registry.Bind(shortcut, execute, true)).To(MatchError(ContainSubstring(reason)))
		Expect(stillCurrent()).To(BeTrue())
		current, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(current.ID).To(Equal(save.ID))
	},
		Entry("an empty shortcut", "", func() {}, "empty token"),
		Entry("a malformed shortcut", "Ctrl++S", func() {}, "empty token"),
		Entry("a missing callback", "Ctrl+Shift+S", nil, "execute callback"),
	)

	It("unbinds by chord while preserving a named command", func() {
		Expect(registry.Register(save, false)).To(Succeed())
		Expect(registry.Unbind(chord)).To(BeTrue())
		Expect(registry.Unbind(chord)).To(BeFalse())
		Expect(registry.Lookup(chord)).To(BeZero())
		byID, ok := registry.LookupID(save.ID)
		Expect(ok).To(BeTrue())
		Expect(byID.Shortcut).To(BeEmpty())
		Expect(byID.Execute).NotTo(BeNil())

		Expect(registry.Bind(save.Shortcut, func() {}, false)).To(Succeed())
		Expect(registry.Unbind(chord)).To(BeTrue())
		Expect(registry.Lookup(chord)).To(BeZero())
	})

	It("keeps independent scopes separate", func() {
		var other Registry
		Expect(registry.Register(save, false)).To(Succeed())
		Expect(other.Bind(save.Shortcut, func() {}, false)).To(Succeed())
		Expect(other.Unbind(chord)).To(BeTrue())
		bound, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(bound.ID).To(Equal(save.ID))
	})

	It("returns callbacks without calling them or filtering out disabled commands", func() {
		enabledCalls, executeCalls := 0, 0
		save.Enabled = func() bool { enabledCalls++; return false }
		save.Execute = func() { executeCalls++ }
		Expect(registry.Register(save, false)).To(Succeed())
		byChord, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		byID, ok := registry.LookupID(save.ID)
		Expect(ok).To(BeTrue())
		Expect(registry.Unbind(chord)).To(BeTrue())
		Expect(registry.Remove(save.ID)).To(BeTrue())
		Expect(enabledCalls).To(BeZero())
		Expect(executeCalls).To(BeZero())
		Expect(byChord.Enabled()).To(BeFalse())
		byID.Execute()
		Expect(enabledCalls).To(Equal(1))
		Expect(executeCalls).To(Equal(1))
	})

	DescribeTable("invalidates a snapshot when its enabled callback changes its own binding", func(change func(*Registry, Command, Chord)) {
		executed := false
		save.Execute = func() { executed = true }
		save.Enabled = func() bool {
			change(registry, save, chord)
			return true
		}
		Expect(registry.Register(save, false)).To(Succeed())
		command, current, ok := registry.LookupCurrent(chord)
		Expect(ok).To(BeTrue())
		Expect(current()).To(BeTrue())
		if command.Enabled() && current() {
			command.Execute()
		}
		Expect(current()).To(BeFalse())
		Expect(executed).To(BeFalse())
	},
		Entry("removes the command", func(r *Registry, c Command, _ Chord) {
			Expect(r.Remove(c.ID)).To(BeTrue())
		}),
		Entry("unbinds the chord", func(r *Registry, _ Command, ch Chord) {
			Expect(r.Unbind(ch)).To(BeTrue())
		}),
		Entry("registers the same command again", func(r *Registry, c Command, _ Chord) {
			Expect(r.Register(c, false)).To(Succeed())
		}),
		Entry("unbinds and rebinds the same chord", func(r *Registry, c Command, ch Chord) {
			Expect(r.Unbind(ch)).To(BeTrue())
			Expect(r.Register(c, false)).To(Succeed())
		}),
	)

	It("keeps a snapshot current when another chord changes", func() {
		Expect(registry.Register(save, false)).To(Succeed())
		command, current, ok := registry.LookupCurrent(chord)
		Expect(ok).To(BeTrue())
		Expect(command.Label).To(Equal("Save file"))
		Expect(registry.Bind("F2", func() {}, false)).To(Succeed())
		Expect(current()).To(BeTrue())
	})

	It("does not allocate on a snapshot lookup miss", func() {
		// Measure a miss in a nonempty registry and keep the closure result live.
		Expect(registry.Bind("F2", func() {}, false)).To(Succeed())
		var current func() bool
		allocations := testing.AllocsPerRun(100, func() {
			_, current, _ = registry.LookupCurrent(chord)
		})
		Expect(current).To(BeNil())
		Expect(allocations).To(BeZero())
	})

	It("keeps both indexes consistent under randomized concurrent operations", func() {
		ids := []string{"save", "open", "close"}
		chords := []Chord{chord, FromKey("F2", 0), FromKey("F3", 0)}
		execute := func() {}
		var workers sync.WaitGroup
		start := make(chan struct{})
		for worker := range 8 {
			workers.Go(func() {
				defer GinkgoRecover()
				random := rand.New(rand.NewPCG(uint64(worker), 1))
				<-start
				for range 500 {
					id := ids[random.IntN(len(ids))]
					ch := chords[random.IntN(len(chords))]
					override := random.IntN(2) == 0
					var err error
					switch random.IntN(7) {
					case 0:
						shortcut := ch.String()
						if random.IntN(4) == 0 {
							shortcut = ""
						}
						err = registry.Register(Command{ID: id, Shortcut: shortcut, Execute: execute}, override)
					case 1:
						err = registry.Bind(ch.String(), execute, override)
					case 2:
						registry.Remove(id)
					case 3:
						registry.Unbind(ch)
					case 4:
						if command, ok := registry.Lookup(ch); ok {
							Expect(command.Shortcut).To(Equal(ch.String()))
						}
					case 5:
						if command, ok := registry.LookupID(id); ok {
							Expect(command.ID).To(Equal(id))
						}
					case 6:
						if command, current, ok := registry.LookupCurrent(ch); ok {
							Expect(command.Shortcut).To(Equal(ch.String()))
							current()
						}
					}
					if err != nil {
						Expect(override).To(BeFalse())
						conflict, ok := errors.AsType[*Conflict](err)
						Expect(ok).To(BeTrue())
						Expect(conflict.Chord).To(Equal(ch))
					}
				}
			})
		}
		close(start)
		workers.Wait()

		for _, id := range ids {
			if command, ok := registry.LookupID(id); ok && command.Shortcut != "" {
				ch, err := Parse(command.Shortcut)
				Expect(err).NotTo(HaveOccurred())
				bound, ok := registry.Lookup(ch)
				Expect(ok).To(BeTrue())
				Expect(bound.ID).To(Equal(id))
			}
		}
		for _, ch := range chords {
			if command, ok := registry.Lookup(ch); ok && command.ID != "" {
				named, ok := registry.LookupID(command.ID)
				Expect(ok).To(BeTrue())
				Expect(named.Shortcut).To(Equal(ch.String()))
			}
		}
	})
})
