package runtimemeasure

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if Main(os.Getenv("WELD_TEST_MEASUREMENT_TARGET"), func(mode string, options ChildOptions) error {
		fmt.Printf("fixture_mode=%s fixture_profile=%s fixture_qualify=%t\n", mode, options.profile.mode, options.qualify)
		if os.Getenv("WELD_TEST_MEASUREMENT_FAIL") == "1" {
			return errors.New("fixture drive failed")
		}
		return nil
	}) {
		return
	}
	os.Exit(m.Run())
}

func TestSupervisedChildOptions(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, target, profile, dir, qualify, want string
		failDrive, wantFailure                    bool
	}{
		{name: "default", target: "prism", want: "fixture_mode=dummy fixture_profile= fixture_qualify=false"},
		{name: "CPU", target: "retained-window", profile: "cpu", dir: dir, want: "fixture_mode=dummy fixture_profile=cpu fixture_qualify=false"},
		{name: "alloc", target: "prism", profile: "alloc", dir: dir, want: "fixture_mode=dummy fixture_profile=alloc fixture_qualify=false"},
		{name: "qualify", target: "prism", qualify: "1", want: "fixture_mode=dummy fixture_profile= fixture_qualify=true"},
		{name: "qualify zero", target: "prism", qualify: "0", want: "fixture_mode=dummy fixture_profile= fixture_qualify=false"},
		{name: "reject qualification typo", target: "prism", qualify: "l", want: "WELD_RUNTIME_QUALIFY must be empty, 0, or 1", wantFailure: true},
		{name: "failed qualified drive has no success markers", target: "prism", qualify: "1", want: "fixture drive failed", failDrive: true, wantFailure: true},
		{name: "default multiwindow", target: "multiwindow", want: "fixture_mode=dummy fixture_profile= fixture_qualify=false"},
		{name: "separate profile from qualification", target: "prism", profile: "cpu", dir: dir, qualify: "1", want: "requires an unprofiled run", wantFailure: true},
		{name: "only one profile", target: "prism", profile: "cpu,alloc", dir: dir, want: "invalid mode", wantFailure: true},
		{name: "profile requires directory", target: "prism", profile: "cpu", want: "output directory is required", wantFailure: true},
		{name: "directory requires profile", target: "prism", dir: dir, want: "output directory requires a mode", wantFailure: true},
		{name: "directory must exist", target: "prism", profile: "alloc", dir: filepath.Join(dir, "missing"), want: "WELD_RUNTIME_PROFILE_DIR:", wantFailure: true},
		{name: "refuse regular file", target: "prism", profile: "alloc", dir: file, want: "is not a directory", wantFailure: true},
		{name: "multiwindow rejects profile", target: "multiwindow", profile: "cpu", dir: dir, want: "multiwindow does not support", wantFailure: true},
		{name: "multiwindow rejects profile directory", target: "multiwindow", dir: dir, want: "multiwindow does not support", wantFailure: true},
		{name: "multiwindow rejects qualification", target: "multiwindow", qualify: "1", want: "multiwindow does not support", wantFailure: true},
		{name: "default timing", target: "timing", want: "fixture_mode=dummy fixture_profile= fixture_qualify=false"},
		{name: "timing rejects profile", target: "timing", profile: "cpu", dir: dir, want: "timing does not support", wantFailure: true},
		{name: "timing rejects profile directory", target: "timing", dir: dir, want: "timing does not support", wantFailure: true},
		{name: "timing rejects qualification", target: "timing", qualify: "1", want: "timing does not support", wantFailure: true},
		{name: "timing rejects disabled qualification flag", target: "timing", qualify: "0", want: "timing does not support", wantFailure: true},
		{name: "failed drive has no completion", target: "prism", profile: "alloc", dir: dir, want: "fixture drive failed", failDrive: true, wantFailure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe)
			cmd.Args[0] = child
			failDrive := "0"
			if tc.failDrive {
				failDrive = "1"
			}
			cmd.Env = append(os.Environ(), "WELD_RUNTIME_MEASURE=1", "WELD_RUNTIME_MEASURE_MODE=dummy",
				"WELD_RUNTIME_PROFILE="+tc.profile, "WELD_RUNTIME_PROFILE_DIR="+tc.dir, "WELD_RUNTIME_QUALIFY="+tc.qualify,
				"WELD_TEST_MEASUREMENT_TARGET="+tc.target, "WELD_TEST_MEASUREMENT_FAIL="+failDrive)
			out, err := cmd.CombinedOutput()
			output := string(out)
			if ctx.Err() != nil || (err != nil) != tc.wantFailure || !strings.Contains(output, tc.want) {
				t.Fatalf("child error=%v context=%v; want failure=%t and %q\n%s", err, ctx.Err(), tc.wantFailure, tc.want, output)
			}
			if tc.wantFailure && strings.Contains(output, completed) || !tc.wantFailure && !strings.HasSuffix(output, completed+"\n") {
				t.Errorf("unexpected completion marker state\n%s", output)
			}
			if qualified := tc.qualify == "1" && !tc.wantFailure; strings.Contains(output, "timing_qualification=passed") != qualified {
				t.Errorf("want qualification marker %t\n%s", qualified, output)
			}
			if tc.wantFailure && !tc.failDrive && strings.Contains(output, "fixture_mode=") {
				t.Errorf("invalid options reached the workload\n%s", output)
			}
			marker := "profile_mode=" + tc.profile + " timing_baseline=not-qualified"
			if wantMarker := tc.profile != "" && (!tc.wantFailure || tc.failDrive); strings.Contains(output, marker) != wantMarker {
				t.Errorf("want profile marker %t\n%s", wantMarker, output)
			}
		})
	}
}
