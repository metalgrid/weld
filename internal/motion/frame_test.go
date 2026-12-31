package motion_test

import (
	"testing"
	"time"

	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/ui"
)

func TestFrameCarriesOnlyPresentedSamples(t *testing.T) {
	var ctx ui.LayoutContext
	if motion.From(&ctx) != nil {
		t.Fatal("an unbound context unexpectedly has a frame")
	}
	at := time.Unix(1, 0)
	f := &motion.Frame{Now: at}
	motion.Bind(&ctx, f)
	child := ctx
	if motion.From(&child) != f {
		t.Fatal("copying the layout context lost the frame")
	}

	f.Store("host", 1)
	if f.Previous("host") != nil {
		t.Fatal("previous returned an unpresented candidate")
	}
	f.Commit()
	f.Begin(at, false)
	f.Store("host", 2)
	f.Store("later removed", true)
	f.Wake(at.Add(time.Second))
	f.Begin(at.Add(time.Second), true)
	if f.Previous("host") != 1 || !f.Deadline().IsZero() || !f.Reduced {
		t.Fatal("begin did not retain the presented sample and discard staged work")
	}
	f.Store("host", 3)
	f.Commit()
	if f.Previous("host") != 3 || f.Previous("later removed") != nil {
		t.Fatal("commit retained an unvisited key")
	}
}

func TestFrameAnchorsOnlyPresentedActivations(t *testing.T) {
	var f motion.Frame
	at := time.Unix(1, 0)
	discarded := func(time.Time) { t.Fatal("committed an unpresented activation") }
	f.Begin(at, false)
	f.StoreActivation("abandoned", true, time.Millisecond, discarded)
	f.Begin(at, false)
	f.StoreActivation("superseded", true, time.Millisecond, discarded)
	f.Store("superseded", false)

	presented := at.Add(time.Second)
	var anchors []time.Time
	anchor := func(at time.Time) { anchors = append(anchors, at) }
	f.StoreActivation("host", true, 10*time.Millisecond, anchor)
	f.StoreActivation("part", true, 20*time.Millisecond, anchor)
	ordinary := at.Add(15 * time.Millisecond)
	f.Wake(ordinary)
	if got := f.Deadline(); !got.Equal(at.Add(10 * time.Millisecond)) {
		t.Fatalf("preview wake = %v", got)
	}
	clockReads := 0
	if got := f.CommitAt(func() time.Time {
		clockReads++
		return presented
	}); !got.Equal(ordinary) {
		t.Fatalf("wake = %v, want absolute wake %v", got, ordinary)
	}
	if clockReads != 1 || len(anchors) != 2 || !anchors[0].Equal(presented) || !anchors[1].Equal(presented) {
		t.Fatalf("%d clock reads, activation times %v; want one read and two anchors at %v", clockReads, anchors, presented)
	}
}

func TestUnusedFrameDoesNotAllocate(t *testing.T) {
	var f motion.Frame
	var ctx ui.LayoutContext
	at := time.Unix(1, 0)
	if got := testing.AllocsPerRun(100, func() {
		f.Begin(at, false)
		motion.Bind(&ctx, &f)
		motion.From(&ctx).CommitAt(func() time.Time {
			t.Fatal("idle commit read the presentation clock")
			return time.Time{}
		})
	}); got != 0 {
		t.Fatalf("unused frame allocated %v times per run", got)
	}
}
