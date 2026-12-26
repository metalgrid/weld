package runtimemeasure

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"
)

func TestActiveProfileConfiguration(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ mode, dir, want string }{
		{"", "", ""},
		{"cpu", dir, ""},
		{"alloc", dir, ""},
		{"both", dir, "invalid mode"},
		{"cpu,alloc", dir, "invalid mode"},
		{"cpu", "", "output directory is required"},
		{"", dir, "output directory requires a mode"},
	} {
		_, err := newActiveProfile(tc.mode, tc.dir)
		if tc.want == "" {
			if err != nil {
				t.Errorf("mode %q: %v", tc.mode, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("mode %q: got %v; want %q", tc.mode, err, tc.want)
		}
	}
}

func TestActiveProfileNoClobber(t *testing.T) {
	for _, tc := range []struct{ mode, existing string }{
		{"cpu", "active.cpu.pprof"},
		{"alloc", "active.alloc.before.pprof"},
		{"alloc", "active.alloc.after.pprof"},
	} {
		t.Run(tc.existing, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.existing)
			const original = "keep this data"
			if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			p, err := newActiveProfile(tc.mode, dir)
			if err != nil {
				t.Fatal(err)
			}
			err = p.start()
			if err == nil {
				err = errors.Join(p.stopCPU(), p.finishAlloc())
			}
			if !errors.Is(err, os.ErrExist) || !strings.Contains(err.Error(), tc.existing) {
				t.Fatalf("got %v; want a collision at %s", err, path)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != original {
				t.Fatalf("original data changed: %q, %v", data, err)
			}
		})
	}
}

func TestActiveProfileSubprocess(t *testing.T) {
	for _, mode := range []string{"disabled", "cpu", "cpu-busy", "cpu-io-error", "alloc", "alloc-disabled"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestActiveProfileChild$")
			cmd.Env = append(os.Environ(), "WELD_TEST_ACTIVE_PROFILE="+mode, "WELD_TEST_ACTIVE_PROFILE_DIR="+dir)
			switch mode {
			case "alloc":
				cmd.Env = append(cmd.Env, "GODEBUG=memprofilerate=1")
			case "alloc-disabled":
				cmd.Env = append(cmd.Env, "GODEBUG=memprofilerate=0")
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("profile child: %v (context: %v)\n%s", err, ctx.Err(), out)
			}

			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "disabled", "alloc-disabled":
				if len(entries) != 0 {
					t.Fatalf("got profile files: %v", entries)
				}
			case "cpu":
				if len(entries) != 1 {
					t.Fatalf("want one CPU profile, got %v", entries)
				}
				data := readActiveProfile(t, dir, "active.cpu.pprof")
				if !bytes.Contains(data, []byte("cpu")) {
					t.Fatal("CPU profile is missing the cpu sample type")
				}
				// The profiler emits the workload symbol only if it samples the stack.
				if !bytes.Contains(data, []byte(".burnCPUForActiveProfile")) {
					t.Fatal("CPU profile is missing a sample of the active workload")
				}
			case "alloc":
				if len(entries) != 2 {
					t.Fatalf("want only the two allocation profiles, got %v", entries)
				}
				before := readActiveProfile(t, dir, "active.alloc.before.pprof")
				after := readActiveProfile(t, dir, "active.alloc.after.pprof")
				const allocation = "allocateDuringActiveProfile"
				for _, data := range [][]byte{before, after} {
					if !bytes.Contains(data, []byte("alloc_space")) || !bytes.Contains(data, []byte("allocateBeforeActiveProfile")) {
						t.Fatal("allocation profile is missing its sample type or baseline allocations")
					}
				}
				if bytes.Contains(before, []byte(allocation)) || !bytes.Contains(after, []byte(allocation)) {
					t.Fatal("active allocations must appear only in the post-active cumulative snapshot")
				}
			}
		})
	}
}

func TestActiveProfileChild(t *testing.T) {
	mode := os.Getenv("WELD_TEST_ACTIVE_PROFILE")
	if mode == "" {
		t.Skip("subprocess only")
	}
	dir := os.Getenv("WELD_TEST_ACTIVE_PROFILE_DIR")
	switch mode {
	case "disabled":
		var p activeProfile
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if err := errors.Join(p.start(), p.stopCPU(), p.finishAlloc()); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		if after.NumForcedGC != before.NumForcedGC {
			t.Fatal("disabled profile forced a collection")
		}
		if err := pprof.StartCPUProfile(io.Discard); err != nil {
			t.Fatal(err)
		}
		if err := p.stopCPU(); err != nil {
			t.Fatal(err)
		}
		assertCPUProfileInUse(t)
		pprof.StopCPUProfile()
	case "cpu", "cpu-busy", "cpu-io-error":
		p, err := newActiveProfile("cpu", dir)
		if err != nil {
			t.Fatal(err)
		}
		if mode == "cpu-busy" {
			if err := pprof.StartCPUProfile(io.Discard); err != nil {
				t.Fatal(err)
			}
			defer pprof.StopCPUProfile()
			if err := p.start(); err == nil || !strings.Contains(err.Error(), "cpu profiling already in use") {
				t.Fatalf("got %v; want a CPU profiler conflict", err)
			}
			if err := p.stopCPU(); err != nil {
				t.Fatal(err)
			}
			assertCPUProfileInUse(t)
			return
		}
		if err := p.start(); err != nil {
			t.Fatal(err)
		}
		assertCPUProfileInUse(t)
		if mode == "cpu-io-error" {
			// Close the underlying descriptor before the profiler writes its gzip stream.
			if err := p.cpu.file.Close(); err != nil {
				t.Fatal(err)
			}
			if err := p.stopCPU(); !errors.Is(err, os.ErrClosed) || !strings.Contains(err.Error(), "write") || !strings.Contains(err.Error(), "close") {
				t.Fatalf("got %v; want both the CPU write and close errors", err)
			}
		} else {
			burnCPUForActiveProfile(500 * time.Millisecond)
			if err := p.stopCPU(); err != nil {
				t.Fatal(err)
			}
		}
		if err := p.stopCPU(); err != nil {
			t.Fatal(err)
		}
		if err := pprof.StartCPUProfile(io.Discard); err != nil {
			t.Fatalf("CPU profiler was not released: %v", err)
		}
		pprof.StopCPUProfile()
	case "alloc", "alloc-disabled":
		p, err := newActiveProfile("alloc", dir)
		if err != nil {
			t.Fatal(err)
		}
		if mode == "alloc-disabled" {
			if err := p.start(); err == nil || !strings.Contains(err.Error(), "sampling is disabled") {
				t.Fatalf("got %v; want refusal when allocation sampling is disabled", err)
			}
			return
		}
		before := allocateBeforeActiveProfile()
		if err := p.start(); err != nil {
			t.Fatal(err)
		}
		after := allocateDuringActiveProfile()
		if err := p.finishAlloc(); err != nil {
			t.Fatal(err)
		}
		runtime.KeepAlive(before)
		runtime.KeepAlive(after)
	default:
		t.Fatalf("unknown subprocess mode %q", mode)
	}
}

func assertCPUProfileInUse(t *testing.T) {
	t.Helper()
	if err := pprof.StartCPUProfile(io.Discard); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("got %v; want CPU profiler in use", err)
	}
}

// Keep a recognizable frame on the stack across several sampling periods.
//
//go:noinline
func burnCPUForActiveProfile(duration time.Duration) uint64 {
	var value uint64
	for start := time.Now(); time.Since(start) < duration; {
		for range 10_000 {
			value = value*1664525 + 1013904223
		}
	}
	return value
}

// Keep the sites distinguishable in the profile.
//
//go:noinline
func allocateBeforeActiveProfile() []byte { return make([]byte, 1024) }

//go:noinline
func allocateDuringActiveProfile() []byte { return make([]byte, 1024) }

func readActiveProfile(t *testing.T, dir, name string) []byte {
	t.Helper()
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("%s is not a private regular file: %v", path, info.Mode())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(gz)
	if err := errors.Join(err, gz.Close()); err != nil {
		t.Fatal(err)
	}
	return payload
}
