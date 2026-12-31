package metrics

import (
	"syscall"
)

const fullDisk = 95 // percent

func newDisk() (Metric, error) {
	return Metric{ID: Disk, Name: "Disk", Icon: "📁", Alerts: true, Sample: func() (Reading, error) {
		stats, err := readDisk("/")
		r := stats.reading()
		r.Alert = stats.percent >= fullDisk
		return r, err
	}}, nil
}

func readDisk(path string) (usageStats, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return usageStats{}, err
	}
	block := uint64(fs.Bsize)
	used := (fs.Blocks - fs.Bfree) * block
	stats := usageStats{used: used, total: fs.Blocks * block}
	// Like df: space reserved for root counts as neither used nor available.
	if usable := used + fs.Bavail*block; usable > 0 {
		stats.percent = 100 * float64(used) / float64(usable)
	}
	return stats, nil
}
