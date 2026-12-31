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

func TestUnusedFrameDoesNotAllocate(t *testing.T) {
	var f motion.Frame
	var ctx ui.LayoutContext
	at := time.Unix(1, 0)
	if got := testing.AllocsPerRun(100, func() {
		f.Begin(at, false)
		motion.Bind(&ctx, &f)
		motion.From(&ctx).Commit()
	}); got != 0 {
		t.Fatalf("unused frame allocated %v times per run", got)
	}
}
