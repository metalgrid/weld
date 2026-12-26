package runloop

import (
	"time"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Window caret blink", func() {
	const halfCycle = 500 * time.Millisecond
	var blink Blink
	var timers Deadlines
	var dirty bool
	var now time.Time

	BeforeEach(func() {
		blink, timers, dirty = Blink{}, Deadlines{}, false
		now = time.Unix(1, 0)
	})

	It("shows the caret initially and keeps the original deadline across unchanged paints", func() {
		Expect(blink.Hidden("editor", 0)).To(BeFalse())
		Expect(timers.Next()).To(BeZero())
		blink.Sync(&timers, &dirty, "editor", 0, true, now)
		at := now.Add(halfCycle)
		Expect(timers.Next()).To(Equal(at))
		blink.Sync(&timers, &dirty, "editor", 0, true, now.Add(200*time.Millisecond))
		Expect(timers.Next()).To(Equal(at))
		Expect(timers.RunDue(at.Add(-time.Nanosecond))).To(Succeed())
		Expect(dirty).To(BeFalse())
		Expect(blink.Hidden("editor", 0)).To(BeFalse())

		Expect(timers.RunDue(at)).To(Succeed())
		Expect(dirty).To(BeTrue())
		Expect(blink.Hidden("editor", 0)).To(BeTrue())
		Expect(timers.Next()).To(BeZero())
		dirty = false
		blink.Sync(&timers, &dirty, "editor", 0, true, at)
		Expect(timers.Next()).To(Equal(at.Add(halfCycle)))
		Expect(timers.RunDue(at.Add(halfCycle))).To(Succeed())
		Expect(dirty).To(BeTrue())
		Expect(blink.Hidden("editor", 0)).To(BeFalse())
	})

	DescribeTable("paints a fresh caret immediately and drops the stale deadline",
		func(owner string, revision uint64) {
			blink.Sync(&timers, &dirty, "editor", 1, true, now)
			now = now.Add(halfCycle)
			Expect(timers.RunDue(now)).To(Succeed())
			Expect(blink.Hidden("editor", 1)).To(BeTrue())
			blink.Sync(&timers, &dirty, "editor", 1, true, now)
			staleAt := timers.Next()
			dirty = false

			now = now.Add(250 * time.Millisecond)
			Expect(blink.Hidden(owner, revision)).To(BeFalse())
			Expect(blink.Hidden("editor", 1)).To(BeTrue())
			blink.Sync(&timers, &dirty, owner, revision, true, now)
			Expect(blink.Hidden(owner, revision)).To(BeFalse())
			Expect(timers.Next()).To(Equal(now.Add(halfCycle)))
			Expect(timers.RunDue(staleAt)).To(Succeed())
			Expect(dirty).To(BeFalse())
			Expect(timers.RunDue(now.Add(halfCycle))).To(Succeed())
			Expect(dirty).To(BeTrue())
			Expect(blink.Hidden(owner, revision)).To(BeTrue())
		},
		Entry("when focus changes", "other", uint64(1)),
		Entry("when the editor revision changes", "editor", uint64(2)),
	)

	It("arms only after presentation and never replays ticks during frame retries", func() {
		loop := Loop{now: func() time.Time { return now }}
		present := false
		var phases []bool
		frame := Frame{
			Dirty: &dirty, Deadlines: &timers,
			Size: func() (ui.Size, error) { return ui.Size{Width: 1, Height: 1}, nil },
			Draw: func(ui.Size) (bool, error) {
				phases = append(phases, blink.Hidden("editor", 1))
				if present {
					blink.Sync(&timers, &dirty, "editor", 1, true, now)
				}
				return present, nil
			},
		}
		dirty = true
		retryAt, err := loop.runFrame(frame, time.Time{})
		Expect(err).NotTo(HaveOccurred())
		Expect(timers.Next()).To(BeZero())

		now, present = retryAt, true
		retryAt, err = loop.runFrame(frame, retryAt)
		Expect(err).NotTo(HaveOccurred())
		Expect(retryAt).To(BeZero())
		Expect(timers.Next()).To(Equal(now.Add(halfCycle)))
		Expect(dirty).To(BeFalse())

		now, present = now.Add(3*halfCycle), false
		retryAt, err = loop.runFrame(frame, retryAt)
		Expect(err).NotTo(HaveOccurred())
		Expect(timers.Next()).To(BeZero())
		Expect(dirty).To(BeTrue())
		Expect(phases).To(Equal([]bool{false, false, true}))

		now, present = retryAt.Add(3*halfCycle), true
		retryAt, err = loop.runFrame(frame, retryAt)
		Expect(err).NotTo(HaveOccurred())
		Expect(retryAt).To(BeZero())
		Expect(phases).To(Equal([]bool{false, false, true, true}))
		Expect(timers.Next()).To(Equal(now.Add(halfCycle)))
		Expect(dirty).To(BeFalse())
	})

	DescribeTable("cancels the next tick and resumes visible for the same editor",
		func(stop func(*Blink, *Deadlines, *bool, time.Time)) {
			blink.Sync(&timers, &dirty, "editor", 0, true, now)
			now = now.Add(halfCycle)
			Expect(timers.RunDue(now)).To(Succeed())
			Expect(blink.Hidden("editor", 0)).To(BeTrue())
			blink.Sync(&timers, &dirty, "editor", 0, true, now)
			staleAt := timers.Next()
			dirty = false

			stop(&blink, &timers, &dirty, now)
			Expect(blink.Hidden("editor", 0)).To(BeFalse())
			Expect(timers.Next()).To(BeZero())
			resumedAt := now.Add(100 * time.Millisecond)
			blink.Sync(&timers, &dirty, "editor", 0, true, resumedAt)
			Expect(timers.RunDue(staleAt)).To(Succeed())
			Expect(dirty).To(BeFalse())
			Expect(blink.Hidden("editor", 0)).To(BeFalse())
			Expect(timers.Next()).To(Equal(resumedAt.Add(halfCycle)))
		},
		Entry("on stop", func(b *Blink, _ *Deadlines, _ *bool, _ time.Time) { b.Stop(); b.Stop() }),
		Entry("when inactive", func(b *Blink, d *Deadlines, dirty *bool, now time.Time) {
			b.Sync(d, dirty, "editor", 0, false, now)
		}),
		Entry("when the owner is empty", func(b *Blink, d *Deadlines, dirty *bool, now time.Time) {
			b.Sync(d, dirty, "", 0, true, now)
		}),
	)

	It("leaves a sibling window and unrelated work alone when stopped during a turn", func() {
		var sibling Blink
		var siblingTimers Deadlines
		var siblingDirty, peerRan bool
		at := now.Add(halfCycle)
		Expect(timers.Schedule("hide", at, func(time.Time) error { blink.Stop(); return nil })).To(BeTrue())
		blink.Sync(&timers, &dirty, "editor", 1, true, now)
		Expect(timers.Schedule("peer", at, func(time.Time) error { peerRan = true; return nil })).To(BeTrue())
		sibling.Sync(&siblingTimers, &siblingDirty, "editor", 1, true, now)

		Expect(timers.RunDue(at)).To(Succeed())
		Expect(peerRan).To(BeTrue())
		Expect(dirty).To(BeFalse())
		Expect(siblingDirty).To(BeFalse())
		Expect(siblingTimers.Next()).To(Equal(at))
		Expect(siblingTimers.RunDue(at)).To(Succeed())
		Expect(siblingDirty).To(BeTrue())
		Expect(sibling.Hidden("editor", 1)).To(BeTrue())
		Expect(blink.Hidden("editor", 1)).To(BeFalse())
	})

	It("does not leave a tick behind in a suspended queue and tolerates a closed queue", func() {
		blink.Sync(&timers, &dirty, "editor", 0, true, now)
		timers.SetSuspended(true)
		blink.Stop()
		timers.SetSuspended(false)
		Expect(timers.Next()).To(BeZero())

		blink.Sync(&timers, &dirty, "editor", 0, true, now)
		now = now.Add(halfCycle)
		Expect(timers.RunDue(now)).To(Succeed())
		Expect(blink.Hidden("editor", 0)).To(BeTrue())
		blink.Sync(&timers, &dirty, "editor", 0, true, now)
		dirty = false
		timers.Close()
		blink.Sync(&timers, &dirty, "editor", 0, true, now)
		Expect(blink.Hidden("editor", 0)).To(BeFalse())
		blink.Stop()
		Expect(timers.Next()).To(BeZero())
		Expect(timers.RunDue(now.Add(time.Hour))).To(Succeed())
		Expect(dirty).To(BeFalse())
	})
})
