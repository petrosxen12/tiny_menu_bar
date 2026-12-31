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
	return usageStats{used: v.Used, total: v.Total, percent: v.UsedPercent}, nil
}
