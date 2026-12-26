package sdl3

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strconv"
	"strings"
)

type residencyProcess struct {
	pssKiB, privateCleanKiB, privateDirtyKiB uint64
	privateHugeKiB                           *uint64
}

func parseResidencyProcess(data string) (residencyProcess, error) {
	var snapshot residencyProcess
	values := make(map[string]uint64, 4)
	for line := range strings.SplitSeq(data, "\n") {
		key, value, _ := strings.Cut(line, ":")
		switch key {
		case "Pss", "Private_Clean", "Private_Dirty", "Private_Hugetlb":
			if _, ok := values[key]; ok {
				return snapshot, fmt.Errorf("smaps_rollup: duplicate %s", key)
			}
			fields := strings.Fields(value)
			if len(fields) != 2 || fields[1] != "kB" {
				return snapshot, fmt.Errorf("smaps_rollup: invalid %s value %q", key, value)
			}
			n, err := strconv.ParseUint(fields[0], 10, 64)
			if err != nil {
				return snapshot, fmt.Errorf("smaps_rollup: %s: %w", key, err)
			}
			values[key] = n
		}
	}
	for _, key := range []string{"Pss", "Private_Clean", "Private_Dirty"} {
		if _, ok := values[key]; !ok {
			return snapshot, fmt.Errorf("smaps_rollup: missing %s", key)
		}
	}
	snapshot = residencyProcess{pssKiB: values["Pss"], privateCleanKiB: values["Private_Clean"], privateDirtyKiB: values["Private_Dirty"]}
	if snapshot.privateCleanKiB > math.MaxUint64-snapshot.privateDirtyKiB {
		return snapshot, errors.New("smaps_rollup: private subtotal overflows KiB")
	}
	if n, ok := values["Private_Hugetlb"]; ok {
		snapshot.privateHugeKiB = new(n)
	}
	return snapshot, nil
}

type residencyDRMID struct {
	driver, device string
	client         uint64
}

type residencyBytes struct {
	raw   string // Preserve the kernel's unit, including an omitted unit.
	bytes uint64
}

func (n *residencyBytes) String() string {
	if n == nil {
		return "unknown"
	}
	return n.raw
}

func (n *residencyBytes) equal(other *residencyBytes) bool {
	if n == nil || other == nil {
		return n == other
	}
	return n.bytes == other.bytes
}

func parseResidencyBytes(raw string) (*residencyBytes, error) {
	fields := strings.Fields(raw)
	if len(fields) < 1 || len(fields) > 2 {
		return nil, fmt.Errorf("invalid memory value %q", raw)
	}
	n, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return nil, err
	}
	factor := uint64(1)
	if len(fields) == 2 {
		switch fields[1] {
		case "B":
		case "KiB":
			factor = 1 << 10
		case "MiB":
			factor = 1 << 20
		default:
			return nil, fmt.Errorf("unsupported memory unit %q", fields[1])
		}
	}
	if n > math.MaxUint64/factor {
		return nil, fmt.Errorf("%q overflows bytes", raw)
	}
	return &residencyBytes{raw: raw, bytes: n * factor}, nil
}

type residencyDRMRegion struct {
	total, resident, shared *residencyBytes
}

func (r residencyDRMRegion) equal(other residencyDRMRegion) bool {
	return r.total.equal(other.total) && r.resident.equal(other.resident) && r.shared.equal(other.shared)
}

// A zero driver means regular fdinfo, not DRM. Missing memory categories and
// a reported numeric zero are distinct. drm-memory is a deprecated resident alias.
func parseResidencyDRM(data string) (residencyDRMID, map[string]residencyDRMRegion, error) {
	var id residencyDRMID
	regions := make(map[string]residencyDRMRegion)
	seen := make(map[string]bool)
	legacy := make(map[string]*residencyBytes)
	for line := range strings.SplitSeq(data, "\n") {
		key, raw, _ := strings.Cut(line, ":")
		if !strings.HasPrefix(key, "drm-") {
			continue
		}
		value := strings.TrimSpace(raw)
		if seen[key] {
			return id, nil, fmt.Errorf("duplicate %s", key)
		}
		seen[key] = true
		switch key {
		case "drm-driver", "drm-pdev":
			if len(strings.Fields(value)) != 1 {
				return id, nil, fmt.Errorf("invalid %s %q", key, value)
			}
			if key == "drm-driver" {
				id.driver = value
			} else {
				id.device = value
			}
		case "drm-client-id":
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return id, nil, fmt.Errorf("%s: %w", key, err)
			}
			id.client = n
		default:
			category, region, _ := strings.Cut(strings.TrimPrefix(key, "drm-"), "-")
			switch category {
			case "total", "resident", "shared", "memory":
				if region == "" {
					return id, nil, fmt.Errorf("missing region in %s", key)
				}
				n, err := parseResidencyBytes(value)
				if err != nil {
					return id, nil, fmt.Errorf("%s: %w", key, err)
				}
				r := regions[region]
				switch category {
				case "total":
					r.total = n
				case "resident":
					r.resident = n
				case "shared":
					r.shared = n
				case "memory":
					legacy[region] = n
				}
				regions[region] = r
			}
		}
	}
	if len(seen) == 0 {
		return id, nil, nil
	}
	if !seen["drm-driver"] {
		return id, nil, errors.New("missing drm-driver")
	}
	if !seen["drm-client-id"] {
		return id, nil, errors.New("missing drm-client-id")
	}
	for region, n := range legacy {
		r := regions[region]
		if r.resident == nil {
			r.resident = n
			regions[region] = r
		} else if !r.resident.equal(n) {
			return id, nil, fmt.Errorf("conflicting drm-resident and drm-memory counters for %s", region)
		}
	}
	return id, regions, nil
}

type residencyDRMClient struct {
	fds     []string
	regions map[string]residencyDRMRegion
}

type residencyDRMSnapshot map[residencyDRMID]residencyDRMClient

func readResidencyDRM(fdinfo fs.FS) (residencyDRMSnapshot, error) {
	files, err := fs.ReadDir(fdinfo, ".")
	if err != nil {
		return nil, fmt.Errorf("read fdinfo: %w", err)
	}
	snapshot := make(residencyDRMSnapshot)
	for _, file := range files {
		fd := file.Name()
		data, err := fs.ReadFile(fdinfo, fd)
		if errors.Is(err, fs.ErrNotExist) {
			continue // Includes the descriptor used to list the directory itself.
		}
		if err != nil {
			return nil, fmt.Errorf("read fdinfo/%s: %w", fd, err)
		}
		id, regions, err := parseResidencyDRM(string(data))
		if err != nil {
			return nil, fmt.Errorf("fdinfo/%s: %w", fd, err)
		}
		if id.driver == "" {
			continue
		}
		client, dup := snapshot[id]
		if dup {
			same := len(client.regions) == len(regions)
			for region, usage := range client.regions {
				other, exists := regions[region]
				same = same && exists && usage.equal(other)
			}
			if !same {
				return nil, fmt.Errorf("fdinfo/%s: inconsistent duplicate DRM client %+v", fd, id)
			}
		} else {
			client.regions = regions
		}
		client.fds = append(client.fds, fd)
		snapshot[id] = client
	}
	return snapshot, nil
}

type residencyDRMActive struct {
	baseline, claimed residencyDRMSnapshot
	candidate         residencyDRMID
}

// activeFrom attributes observations to one newly visible client, not to a
// union of clients opened by different native components. fdinfo cannot prove
// that the candidate's file or any particular buffer belongs to Weld.
func (snapshot residencyDRMSnapshot) activeFrom(baseline residencyDRMSnapshot) (residencyDRMActive, error) {
	active := residencyDRMActive{baseline: baseline, claimed: snapshot}
	var driver, device string
	for id := range snapshot {
		if _, existed := baseline[id]; existed {
			continue
		}
		if id.device == "" {
			return active, fmt.Errorf("new DRM client %+v is missing its PCI device identity", id)
		}
		if device != "" && (device != id.device || driver != id.driver) {
			return active, errors.New("ambiguous DRM device: new clients span multiple devices")
		}
		driver, device = id.driver, id.device
	}
	if device == "" {
		return active, errors.New("no new DRM client observed after device creation or window claim")
	}
	for id, client := range snapshot {
		if (id.driver == driver && id.device == "") || (id.device == device && id.driver != driver) {
			return active, fmt.Errorf("ambiguous DRM device identity for client %+v", id)
		}
		if id.device != device {
			continue
		}
		used, _, err := client.memoryUse(id)
		if err != nil {
			return active, err
		}
		if _, existed := baseline[id]; existed || !used {
			continue
		}
		if active.candidate.device != "" {
			return active, errors.New("ambiguous DRM client attribution: multiple new clients report nonzero memory")
		}
		active.candidate = id
	}
	if active.candidate.device == "" {
		return active, errors.New("no new DRM client reports nonzero memory")
	}
	return active, nil
}

func (a residencyDRMActive) qualify(snapshot residencyDRMSnapshot, requireUse bool) error {
	for id := range snapshot {
		if _, ok := a.claimed[id]; !ok {
			return fmt.Errorf("unexpected DRM client after claim: %+v", id)
		}
	}
	for id, initial := range a.claimed {
		client, ok := snapshot[id]
		if !ok {
			return fmt.Errorf("DRM client disappeared after claim: %+v", id)
		}
		if id.device != a.candidate.device {
			continue
		}
		used, resident, err := client.memoryUse(id)
		if err != nil {
			return err
		}
		if len(client.regions) != len(initial.regions) {
			return fmt.Errorf("DRM client %+v changed its memory regions", id)
		}
		for region := range initial.regions {
			if _, ok := client.regions[region]; !ok {
				return fmt.Errorf("DRM client %+v lost memory region %q", id, region)
			}
		}
		if id == a.candidate {
			if requireUse && !resident {
				return fmt.Errorf("DRM candidate %+v reports no positive total and resident memory on the text-heavy phase", id)
			}
		} else if _, existed := a.baseline[id]; !existed && used {
			return fmt.Errorf("ambiguous DRM client attribution: second new client %+v reports nonzero memory", id)
		}
	}
	return nil
}

func (c residencyDRMClient) memoryUse(id residencyDRMID) (used, resident bool, err error) {
	if len(c.regions) == 0 {
		return false, false, fmt.Errorf("DRM client %+v has no memory counters", id)
	}
	for region, usage := range c.regions {
		if usage.total == nil || usage.resident == nil || usage.shared == nil {
			return false, false, fmt.Errorf("DRM client %+v region %q is missing total, resident, or shared counters", id, region)
		}
		used = used || usage.total.bytes > 0 || usage.resident.bytes > 0 || usage.shared.bytes > 0
		resident = resident || usage.total.bytes > 0 && usage.resident.bytes > 0
	}
	return used, resident, nil
}
