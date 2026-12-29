package virtualmeasure

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/testdata/runtimemeasure"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	width   = 480
	height  = 240
	samples = 24
	// The default font and padding fit far fewer than 64 rows in 240 logical
	// pixels. This budget allows headroom for overscan and repeated queries,
	// but never depends on model size or distance traveled.
	rowBudget = 64
)

var _ widget.RowModel = (*model)(nil)

// model computes everything by index; the measurement never supplies an eager
// slice, row cache, search loop, or model-side index to the widget.
type model struct {
	rows, columns int
	calls         calls
}

type calls struct {
	count, id, index, cell int
}

func (m *model) RowCount() int {
	m.calls.count++
	return m.rows
}

func (m *model) RowID(row int) ui.ID {
	m.calls.id++
	if row < 0 || row >= m.rows {
		panic(fmt.Sprintf("virtualmeasure: RowID(%d) out of %d rows", row, m.rows))
	}
	return rowID(row)
}

func rowID(row int) ui.ID { return ui.ID(strconv.Itoa(row)) }

func (m *model) IndexOf(id ui.ID) (int, bool) {
	m.calls.index++
	if id == "" || id[0] < '0' || id[0] > '9' || (id[0] == '0' && len(id) > 1) {
		return 0, false
	}
	row, err := strconv.Atoi(string(id))
	return row, err == nil && row < m.rows
}

func (m *model) CellText(row, column int) string {
	m.calls.cell++
	if row < 0 || row >= m.rows || column < 0 || column >= m.columns {
		panic(fmt.Sprintf("virtualmeasure: CellText(%d, %d) out of %d rows and %d columns", row, column, m.rows, m.columns))
	}
	if column == 0 {
		return "Row " + strconv.Itoa(row)
	}
	return strconv.Itoa(row) + "/" + strconv.Itoa(column)
}

func (c launch) run() (err error) {
	if os.Getenv(optIn) != "1" || syscall.Gettid() != os.Getpid() {
		return errors.New("virtualmeasure: child requires explicit opt-in and the startup OS thread")
	}
	if (c.kind != "list" && c.kind != "table") || (c.rows != 100_000 && c.rows != 1_000_000) {
		return fmt.Errorf("virtualmeasure: invalid child case %q with %d rows", c.kind, c.rows)
	}
	if c.mode == "wayland" {
		if _, present := os.LookupEnv("WAYLAND_SOCKET"); present {
			return errors.New("virtualmeasure: refusing an inherited Wayland connection")
		}
		if err := c.checkWayland(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY")); err != nil {
			return err
		}
	}
	native, err := runtimemeasure.Open("virtual-"+c.kind, c.mode, width, height)
	if err != nil {
		return fmt.Errorf("virtualmeasure: open SDL platform: %w", err)
	}
	defer func() { err = errors.Join(err, native.Close()) }()

	r := measurement{native: native, kind: c.kind, model: model{rows: c.rows, columns: 1}}
	if c.kind == "table" {
		r.model.columns = 3
	}
	return r.run()
}

type measurement struct {
	native *sdl3.Platform
	kind   string
	model  model
	view   *widget.VirtualView
}

type frameSample struct {
	wall, draw time.Duration
	skips      int
	commands   int
}

type phase struct {
	name        string
	frames      int
	samples     [samples]frameSample
	total, peak calls
	allocated   uint64
	allocations uint64
	retained    uint64
}

func (r *measurement) run() error {
	baseline := r.liveHeap()
	phases := [...]phase{{name: "cold", frames: 1}, {name: "small_scroll", frames: samples}, {name: "far_jump", frames: samples}}
	for i := range phases {
		p := &phases[i]
		if err := r.measure(p); err != nil {
			return fmt.Errorf("virtualmeasure: %s %d rows, %s: %w", r.kind, r.model.rows, p.name, err)
		}
		p.retained = r.liveHeap()
	}
	fmt.Printf("widget=%s model_rows=%d columns=%d logical_viewport=%dx%d post_gc_pre_widget_heap_bytes=%d GOGC=%q GOMEMLIMIT=%q\n",
		r.kind, r.model.rows, r.model.columns, width, height, baseline, os.Getenv("GOGC"), os.Getenv("GOMEMLIMIT"))
	for i := range phases {
		phases[i].report(baseline)
	}
	return nil
}

func (r *measurement) liveHeap() uint64 {
	runtime.GC()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	runtime.KeepAlive(r) // Keep the platform, widget and model live through each snapshot.
	return mem.HeapAlloc
}

func (r *measurement) measure(p *phase) error {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := range p.frames {
		target := 0
		switch p.name {
		case "small_scroll":
			target = i + 1
		case "far_jump":
			// Alternate long distances in both directions. Each target is
			// distinct and can align to the top without hitting the end clamp.
			target = r.model.rows - 1000 - i
			if i%2 == 1 {
				target = r.model.rows/4 + i
			}
		}
		r.model.calls = calls{}
		sample, err := r.frame(target)
		if err != nil {
			return fmt.Errorf("frame %d to row %d: %w", i+1, target, err)
		}
		p.samples[i] = sample
		p.observe(r.model.calls)
	}
	runtime.ReadMemStats(&after)
	p.allocated = after.TotalAlloc - before.TotalAlloc
	p.allocations = after.Mallocs - before.Mallocs
	return nil
}

func (r *measurement) frame(target int) (frameSample, error) {
	if err := r.pump(); err != nil {
		return frameSample{}, err
	}
	start := time.Now()
	if r.view == nil {
		style := widget.DefaultStyle()
		if r.kind == "list" {
			r.view = widget.NewVirtualList("measure", &r.model, style, nil)
		} else {
			r.view = widget.NewVirtualTable("measure", []string{"Row", "Value", "Other"}, &r.model, style, nil)
		}
	} else if err := r.view.ScrollTo(rowID(target)); err != nil {
		return frameSample{}, fmt.Errorf("scroll: %w", err)
	}
	size := ui.Size{Width: width, Height: height}
	if err := sdl3.WithLayoutText(r.native, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
		_, err := r.view.Layout(&ui.LayoutContext{Measure: measure, Shape: shape}, ui.Constraints{Min: size, Max: size})
		return err
	}); err != nil {
		return frameSample{}, fmt.Errorf("layout: %w", err)
	}
	paint := ui.NewPaintContext(ui.Point{})
	r.view.Paint(paint)
	commands := paint.Commands()
	if err := r.model.checkBudget(); err != nil {
		return frameSample{}, err
	}

	var sample frameSample
	deadline := time.Now().Add(2 * time.Second)
	for {
		drawStart := time.Now()
		result, err := r.native.DrawFrame(ui.Color{A: 255}, commands, false)
		drawEnd := time.Now()
		sample.draw += drawEnd.Sub(drawStart)
		if err != nil {
			return frameSample{}, fmt.Errorf("draw: %w", err)
		}
		if result.Presented {
			sample.wall = drawEnd.Sub(start)
			break
		}
		sample.skips++
		if drawEnd.After(deadline) {
			return frameSample{}, fmt.Errorf("no present after %d skipped draws", sample.skips)
		}
		if err := r.pump(); err != nil {
			return frameSample{}, err
		}
		time.Sleep(time.Millisecond)
	}
	sample.commands = len(commands)
	if err := r.checkPaint(commands, target); err != nil {
		return frameSample{}, err
	}
	return sample, nil
}

func (r *measurement) pump() error {
	for event, ok := r.native.PollEventResult(); ok; event, ok = r.native.PollEventResult() {
		if event.Event.Type == ui.EventQuit {
			return errors.New("native quit before measurement completed")
		}
	}
	return nil
}

func (m *model) checkBudget() error {
	c := m.calls
	if c.count > rowBudget || c.id > 2*rowBudget || c.index > rowBudget || c.cell > 2*rowBudget*m.columns {
		return fmt.Errorf("model call budget exceeded: RowCount=%d RowID=%d IndexOf=%d CellText=%d (limits: %d/%d/%d/%d)",
			c.count, c.id, c.index, c.cell, rowBudget, 2*rowBudget, rowBudget, 2*rowBudget*m.columns)
	}
	return nil
}

func (r *measurement) checkPaint(commands []ui.PaintCommand, row int) error {
	// Confirm the operation changed the frame, not just the model. The first
	// visible first-column label must be the requested row, not a header or
	// a row outside the effective clip. This also covers the cold baseline.
	var first ui.PaintCommand
	for _, cmd := range commands {
		if cmd.Type != ui.PaintText || !strings.HasPrefix(cmd.Text, "Row ") {
			continue
		}
		if cmd.Rect.Y >= height || cmd.Rect.Y+cmd.Rect.Height <= 0 {
			continue
		}
		if cmd.Clip != nil && (cmd.Clip.Height <= 0 || cmd.Rect.Y >= cmd.Clip.Y+cmd.Clip.Height || cmd.Rect.Y+cmd.Rect.Height <= cmd.Clip.Y) {
			continue
		}
		if first.Text == "" || cmd.Rect.Y < first.Rect.Y {
			first = cmd
		}
	}
	if want := "Row " + strconv.Itoa(row); first.Text != want {
		return fmt.Errorf("first visible row text = %q, want %q", first.Text, want)
	}
	return nil
}

func (p *phase) observe(c calls) {
	p.total.count += c.count
	p.total.id += c.id
	p.total.index += c.index
	p.total.cell += c.cell
	p.peak.count = max(p.peak.count, c.count)
	p.peak.id = max(p.peak.id, c.id)
	p.peak.index = max(p.peak.index, c.index)
	p.peak.cell = max(p.peak.cell, c.cell)
}

func (p *phase) report(baseline uint64) {
	var wall, draw [samples]time.Duration
	var skips, maxCommands int
	for i, s := range p.samples[:p.frames] {
		wall[i], draw[i] = s.wall, s.draw
		skips += s.skips
		maxCommands = max(maxCommands, s.commands)
	}
	slices.Sort(wall[:p.frames])
	slices.Sort(draw[:p.frames])
	p50, p95 := (p.frames+1)/2-1, (p.frames*95+99)/100-1
	fmt.Printf("phase=%s frames=%d wall_p50=%s wall_p95=%s wall_max=%s native_draw_p50=%s native_draw_p95=%s native_draw_max=%s skipped_draws=%d max_paint_commands=%d\n",
		p.name, p.frames, wall[p50], wall[p95], wall[p.frames-1], draw[p50], draw[p95], draw[p.frames-1], skips, maxCommands)
	fmt.Printf("phase=%s go_alloc_bytes=%d go_alloc_objects=%d post_gc_live_go_heap_bytes=%d delta_from_pre_widget_bytes=%+d\n",
		p.name, p.allocated, p.allocations, p.retained, int64(p.retained)-int64(baseline))
	fmt.Printf("phase=%s model_total_row_count=%d model_total_row_id=%d model_total_index_of=%d model_total_cell_text=%d model_peak_row_count=%d model_peak_row_id=%d model_peak_index_of=%d model_peak_cell_text=%d\n",
		p.name, p.total.count, p.total.id, p.total.index, p.total.cell, p.peak.count, p.peak.id, p.peak.index, p.peak.cell)
}
