package metrics

import (
	"fmt"
	"os"
	"strings"
)

func newLoad() (Metric, error) {
	return Metric{ID: Load, Name: "Load average", Icon: "📈", Sample: func() (Reading, error) {
		return readLoad("/proc/loadavg")
	}}, nil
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
	return Reading{Short: fields[0], Detail: strings.Join(fields[:3], " ")}, nil
}
