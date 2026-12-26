package runtimemeasure

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
)

// activeProfile belongs to the drive goroutine in a single measurement child.
// A zero value adds no profiling, file operations, or collections.
type activeProfile struct {
	mode, dir string
	cpu       *profileFile
}

// newActiveProfile selects one profile for one child. The caller supplies an
// existing, trusted output directory dedicated to the run. Failed runs can
// leave incomplete artifacts; use a fresh directory for each run.
func newActiveProfile(mode, dir string) (activeProfile, error) {
	switch mode {
	case "":
		if dir != "" {
			return activeProfile{}, errors.New("runtime profile: output directory requires a mode")
		}
	case "cpu", "alloc":
		if dir == "" {
			return activeProfile{}, errors.New("runtime profile: output directory is required")
		}
	default:
		return activeProfile{}, fmt.Errorf("runtime profile: invalid mode %q (want cpu, alloc, or unset)", mode)
	}
	return activeProfile{mode: mode, dir: dir}, nil
}

// start runs once, after idle and before the active-start snapshot. CPU
// sampling is process-wide; it does not measure native or GPU execution in
// detail. The boundary includes the driver's adjacent snapshot work.
func (p *activeProfile) start() error {
	switch p.mode {
	case "cpu":
		file, err := p.create("active.cpu.pprof")
		if err != nil {
			return err
		}
		cpu := &profileFile{file: file}
		if err := pprof.StartCPUProfile(cpu); err != nil {
			return errors.Join(fmt.Errorf("runtime profile: start CPU: %w", err), cpu.close())
		}
		p.cpu = cpu
	case "alloc":
		if runtime.MemProfileRate == 0 {
			return errors.New("runtime profile: Go allocation sampling is disabled")
		}
		return p.writeAlloc("active.alloc.before.pprof")
	}
	return nil
}

// stopCPU stops sampling immediately after the active-end snapshot, before
// the drain. It is also safe to defer for cleanup after a failed drive. It
// never stops a profiler that this helper did not start.
func (p *activeProfile) stopCPU() error {
	if p.cpu == nil {
		return nil
	}
	pprof.StopCPUProfile() // All writes have completed before inspecting writeErr.
	cpu := p.cpu
	p.cpu = nil
	return errors.Join(cpu.writeErr, cpu.close())
}

// finishAlloc runs once after a successful active-end snapshot and drain,
// before teardown. For allocation growth, read the cumulative profiles with:
//
//	go tool pprof -sample_index=alloc_space -base active.alloc.before.pprof active.alloc.after.pprof
//
// Use alloc_objects for counts. This is sampled, whole-process Go allocation
// activity, not an exact interval counter, retained heap, or native/GPU memory.
// The delta can include snapshot overhead, process background work and any
// in-flight active work completing during the drain. Use unprofiled runs for
// timing comparisons.
func (p *activeProfile) finishAlloc() error {
	if p.mode != "alloc" {
		return nil
	}
	return p.writeAlloc("active.alloc.after.pprof")
}

func (p *activeProfile) writeAlloc(name string) error {
	file, err := p.create(name)
	if err != nil {
		return err
	}
	// The allocation profile can be up to two GC cycles behind. Advance it
	// at both boundaries, outside the timed interval, without changing the
	// process's sampling rate. Activity during the collections can still leak
	// across the sampled boundaries.
	runtime.GC()
	runtime.GC()
	out := profileFile{file: file}
	if err := pprof.Lookup("allocs").WriteTo(&out, 0); err != nil && out.writeErr == nil {
		out.writeErr = fmt.Errorf("runtime profile: write %q: %w", file.Name(), err)
	}
	return errors.Join(out.writeErr, out.close())
}

func (p *activeProfile) create(name string) (*os.File, error) {
	path := filepath.Join(p.dir, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("runtime profile: create %q: %w", path, err)
	}
	return file, nil
}

// profileFile records write errors because StopCPUProfile does not return them.
type profileFile struct {
	file     *os.File
	writeErr error
}

func (f *profileFile) Write(data []byte) (int, error) {
	n, err := f.file.Write(data)
	if err != nil && f.writeErr == nil {
		f.writeErr = fmt.Errorf("runtime profile: write %q: %w", f.file.Name(), err)
	}
	return n, err
}

func (f *profileFile) close() error {
	if err := f.file.Close(); err != nil {
		return fmt.Errorf("runtime profile: close %q: %w", f.file.Name(), err)
	}
	return nil
}
