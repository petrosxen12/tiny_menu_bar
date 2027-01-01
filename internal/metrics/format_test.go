package metrics

import (
	"testing"
)

func TestFormatBytes(t *testing.T) {
	for in, want := range map[uint64]string{
		0:         "0 B",
		1023:      "1023 B",
		1024:      "1.0 KiB",
		1536:      "1.5 KiB",
		16 << 30:  "16.0 GiB",
		1<<64 - 1: "16.0 EiB",
	} {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}
