package runtimemeasure

import (
	"runtime"
	"testing"
	"time"
)

func TestWaitOverlap(t *testing.T) {
	start := time.Now()
	var counts observations
	counts.wait(start.Add(-time.Second), start.Add(phaseLength+time.Second), &start, false)
	counts.wait(start.Add(phaseLength), start.Add(phaseLength+time.Second), &start, false)
	counts.wait(start.Add(-time.Second), start.Add(time.Second), &start, true)
	if counts.waits != 1 || counts.retryWaits != 1 || counts.blocked != phaseLength || counts.longestWait != phaseLength {
		t.Fatalf("expected one full untimed wait and one retry without adding to blocking idle: %+v", counts)
	}
}

func TestPauseRing(t *testing.T) {
	const ring = 256
	stats := runtime.MemStats{NumGC: ring + 1}
	stats.PauseNs[ring-1], stats.PauseNs[0], stats.PauseNs[1] = 9, 3, 99
	for _, tc := range []struct {
		cycles uint32
		want   string
	}{
		{0, "0s"},
		{1, "3ns"},
		{2, "9ns"},
		{ring, "99ns"},
		{ring + 1, "n/a (GC pause ring overwritten)"},
	} {
		if got := maxPause(&stats, tc.cycles); got != tc.want {
			t.Errorf("maxPause for %d cycles = %q, want %q", tc.cycles, got, tc.want)
		}
	}
}

func TestNearestRank(t *testing.T) {
	var sorted [20]time.Duration
	for i := range sorted {
		sorted[i] = time.Duration(i + 1)
	}
	if p50, p95 := percentile(sorted[:], 50), percentile(sorted[:], 95); p50 != 10 || p95 != 19 {
		t.Fatalf("nearest-rank p50, p95 = %s, %s; want 10ns, 19ns", p50, p95)
	}
	if got := percentile(sorted[:1], 95); got != sorted[0] {
		t.Fatalf("singleton p95 = %s, want %s", got, sorted[0])
	}
}
