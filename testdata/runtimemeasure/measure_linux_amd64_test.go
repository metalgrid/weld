package runtimemeasure

import (
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestFinishQualification(t *testing.T) {
	for _, tc := range []struct {
		name            string
		qualify         string
		issued          int
		presents        int
		contaminateIdle bool
		wantError       string
	}{
		{name: "accepts minimum presents", qualify: "1", issued: activeSlots, presents: 285},
		{name: "rejects presents below minimum", qualify: "1", issued: activeSlots, presents: 284,
			wantError: "285 wake-driven presents per 300 scheduled slots"},
		{name: "rejects missed scheduled slot", qualify: "1", issued: activeSlots - 1, presents: activeSlots,
			wantError: "all 300 scheduled slots"},
		{name: "uses scheduled slots rather than issued count", qualify: "1", issued: 200, presents: 190,
			wantError: "285 wake-driven presents per 300 scheduled slots"},
		{name: "rejects contaminated idle", qualify: "1", issued: activeSlots, presents: activeSlots,
			contaminateIdle: true, wantError: "clean blocking idle"},
		{name: "disabled gate preserves default", issued: activeSlots - 1, presents: 284},
		{name: "other value does not opt in", qualify: "0", issued: activeSlots - 1, presents: 284},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err, output := finishForTest(t, tc.qualify, func(p *Platform, result *driveResult) {
				result.issued = tc.issued
				p.active.drivenPresents = tc.presents
				p.active.samples = tc.presents
				if tc.contaminateIdle {
					p.idle.wakes = 1
				}
			})
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("Finish() error = %v, want nil\n%s", err, output)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("Finish() error = %v, want substring %q\n%s", err, tc.wantError, output)
			}
			for _, diagnostic := range []string{
				"idle_status=", "idle draw_calls=", "active_schedule_hz=",
				"post_gc_live_go_heap_", "active_native_draw_frame_wall_presented_samples=",
			} {
				if !strings.Contains(output, diagnostic) {
					t.Errorf("Finish() output missing %q diagnostic\n%s", diagnostic, output)
				}
			}
			if strings.Contains(output, "WELD_RUNTIME_MEASURE_COMPLETED") {
				t.Errorf("Finish() failure emitted success marker\n%s", output)
			}
		})
	}
}

func TestFinishQualificationActiveDeadline(t *testing.T) {
	for _, tc := range []struct {
		name      string
		qualify   string
		offset    time.Duration
		wantError bool
	}{
		{name: "returns just before deadline", qualify: "1", offset: -time.Nanosecond},
		{name: "returns at deadline", qualify: "1", wantError: true},
		{name: "returns after deadline", qualify: "1", offset: time.Nanosecond, wantError: true},
		{name: "default accepts late return", offset: time.Nanosecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				err, output := finishForTest(t, tc.qualify, func(p *Platform, result *driveResult) {
					close(p.ready)
					p.waiting.Store(true)
					calls := 0
					*result = p.drive(p.ready, func() error {
						calls++
						if calls == warmSlots+activeSlots {
							time.Sleep(time.Until(p.activeAt.Add(phaseLength + tc.offset)))
						}
						return nil
					})
				})
				const wantCounts = "issued=300 missed_slots=0 wake_driven_presents=300"
				if !strings.Contains(output, wantCounts) {
					t.Errorf("Finish() output missing %q\n%s", wantCounts, output)
				}
				if tc.wantError {
					if err == nil || !strings.Contains(err.Error(), "active deadline") {
						t.Errorf("Finish() error = %v, want active deadline failure", err)
					}
				} else if err != nil {
					t.Errorf("Finish() error = %v, want nil", err)
				}
			})
		})
	}
}

func TestFinishReportsSeparateActiveBaseline(t *testing.T) {
	err, output := finishForTest(t, "", func(_ *Platform, result *driveResult) {
		result.start.mem.TotalAlloc = 100
		result.middle.mem.TotalAlloc = 200
		result.activeBaseline = &snapshot{}
		result.activeBaseline.mem.TotalAlloc = 500
		result.end.mem.TotalAlloc = 550
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"idle elapsed=0s cpu_user=0s cpu_system=0s go_alloc_bytes=100",
		"active elapsed=0s cpu_user=0s cpu_system=0s go_alloc_bytes=50",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in report:\n%s", want, output)
		}
	}
}

func finishForTest(t *testing.T, qualify string, adjust func(*Platform, *driveResult)) (error, string) {
	t.Helper()
	p := New(nil, ChildOptions{qualify: qualify == "1"})
	p.idle.longestWait = phaseLength
	p.idle.waits = 1
	p.active.drivenPresents = activeSlots
	p.active.samples = activeSlots
	for i := range p.drawTimes {
		p.drawTimes[i] = time.Millisecond
	}
	result := driveResult{issued: activeSlots}
	adjust(p, &result)
	p.result <- result

	original := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	finishErr := p.Finish(nil)
	os.Stdout = original
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	return finishErr, string(output)
}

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
