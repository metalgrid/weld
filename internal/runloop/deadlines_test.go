package runloop

import (
	"errors"
	"fmt"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDeadlines(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Runloop Deadlines Suite")
}

var _ = Describe("Window deadlines", func() {
	var work Deadlines
	var now time.Time
	var calls []string
	var record func(string) func(time.Time) error

	BeforeEach(func() {
		work = Deadlines{}
		now = time.Unix(1, 0)
		calls = nil
		record = func(name string) func(time.Time) error {
			return func(turnTime time.Time) error {
				Expect(turnTime).To(Equal(now))
				calls = append(calls, name)
				return nil
			}
		}
	})

	It("coalesces by key without disturbing independent deadlines and has no wait after the last cancellation", func() {
		later := now.Add(2 * time.Second)
		soon := now.Add(time.Second)
		Expect(work.Schedule("caret", now, record("superseded"))).To(BeTrue())
		Expect(work.Schedule("progress", soon, record("progress"))).To(BeTrue())
		Expect(work.Schedule("caret", later, record("caret"))).To(BeTrue())
		Expect(work.Next()).To(Equal(soon))
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(BeEmpty())

		now = soon
		Expect(work.RunDue(now)).To(Succeed())
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"progress"}))
		Expect(work.Next()).To(Equal(later))
		work.Cancel("missing")
		work.Cancel("caret")
		Expect(work.Next()).To(BeZero())
		now = later
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"progress"}))
	})

	It("honors reentrant cancellation and replacement without running new work or recursively dispatching", func() {
		Expect(work.Schedule("future", now.Add(time.Second), record("future"))).To(BeTrue())
		Expect(work.Schedule("first", now, func(turnTime time.Time) error {
			calls = append(calls, "first")
			work.Cancel("future")
			work.Cancel("canceled")
			Expect(work.Schedule("replaced", turnTime, record("replacement"))).To(BeTrue())
			Expect(work.Schedule("first", turnTime.Add(-time.Second), record("rescheduled"))).To(BeTrue())
			Expect(work.RunDue(turnTime)).To(Succeed())
			Expect(calls).To(Equal([]string{"first"}))
			return nil
		})).To(BeTrue())
		Expect(work.Schedule("canceled", now, record("canceled"))).To(BeTrue())
		Expect(work.Schedule("steady", now, record("steady"))).To(BeTrue())
		Expect(work.Schedule("replaced", now, record("old"))).To(BeTrue())

		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"first", "steady"}))
		Expect(work.Next()).To(Equal(now.Add(-time.Second)))
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"first", "steady", "replacement", "rescheduled"}))
		Expect(work.Next()).To(BeZero())
	})

	It("bounds a busy window's turn and leaves room to service a sibling before the next batch", func() {
		var sibling Deadlines
		var expected []string
		for i := range deadlineBatch + 1 {
			key := fmt.Sprint(i)
			at := now.Add(-time.Duration(i) * time.Second)
			Expect(work.Schedule(key, at, record(key))).To(BeTrue())
			expected = append(expected, key)
		}
		Expect(sibling.Schedule("sibling", now, record("sibling"))).To(BeTrue())

		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal(expected[:deadlineBatch]))
		Expect(work.Next()).To(BeTemporally("<=", now))
		Expect(sibling.RunDue(now)).To(Succeed())
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal(append(expected[:deadlineBatch:deadlineBatch], "sibling", expected[deadlineBatch])))
		Expect(work.Next()).To(BeZero())
		Expect(sibling.Next()).To(BeZero())
	})

	It("removes hidden work from the wait and runs each retained late callback only once on resume", func() {
		Expect(work.Schedule("caret", now, func(time.Time) error {
			calls = append(calls, "hide")
			work.SetSuspended(true)
			return nil
		})).To(BeTrue())
		Expect(work.Schedule("progress", now, record("old progress"))).To(BeTrue())
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"hide"}))
		Expect(work.Next()).To(BeZero())

		late := now.Add(time.Second)
		Expect(work.Schedule("progress", late, record("latest progress"))).To(BeTrue())
		Expect(work.Schedule("canceled", late, record("canceled"))).To(BeTrue())
		work.Cancel("canceled")
		now = now.Add(time.Hour)
		Expect(work.RunDue(now)).To(Succeed())
		Expect(work.Next()).To(BeZero())
		Expect(calls).To(Equal([]string{"hide"}))

		work.SetSuspended(false)
		Expect(work.Next()).To(Equal(late))
		Expect(work.RunDue(now)).To(Succeed())
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"hide", "latest progress"}))
		Expect(work.Next()).To(BeZero())
	})

	It("drops pending work on teardown even when closed within a callback", func() {
		Expect(work.Schedule("close", now, func(time.Time) error {
			work.Close()
			work.Close()
			Expect(work.Schedule("unexpected", now, record("unexpected"))).To(BeFalse())
			return nil
		})).To(BeTrue())
		Expect(work.Schedule("pending", now, record("pending"))).To(BeTrue())
		Expect(work.RunDue(now)).To(Succeed())
		work.SetSuspended(false)
		Expect(work.RunDue(now)).To(Succeed())
		Expect(work.Next()).To(BeZero())
		Expect(calls).To(BeEmpty())
	})

	It("refuses an unset time or nil callback without replacing pending work", func() {
		Expect(work.Schedule("valid", now, record("valid"))).To(BeTrue())
		Expect(work.Schedule("valid", time.Time{}, record("unexpected"))).To(BeFalse())
		Expect(work.Schedule("valid", now, nil)).To(BeFalse())
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"valid"}))
	})

	It("allows the caller to claim each callback separately against its own close state", func() {
		closed := false
		closeRequested := errors.New("test: close requested")
		guard := func(fn func(time.Time) error) func(time.Time) error {
			return func(turnTime time.Time) error {
				if closed {
					return closeRequested
				}
				return fn(turnTime)
			}
		}
		Expect(work.Schedule("close", now, guard(func(time.Time) error {
			closed = true
			return nil
		}))).To(BeTrue())
		Expect(work.Schedule("too late", now, guard(record("too late")))).To(BeTrue())
		Expect(work.Schedule("unclaimed", now, guard(record("unclaimed")))).To(BeTrue())
		Expect(work.RunDue(now)).To(MatchError(closeRequested))
		Expect(calls).To(BeEmpty())
		Expect(work.Next()).To(Equal(now))
		work.Close()
		Expect(work.Next()).To(BeZero())
	})

	It("returns a callback failure without running its peers or retrying the failed callback", func() {
		cause := errors.New("test: callback failed")
		Expect(work.Schedule("failure", now, func(time.Time) error { return cause })).To(BeTrue())
		Expect(work.Schedule("peer", now, record("peer"))).To(BeTrue())
		Expect(work.RunDue(now)).To(MatchError(cause))
		Expect(calls).To(BeEmpty())
		Expect(work.Next()).To(Equal(now))
		Expect(work.RunDue(now)).To(Succeed())
		Expect(calls).To(Equal([]string{"peer"}))
	})
})
