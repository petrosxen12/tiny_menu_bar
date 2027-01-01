package metrics

import (
	"testing"

	"github.com/shirou/gopsutil/v4/mem"
)

func TestMemoryUsage(t *testing.T) {
	const gib = 1 << 30
	for name, tc := range map[string]struct {
		in   mem.VirtualMemoryStat
		want usageStats
	}{
		// Used and UsedPercent treat shared memory as free; they must be ignored.
		"counts shared memory": {
			mem.VirtualMemoryStat{Total: 32 * gib, Available: 24 * gib, Used: 4 * gib, UsedPercent: 12.5, Shared: 4 * gib},
			usageStats{used: 8 * gib, total: 32 * gib, percent: 25},
		},
		"more available than total": {
			mem.VirtualMemoryStat{Total: 2 * gib, Available: 3 * gib},
			usageStats{total: 2 * gib},
		},
		"no data": {},
	} {
		if got := memoryUsage(&tc.in); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
	}
}
