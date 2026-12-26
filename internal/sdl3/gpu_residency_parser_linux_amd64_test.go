package sdl3

import (
	"testing/fstest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU residency proc snapshots", func() {
	Describe("smaps_rollup", func() {
		It("keeps PSS and private counters separate in kernel kB (KiB)", func() {
			got, err := parseResidencyProcess("header\nRss: 120 kB\nPss: 34 kB\nPss_Anon: 12 kB\nPrivate_Clean: 2 kB\nPrivate_Dirty: 20 kB\nPrivate_Hugetlb: 0 kB\n")
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(residencyProcess{pssKiB: 34, privateCleanKiB: 2, privateDirtyKiB: 20, privateHugeKiB: new(uint64(0))}))
		})

		It("does not convert an omitted optional private huge-page counter to zero", func() {
			got, err := parseResidencyProcess("Pss: 0 kB\nPrivate_Clean: 0 kB\nPrivate_Dirty: 0 kB\n")
			Expect(err).NotTo(HaveOccurred())
			Expect(got.privateHugeKiB).To(BeNil())
		})

		DescribeTable("rejects missing or invalid required counters", func(input, message string) {
			_, err := parseResidencyProcess(input)
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
			Entry("missing private", "Pss: 0 kB\nPrivate_Clean: 0 kB\n", "missing Private_Dirty"),
			Entry("wrong unit", "Pss: 42 B\n", "Pss"),
			Entry("duplicate", "Pss: 4 kB\nPss: 5 kB\n", "duplicate Pss"),
			Entry("overflowing private subtotal", "Pss: 1 kB\nPrivate_Clean: 18446744073709551615 kB\nPrivate_Dirty: 1 kB\n", "private subtotal overflows"),
		)
	})

	Describe("DRM fdinfo", func() {
		It("deduplicates descriptors by device and client, not by descriptor or driver", func() {
			const one = "drm-driver: i915\ndrm-pdev: 0000:00:02.0\ndrm-client-id: 7\n"
			const otherDevice = "drm-driver: i915\ndrm-pdev: 0000:00:03.0\ndrm-client-id: 7\n"
			const otherClient = "drm-driver: i915\ndrm-pdev: 0000:00:02.0\ndrm-client-id: 9\n"
			const memory = "drm-total-system0: 2 MiB\ndrm-resident-system0: 1024 KiB\ndrm-shared-system0: 0\ndrm-total-vram: 4096\n"
			const sameMemory = "drm-total-system0: 2048 KiB\ndrm-memory-system0: 1 MiB\ndrm-shared-system0: 0 B\ndrm-total-vram: 4 KiB\n"
			snapshot, err := readResidencyDRM(fstest.MapFS{
				"4": {Data: []byte(one + memory)}, "5": {Data: []byte(one + sameMemory)},
				"6": {Data: []byte(otherDevice + memory)}, "7": {Data: []byte(otherClient + memory)},
				"8": {Data: []byte("pos: 0\nflags: 02\n")},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot).To(HaveLen(3))
			client := snapshot[residencyDRMID{driver: "i915", device: "0000:00:02.0", client: 7}]
			Expect(client.fds).To(Equal([]string{"4", "5"}))
			Expect(client.regions["system0"]).To(Equal(residencyDRMRegion{
				total:    &residencyBytes{raw: "2 MiB", bytes: 2 << 20},
				resident: &residencyBytes{raw: "1024 KiB", bytes: 1 << 20},
				shared:   &residencyBytes{raw: "0", bytes: 0},
			}))
			Expect(client.regions["vram"].resident).To(BeNil())
		})

		It("does not combine an alias with the canonical resident counter", func() {
			id, regions, err := parseResidencyDRM("drm-driver: amdgpu\ndrm-client-id: 0\ndrm-memory-vram: 2 KiB\ndrm-resident-vram: 2048\n")
			Expect(err).NotTo(HaveOccurred())
			Expect(id.client).To(BeZero())
			Expect(regions["vram"]).To(Equal(residencyDRMRegion{resident: &residencyBytes{raw: "2048", bytes: 2048}}))
		})

		DescribeTable("rejects ambiguous recognized DRM data", func(input, message string) {
			_, _, err := parseResidencyDRM("drm-driver: i915\n" + input)
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
			Entry("driver without client identity", "drm-total-vram: 0\n", "missing drm-client-id"),
			Entry("invalid client identity", "drm-client-id: nope\n", "drm-client-id"),
			Entry("wrong size units", "drm-client-id: 7\ndrm-total-vram: 1 GB\n", "drm-total-vram"),
			Entry("overflowing bytes", "drm-client-id: 7\ndrm-resident-vram: 18446744073709551615 MiB\n", "overflows"),
			Entry("conflicting aliases", "drm-client-id: 7\ndrm-resident-vram: 4\ndrm-memory-vram: 8\n", "conflict"),
			Entry("duplicate key", "drm-client-id: 7\ndrm-total-vram: 0\ndrm-total-vram: 0\n", "duplicate drm-total-vram"),
		)

		It("rejects inconsistent duplicate descriptor accounting rather than summing it", func() {
			const identity = "drm-driver: i915\ndrm-client-id: 9\n"
			_, err := readResidencyDRM(fstest.MapFS{
				"4": {Data: []byte(identity + "drm-resident-system0: 4 KiB\n")},
				"5": {Data: []byte(identity + "drm-resident-system0: 1 KiB\n")},
			})
			Expect(err).To(MatchError(ContainSubstring("inconsistent duplicate")))
		})

		Context("DRM client attribution from claim through idle", func() {
			const gpu = "drm-driver: i915\ndrm-pdev: 0000:00:02.0\n"
			const otherGPU = "drm-driver: i915\ndrm-pdev: 0000:03:00.0\n"
			const observed = gpu + "drm-client-id: 7\n"
			const spare = gpu + "drm-client-id: 9\n"
			const baselineID = gpu + "drm-client-id: 11\n"
			const zero = "drm-total-system0: 0\ndrm-resident-system0: 0\ndrm-shared-system0: 0\n"
			const used = "drm-total-system0: 10 KiB\ndrm-resident-system0: 8 KiB\ndrm-shared-system0: 0\n"
			const partial = "drm-total-system0: 0\n"
			var baseline, claimed residencyDRMSnapshot
			var active residencyDRMActive
			var files fstest.MapFS
			BeforeEach(func() {
				files = fstest.MapFS{"6": {Data: []byte(baselineID + zero)}}
				var err error
				baseline, err = readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				files["4"] = &fstest.MapFile{Data: []byte(observed + used)}
				files["5"] = &fstest.MapFile{Data: []byte(spare + zero)}
				claimed, err = readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				active, err = claimed.activeFrom(baseline)
				Expect(err).NotTo(HaveOccurred())
			})

			It("picks the one new memory-using client, not preexisting activity or zero clients", func() {
				Expect(active.candidate.client).To(Equal(uint64(7)))
				Expect(active.qualify(claimed, true)).To(Succeed())
				files["6"] = &fstest.MapFile{Data: []byte(baselineID + used)}
				files["4"] = &fstest.MapFile{Data: []byte(observed + zero)}
				snapshot, err := readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				Expect(active.qualify(snapshot, true)).To(MatchError(ContainSubstring("no positive total and resident")))
			})

			DescribeTable("refuses active late arrivals regardless of other good counters", func(fdinfo string) {
				files["8"] = &fstest.MapFile{Data: []byte(fdinfo)}
				late, err := readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				Expect(active.qualify(late, true)).To(MatchError(ContainSubstring("unexpected DRM client")))
			},
				Entry("same GPU with missing counters", gpu+"drm-client-id: 12\n"+partial),
				Entry("same GPU with complete counters", gpu+"drm-client-id: 12\n"+zero),
				Entry("another GPU with complete counters", otherGPU+"drm-client-id: 7\n"+used),
			)

			It("refuses disappearing clients, including spare clients", func() {
				delete(files, "5")
				snapshot, err := readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				Expect(active.qualify(snapshot, true)).To(MatchError(ContainSubstring("client disappeared")))
			})

			It("requires each same-device client's counters, not just the candidate's", func() {
				files["6"] = &fstest.MapFile{Data: []byte(baselineID + partial)}
				snapshot, err := readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				Expect(active.qualify(snapshot, true)).To(MatchError(ContainSubstring("missing total, resident, or shared counters")))
			})

			It("does not switch to a second client when its memory usage becomes nonzero", func() {
				files["5"] = &fstest.MapFile{Data: []byte(spare + used)}
				snapshot, err := readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				Expect(active.qualify(snapshot, true)).To(MatchError(ContainSubstring("second new client")))
			})

			DescribeTable("refuses ambiguous or incomplete attribution at claim", func(fdinfo, message string) {
				files["5"] = &fstest.MapFile{Data: []byte(fdinfo)}
				snapshot, err := readResidencyDRM(files)
				Expect(err).NotTo(HaveOccurred())
				_, err = snapshot.activeFrom(baseline)
				Expect(err).To(MatchError(ContainSubstring(message)))
			},
				Entry("same GPU with competing allocations", spare+used, "multiple new clients"),
				Entry("same GPU with missing counters", spare+partial, "missing total, resident, or shared counters"),
				Entry("another GPU with zero counters", otherGPU+"drm-client-id: 9\n"+zero, "span multiple devices"),
				Entry("unknown PCI device", "drm-driver: i915\ndrm-client-id: 9\n"+zero, "missing its PCI device identity"),
			)

			It("refuses a snapshot with no new clients", func() {
				_, err := claimed.activeFrom(claimed)
				Expect(err).To(MatchError(ContainSubstring("no new DRM client")))
			})
		})
	})
})
