package metrics

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// writeFiles creates files under root from relative paths and contents.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A failed read must not masquerade as a genuine 0%.
func TestReadMarksMissingReadings(t *testing.T) {
	for err, want := range map[error]Reading{
		errors.New("boom"): {"--", "unavailable"},
		errMeasuring:       {"--", "measuring…"},
	} {
		m := Metric{CPU, "CPU", "⚡", func() (Reading, error) { return Reading{"0%", "0%"}, err }}
		if got := m.Read(); got != want {
			t.Errorf("Read() = %q, want %q", got, want)
		}
	}
}

func TestAvailableMetricsAreListed(t *testing.T) {
	for _, m := range Available() {
		if !slices.Contains(IDs, m.ID) {
			t.Errorf("%q is missing from IDs, so choosing it would not be remembered", m.ID)
		}
	}
}

// Regression: sampling used to sleep for a second, during which clicks were lost.
func TestRealSamplersDoNotBlock(t *testing.T) {
	s := newCPUSampler()
	time.Sleep(150 * time.Millisecond)
	start := time.Now()
	pct, err := s.sample()
	if err != nil || pct < 0 || pct > 100 {
		t.Errorf("cpu sample = %v, %v", pct, err)
	}
	memory, err := readMemory()
	if err != nil || memory.total == 0 || memory.used > memory.total {
		t.Errorf("memory = %+v, %v", memory, err)
	}
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Errorf("sampling took %v", took)
	}
}
