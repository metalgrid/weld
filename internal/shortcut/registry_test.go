package shortcut

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Shortcut registry", func() {
	var (
		registry Registry
		save     Command
		chord    Chord
	)

	BeforeEach(func() {
		registry = Registry{}
		save = Command{ID: "save", Label: "Save file", Shortcut: "shift+ctrl+s", Execute: func() {}}
		chord = FromKey("S", Ctrl|Shift)
	})

	It("starts empty and accepts named commands with and without shortcuts", func() {
		Expect(registry.Lookup(chord)).To(BeZero())
		Expect(registry.LookupID(save.ID)).To(BeZero())
		Expect(registry.Unbind(chord)).To(BeFalse())
		Expect(registry.Remove(save.ID)).To(BeFalse())

		Expect(registry.Register(save)).To(BeNil())
		byChord, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(byChord.ID).To(Equal(save.ID))
		Expect(byChord.Label).To(Equal(save.Label))
		Expect(byChord.Shortcut).To(Equal("Ctrl+Shift+S"))
		Expect(byChord.Enabled).To(BeNil())
		Expect(registry.Lookup(FromKey("S", Ctrl))).To(BeZero())

		other := Command{ID: "open", Execute: func() {}}
		Expect(registry.Register(other)).To(BeNil())
		byID, ok := registry.LookupID(other.ID)
		Expect(ok).To(BeTrue())
		Expect(byID.Shortcut).To(BeEmpty())
		Expect(registry.Lookup(Chord{})).To(BeZero())
	})

	It("replaces the same named owner without a warning and drops the stale chord", func() {
		Expect(registry.Register(save)).To(BeNil())
		save.Label = "Save all"
		save.Shortcut = "Ctrl+Shift+S"
		Expect(registry.Register(save)).To(BeNil())
		byChord, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(byChord.Label).To(Equal("Save all"))

		save.Shortcut = "F2"
		Expect(registry.Register(save)).To(BeNil())
		Expect(registry.Lookup(chord)).To(BeZero())
		byChord, ok = registry.Lookup(FromKey("F2", 0))
		Expect(ok).To(BeTrue())
		Expect(byChord.ID).To(Equal(save.ID))

		save.Shortcut = ""
		Expect(registry.Register(save)).To(BeNil())
		Expect(registry.Lookup(FromKey("F2", 0))).To(BeZero())
		byID, ok := registry.LookupID(save.ID)
		Expect(ok).To(BeTrue())
		Expect(byID.Shortcut).To(BeEmpty())
	})

	DescribeTable("rejects invalid named replacements without changing the existing command", func(change func(*Command), reason string) {
		Expect(registry.Register(save)).To(BeNil())
		change(&save)
		conflict, err := registry.Register(save)
		Expect(err).To(MatchError(ContainSubstring(reason)))
		Expect(conflict).To(BeNil())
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

	It("displaces only a previous owner's shortcut and does not restore it after removal", func() {
		Expect(registry.Register(save)).To(BeNil())
		open := Command{ID: "open", Label: "Open file", Shortcut: "F2", Execute: func() {}}
		Expect(registry.Register(open)).To(BeNil())
		open.Shortcut = "ctrl+shift+s"
		Expect(registry.Register(open)).To(Equal(&Conflict{Chord: chord, PreviousID: "save", NewID: "open"}))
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
		Expect(registry.Register(save)).To(BeNil())
		Expect(registry.Bind(save.Shortcut, func() {})).To(Equal(&Conflict{Chord: chord, PreviousID: "save"}))
		Expect(registry.LookupID("")).To(BeZero())
		Expect(registry.Remove("")).To(BeFalse())
		save.Shortcut = "F2"
		Expect(registry.Register(save)).To(BeNil())
		Expect(registry.Remove(save.ID)).To(BeTrue())
		Expect(registry.Lookup(FromKey("F2", 0))).To(BeZero())
		anonymous, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(anonymous.ID).To(BeEmpty())
		Expect(anonymous.Shortcut).To(Equal("Ctrl+Shift+S"))
	})

	It("replaces anonymous callbacks and never indexes them by ID", func() {
		Expect(registry.Bind(save.Shortcut, func() { Fail("displaced callback ran") })).To(BeNil())
		Expect(registry.Bind("Ctrl+Shift+S", func() { save.Label = "Ran" })).To(Equal(&Conflict{Chord: chord}))
		Expect(registry.LookupID("")).To(BeZero())
		anonymous, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		anonymous.Execute()
		Expect(save.Label).To(Equal("Ran"))
		Expect(registry.Register(save)).To(Equal(&Conflict{Chord: chord, NewID: "save"}))
		named, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(named.ID).To(Equal("save"))
	})

	DescribeTable("rejects invalid anonymous binds without displacing the current owner", func(shortcut string, execute func(), reason string) {
		Expect(registry.Register(save)).To(BeNil())
		conflict, err := registry.Bind(shortcut, execute)
		Expect(err).To(MatchError(ContainSubstring(reason)))
		Expect(conflict).To(BeNil())
		current, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(current.ID).To(Equal(save.ID))
	},
		Entry("an empty shortcut", "", func() {}, "empty token"),
		Entry("a malformed shortcut", "Ctrl++S", func() {}, "empty token"),
		Entry("a missing callback", "Ctrl+Shift+S", nil, "execute callback"),
	)

	It("unbinds by chord while preserving a named command", func() {
		Expect(registry.Register(save)).To(BeNil())
		Expect(registry.Unbind(chord)).To(BeTrue())
		Expect(registry.Unbind(chord)).To(BeFalse())
		Expect(registry.Lookup(chord)).To(BeZero())
		byID, ok := registry.LookupID(save.ID)
		Expect(ok).To(BeTrue())
		Expect(byID.Shortcut).To(BeEmpty())
		Expect(byID.Execute).NotTo(BeNil())

		Expect(registry.Bind(save.Shortcut, func() {})).To(BeNil())
		Expect(registry.Unbind(chord)).To(BeTrue())
		Expect(registry.Lookup(chord)).To(BeZero())
	})

	It("keeps independent scopes separate", func() {
		var other Registry
		Expect(registry.Register(save)).To(BeNil())
		Expect(other.Bind(save.Shortcut, func() {})).To(BeNil())
		Expect(other.Unbind(chord)).To(BeTrue())
		bound, ok := registry.Lookup(chord)
		Expect(ok).To(BeTrue())
		Expect(bound.ID).To(Equal(save.ID))
	})

	It("returns callbacks without calling them or filtering out disabled commands", func() {
		enabledCalls, executeCalls := 0, 0
		save.Enabled = func() bool { enabledCalls++; return false }
		save.Execute = func() { executeCalls++ }
		Expect(registry.Register(save)).To(BeNil())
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
})
