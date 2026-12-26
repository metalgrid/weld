package window

import (
	"strings"
	"testing"
	"time"
)

func TestTimingProofIdleCoverage(t *testing.T) {
	idleStart := time.Unix(100, 0)
	checkedAt := idleStart.Add(timingIdle)
	for _, tc := range []struct {
		name        string
		amber, blue time.Duration
		want        string
	}{
		{name: "covers both in either deadline order", amber: 600 * time.Millisecond, blue: 400 * time.Millisecond},
		{name: "both already overdue", amber: -200 * time.Millisecond, blue: -100 * time.Millisecond, want: "did not strictly cover amber deadline"},
		{name: "earliest is overdue even though latest is covered", amber: 600 * time.Millisecond, blue: -time.Millisecond, want: "did not strictly cover blue deadline"},
		{name: "earliest exactly at entry", amber: 0, blue: 600 * time.Millisecond, want: "did not strictly cover amber deadline"},
		{name: "latest exactly at observer check", amber: 400 * time.Millisecond, blue: timingIdle, want: "did not strictly cover blue deadline"},
		{name: "latest occurs only during teardown", amber: 400 * time.Millisecond, blue: timingIdle + time.Millisecond, want: "did not strictly cover blue deadline"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := timingMeasure{
				tiles:              [2]timedTile{{id: "amber"}, {id: "blue"}},
				idleStart:          idleStart,
				idleEnd:            checkedAt.Add(2 * time.Millisecond),
				idleWake:           true,
				counts:             timingCounters{untimed: 1, wakes: 1},
				cancelledDeadlines: [2]time.Time{idleStart.Add(tc.amber), idleStart.Add(tc.blue)},
			}
			err := m.validateIdle(checkedAt)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validateIdle = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTimingProofRejectsActiveBusyPollingAfterAnExpiration(t *testing.T) {
	m := timingMeasure{
		tiles:   [2]timedTile{{id: "amber", ticks: 3}, {id: "blue", ticks: 3}},
		changes: [2]int{3, 3}, solo: [2]int{1, 1},
		// Initial drain + two waits + two events + seven draws + seven callbacks.
		atIdle: timingCounters{polls: 21, emptyPolls: 19, expired: 1, timed: 1, untimed: 1, native: 2, draws: 7, presents: 7},
	}
	if err := m.validateActive(); err != nil {
		t.Fatalf("justified empty polls rejected: %v", err)
	}
	m.atIdle.polls++
	m.atIdle.emptyPolls++
	if err := m.validateActive(); err == nil || !strings.Contains(err.Error(), "active busy polling") {
		t.Fatalf("unjustified empty poll: got %v, want active busy polling error", err)
	}
}
