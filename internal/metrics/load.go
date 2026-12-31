package metrics

import (
	"fmt"
	"os"
	"strings"
)

func newLoad() (Metric, error) {
	return Metric{Load, "Load average", "📈", func() (Reading, error) { return readLoad("/proc/loadavg") }}, nil
}

func readLoad(path string) (Reading, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Reading{}, err
	}
	fields := strings.Fields(string(b))
	if len(fields) < 3 {
		return Reading{}, fmt.Errorf("unexpected content in %s: %q", path, b)
	}
	return Reading{fields[0], strings.Join(fields[:3], " ")}, nil
}
