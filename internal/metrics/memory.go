package metrics

import (
	"github.com/shirou/gopsutil/v4/mem"
)

func newMemory() (Metric, error) {
	return Metric{ID: Memory, Name: "Memory", Icon: "💾", Sample: func() (Reading, error) {
		stats, err := readMemory()
		return stats.reading(), err
	}}, nil
}

func readMemory() (usageStats, error) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return usageStats{}, err
	}
	return memoryUsage(v), nil
}

// memoryUsage counts everything applications could not claim as used. The
// library's own Used treats all of the page cache as free, including shared
// memory, which cannot simply be dropped.
func memoryUsage(v *mem.VirtualMemoryStat) usageStats {
	stats := usageStats{total: v.Total}
	if v.Available < v.Total {
		stats.used = v.Total - v.Available
		stats.percent = 100 * float64(stats.used) / float64(v.Total)
	}
	return stats
}
