package metrics

import (
	"fmt"
	"strings"
)

// usageStats describes how much of some space, in bytes, is in use.
type usageStats struct {
	used, total uint64
	percent     float64
}

func (s usageStats) reading() Reading {
	short := fmt.Sprintf("%.0f%%", s.percent)
	return Reading{Short: short, Detail: fmt.Sprintf("%s / %s (%s)", formatBytes(s.used), formatBytes(s.total), short)}
}

func formatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// shortenBytes turns "1.2 MiB" into "1.2M".
func shortenBytes(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, " ", ""), "iB")
}
