package sdl3

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
)

const (
	gpuResidencyOptIn = "WELD_GPU_RESIDENCY"
	gpuResidencyChild = "weld-gpu-residency-child"
	gpuResidencyPass  = "WELD_GPU_RESIDENCY_VALIDATED"
)

var gpuResidencyError error

func TestGPUResidency(t *testing.T) {
	if os.Getenv(gpuResidencyOptIn) == "1" && os.Args[0] != gpuResidencyChild {
		private := t.TempDir()
		for key, name := range map[string]string{
			"DBUS_SESSION_BUS_ADDRESS": "absent-session",
			"DBUS_SYSTEM_BUS_ADDRESS":  "absent-system",
			"AT_SPI_BUS_ADDRESS":       "absent-atspi",
		} {
			t.Setenv(key, "unix:path="+filepath.Join(private, name))
		}
	}
	if !superviseGPUOptIn(t, gpuResidencyOptIn, gpuResidencyChild, gpuResidencyPass) {
		return
	}
	if gpuResidencyError != nil {
		t.Fatal(gpuResidencyError)
	}
	fmt.Println(gpuResidencyPass)
}

type gpuResidencyRun struct {
	start  time.Time
	frames int
}

func checkGPUResidency() (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if tid, pid := syscall.Gettid(), os.Getpid(); tid != pid {
		return fmt.Errorf("gpu residency: expected startup OS thread before SDL initialization (tid=%d, pid=%d)", tid, pid)
	}

	size, err := parseResidencySize(os.Getenv("WELD_GPU_RESIDENCY_SIZE"))
	if err != nil {
		return err
	}
	if err := checkResidencyWayland(); err != nil {
		return err
	}
	fmt.Printf("gpu-residency requested_logical=%dx%d go=%s sdl_swapchain_images=unknown sdl_default_frames_in_flight=2\n", size.X, size.Y, runtime.Version())
	run := gpuResidencyRun{start: time.Now()}
	if _, err := run.sample("process-before-device", nil); err != nil {
		return err
	}
	session, err := OpenSession()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, session.Close()) }()
	if !sdl.IsMainThread() || sdl.GetCurrentVideoDriver() != "wayland" {
		return errors.New("gpu residency: expected Wayland on SDL's main thread")
	}
	baseline, err := run.sample("sdl-video-only", nil)
	if err != nil {
		return err
	}

	// Hold one extra lease to observe the same device before the window
	// exists and again after the window releases its presenter and claim.
	var info gpuDeviceInfo
	device, err := session.gpuDevice.acquire(func() (*hardwareGPU, gpuDeviceInfo, error) {
		gpu, infoCopy, err := newHardwareGPU()
		info = infoCopy
		return gpu, infoCopy, err
	})
	if err != nil {
		return err
	}
	leased := true
	defer func() {
		if leased {
			err = errors.Join(err, session.gpuDevice.release())
		}
	}()
	fmt.Printf("gpu-residency SDL=%q video=%q backend=%q physical=%q driver=%q version=%q info=%q\n",
		info.version, info.video, info.backend, info.device, info.driver, info.driverVersion, info.driverInfo)
	deviceOnly, err := run.sample("device-only", nil)
	if err != nil {
		return err
	}
	beforeClaim, deviceOnlyErr := deviceOnly.activeFrom(baseline)
	if deviceOnlyErr != nil {
		fmt.Printf("gpu-residency phase=device-only device_drm_accounting=unavailable reason=%q\n", deviceOnlyErr)
	}

	p, err := session.NewPlatform("Weld GPU memory accounting", int32(size.X), int32(size.Y), BackendGPU)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	backend, ok := p.gpu.(*platformGPUBackend)
	if !ok || p.Backend() != BackendGPU || p.FallbackReason() != nil || session.gpuDevice.device != device || session.gpuDevice.leases != 2 {
		return errors.New("gpu residency: window did not claim the same strict Vulkan device")
	}
	if !sdl.SyncWindow(p.window) {
		return gpuFailure("sync claimed empty window", sdl.GetError())
	}
	major, minor, patch := ttf.Version()
	fmt.Printf("gpu-residency SDL_ttf=%d.%d.%d\n", major, minor, patch)
	claimed, err := run.sample("claimed-empty", p)
	if err != nil {
		return err
	}
	active, err := claimed.activeFrom(baseline)
	if err != nil {
		return fmt.Errorf("gpu residency claimed-empty: %w", err)
	}
	if deviceOnlyErr == nil && beforeClaim.candidate != active.candidate {
		return fmt.Errorf("gpu residency claimed-empty: DRM candidate changed from %+v to %+v", beforeClaim.candidate, active.candidate)
	}
	fmt.Printf("gpu-residency phase=claimed-empty candidate_drm_driver=%q candidate_drm_pdev=%q candidate_drm_client_id=%d\n",
		active.candidate.driver, active.candidate.device, active.candidate.client)

	if err := run.draw("first-clear", p, nil, 1, active); err != nil {
		return err
	}
	full := backend.presenter.paint.frame
	atlas := backend.presenter.paint.atlas
	commands := residencyTextCommands()
	if err := run.draw("text-heavy", p, commands, 5, active); err != nil {
		return err
	}
	if backend.presenter.paint.textStats.uploadedVertices == 0 {
		return errors.New("gpu residency: text-heavy frame uploaded no text vertices")
	}
	for _, resize := range []struct {
		phase string
		size  image.Point
		down  bool
	}{{"resize-down", size.Div(2), true}, {"resize-up", size, false}} {
		old := backend.presenter.paint.frame
		if !sdl.SetWindowSize(p.window, int32(resize.size.X), int32(resize.size.Y)) || !sdl.SyncWindow(p.window) {
			return gpuFailure(resize.phase, sdl.GetError())
		}
		if err := run.draw(resize.phase, p, commands, 1, active); err != nil {
			return err
		}
		paint := backend.presenter.paint
		resized := paint.frame
		if old.target != nil || resized == old || paint.atlas != atlas {
			return fmt.Errorf("gpu residency %s: resize did not replace only the old render target", resize.phase)
		}
		if resize.down && !(resized.width < full.width && resized.height < full.height) ||
			!resize.down && !(resized.width == full.width && resized.height == full.height) {
			return fmt.Errorf("gpu residency %s: drawable %dx%d did not resize relative to %dx%d", resize.phase, resized.width, resized.height, full.width, full.height)
		}
	}

	const settle = 500 * time.Millisecond
	time.Sleep(settle) // No test redraw requests or event pumping between snapshots.
	idle, err := run.sample("idle", p)
	if err != nil {
		return err
	}
	if err := active.qualify(idle, false); err != nil {
		return fmt.Errorf("gpu residency idle: %w", err)
	}
	if err := p.Close(); err != nil {
		return err
	}
	if backend.presenter != nil || p.window != nil || session.gpuDevice.leases != 1 || session.gpuDevice.device != device {
		return errors.New("gpu residency: window release did not preserve the observation lease")
	}
	if _, err := run.sample("window-released", nil); err != nil {
		return err
	}
	leased = false
	if err := session.gpuDevice.release(); err != nil {
		return err
	}
	if session.gpuDevice.device != nil || session.gpuDevice.leases != 0 || device.device != nil || device.abi != nil {
		return errors.New("gpu residency: final lease did not close the Vulkan device")
	}
	if _, err := run.sample("device-released", nil); err != nil {
		return err
	}
	if err := session.Close(); err != nil {
		return err
	}
	if sdl.GetCurrentVideoDriver() != "" {
		return errors.New("gpu residency: SDL video survived session shutdown")
	}
	_, err = run.sample("shutdown", nil)
	return err
}

func parseResidencySize(value string) (image.Point, error) {
	if value == "" {
		return image.Pt(960, 684), nil
	}
	w, h, _ := strings.Cut(value, "x")
	width, errW := strconv.ParseUint(w, 10, 32)
	height, errH := strconv.ParseUint(h, 10, 32)
	if errW != nil || errH != nil || width < 320 || width > 4096 || height < 240 || height > 2160 {
		return image.Point{}, fmt.Errorf("gpu residency: WELD_GPU_RESIDENCY_SIZE=%q must be WxH with width 320–4096 and height 240–2160", value)
	}
	return image.Pt(int(width), int(height)), nil
}

func checkResidencyWayland() error {
	display := os.Getenv("WAYLAND_DISPLAY")
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	driver := os.Getenv("SDL_VIDEO_DRIVER")
	if !filepath.IsAbs(runtimeDir) || os.Getenv("SDL_VIDEODRIVER") != "wayland" || (driver != "" && driver != "wayland") {
		return errors.New("gpu residency: require SDL_VIDEODRIVER=wayland, no conflicting SDL_VIDEO_DRIVER and absolute XDG_RUNTIME_DIR")
	}
	if _, present := os.LookupEnv("WAYLAND_SOCKET"); present {
		return errors.New("gpu residency: unset WAYLAND_SOCKET before launching the private Wayland proof")
	}
	socket := os.Getenv("WELD_GPU_RESIDENCY_SOCKET")
	if socket == "" || socket != display {
		return errors.New("gpu residency: WELD_GPU_RESIDENCY_SOCKET must be explicitly set and match WAYLAND_DISPLAY")
	}
	if strings.ContainsRune(socket, '/') || socket == "." || socket == ".." {
		return errors.New("gpu residency: WELD_GPU_RESIDENCY_SOCKET must be a socket basename inside XDG_RUNTIME_DIR")
	}
	if strings.HasPrefix(socket, "wayland-") {
		return errors.New("gpu residency: use a non-default private Wayland socket name (not wayland-*)")
	}
	path := filepath.Join(runtimeDir, socket)
	st, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("gpu residency: stat explicit Wayland socket: %w", err)
	}
	if st.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("gpu residency: %q is not a Wayland socket (symlinks are not allowed)", path)
	}
	return nil
}

func residencyTextCommands() []ui.PaintCommand {
	const labels = 48
	commands := make([]ui.PaintCommand, 0, labels)
	for i := range labels {
		commands = append(commands, ui.PaintCommand{
			Type: ui.PaintText, Text: fmt.Sprintf("%c%02d", 'A'+rune(i%26), i), FontSize: float32(10 + i%4),
			Rect: ui.Rect{X: float32(4 + 26*(i%6)), Y: float32(4 + 14*(i/6))}, Color: ui.Color{R: 242, G: 219, B: 91, A: 255},
		})
	}
	return commands
}

func (r *gpuResidencyRun) draw(phase string, p *Platform, commands []ui.PaintCommand, frames int, active residencyDRMActive) error {
	times := make([]time.Duration, 0, frames)
	for range frames {
		start := time.Now()
		if _, err := drawGPUPlatformFrame(p, commands, false); err != nil {
			return fmt.Errorf("gpu residency %s: %w", phase, err)
		}
		times = append(times, time.Since(start))
		r.frames++
	}
	fmt.Printf("gpu-residency phase=%s presents=%d paint_commands=%d draw_wall=%v\n", phase, frames, len(commands), times)
	drm, err := r.sample(phase, p)
	if err != nil {
		return err
	}
	if err := active.qualify(drm, phase == "text-heavy"); err != nil {
		return fmt.Errorf("gpu residency %s: %w", phase, err)
	}
	return nil
}

func (r *gpuResidencyRun) sample(phase string, p *Platform) (residencyDRMSnapshot, error) {
	drm, err := readResidencyDRM(os.DirFS("/proc/self/fdinfo"))
	if err != nil {
		return nil, fmt.Errorf("gpu residency %s: %w", phase, err)
	}
	data, err := os.ReadFile("/proc/self/smaps_rollup")
	if err != nil {
		return nil, fmt.Errorf("gpu residency %s: %w", phase, err)
	}
	process, err := parseResidencyProcess(string(data))
	if err != nil {
		return nil, fmt.Errorf("gpu residency %s: %w", phase, err)
	}
	huge := "unknown"
	if process.privateHugeKiB != nil {
		huge = strconv.FormatUint(*process.privateHugeKiB, 10)
	}
	fmt.Printf("gpu-residency phase=%s elapsed=%s presents_cumulative=%d process_pss_KiB=%d process_private_clean_KiB=%d process_private_dirty_KiB=%d process_private_KiB=%d process_private_hugetlb_KiB=%s\n",
		phase, time.Since(r.start), r.frames, process.pssKiB, process.privateCleanKiB, process.privateDirtyKiB, process.privateCleanKiB+process.privateDirtyKiB, huge)
	fmt.Printf("gpu-residency phase=%s drm_clients=%d\n", phase, len(drm))
	for _, id := range slices.SortedFunc(maps.Keys(drm), func(a, b residencyDRMID) int {
		return cmp.Or(cmp.Compare(a.driver, b.driver), cmp.Compare(a.device, b.device), cmp.Compare(a.client, b.client))
	}) {
		client := drm[id]
		fmt.Printf("gpu-residency phase=%s drm_driver=%q drm_pdev=%q drm_client_id=%d fds=%v memory_regions=%d\n", phase, id.driver, id.device, id.client, client.fds, len(client.regions))
		for _, region := range slices.Sorted(maps.Keys(client.regions)) {
			u := client.regions[region]
			fmt.Printf("gpu-residency phase=%s drm_driver=%q drm_pdev=%q drm_client_id=%d region=%q total=%q resident=%q shared=%q\n", phase, id.driver, id.device, id.client, region, u.total, u.resident, u.shared)
		}
	}
	if p != nil {
		if err := r.reportResources(phase, p); err != nil {
			return nil, fmt.Errorf("gpu residency %s: %w", phase, err)
		}
	}
	return drm, nil
}

func (r *gpuResidencyRun) reportResources(phase string, p *Platform) error {
	presenter := p.gpu.(*platformGPUBackend).presenter
	scale, err := presenter.windowScale()
	if err != nil {
		return err
	}
	if scale.physical == (image.Point{}) {
		return errors.New("window has no drawable size")
	}
	paint := presenter.paint
	frame, atlas := paint.frame, paint.atlas
	if r.frames != 0 && scale.physical != image.Pt(int(frame.width), int(frame.height)) {
		return fmt.Errorf("window drawable %v changed after verified present at %dx%d", scale.physical, frame.width, frame.height)
	}
	swapFormat := sdl.GetGPUSwapchainTextureFormat(presenter.device, p.window)
	swapBytes := "unknown"
	switch swapFormat {
	case sdl.GPUTextureFormatB8G8R8A8Unorm, sdl.GPUTextureFormatR8G8B8A8Unorm,
		sdl.GPUTextureFormatB8G8R8A8UnormSRGB, sdl.GPUTextureFormatR8G8B8A8UnormSRGB:
		swapBytes = strconv.FormatUint(uint64(scale.physical.X)*uint64(scale.physical.Y)*4, 10)
	}
	if atlas.vertices == nil || atlas.upload == nil || frame.target == nil || frame.transfer != nil {
		return errors.New("unexpected missing render resource or screenshot transfer allocation")
	}
	capacity := atlas.maxVertices * int(gpuAtlasVertexSize)
	fmt.Printf("gpu-residency phase=%s drawable=%dx%d logical=%.0fx%.0f source=%dx%d target_payload_B=%d swapchain_format=%d swapchain_one_image_estimate_B=%s atlas_estimate_per_default_page_B=4194304 atlas_page_count=unknown vertex_capacity_B=%d upload_capacity_B=%d screenshot_transfer_B=0 last_frame_vertex_payload_B=%d retained_text_entries=%d\n",
		phase, scale.physical.X, scale.physical.Y, scale.logical.Width, scale.logical.Height, frame.width, frame.height, frame.size,
		swapFormat, swapBytes, capacity, capacity, paint.textStats.uploadedVertices*int(gpuAtlasVertexSize), len(atlas.retained.entries))
	return nil
}
