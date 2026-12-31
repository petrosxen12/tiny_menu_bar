package metrics

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
		errors.New("boom"): {Short: "--", Detail: "unavailable"},
		errMeasuring:       {Short: "--", Detail: "measuring…"},
	} {
		m := Metric{Sample: func() (Reading, error) { return Reading{Short: "0%", Detail: "0%"}, err }}
		if got := m.Read(); got != want {
			t.Errorf("Read() = %v, want %v", got, want)
		}
	}
}

// With a refresh every second, a broken sensor would otherwise fill the log.
func TestReadLogsEachProblemOnce(t *testing.T) {
	var logged strings.Builder
	log.SetOutput(&logged)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(os.Stderr); log.SetFlags(log.LstdFlags) })

	var err error
	m := Metric{Name: "Fan", Sample: func() (Reading, error) { return Reading{}, err }}
	for _, err = range []error{nil, errors.New("a"), errors.New("a"), errors.New("b"), nil, nil, errors.New("b")} {
		m.Read()
	}
	want := "Error getting Fan: a\nError getting Fan: b\nFan is available again\nError getting Fan: b\n"
	if logged.String() != want {
		t.Errorf("logged:\n%swant:\n%s", logged.String(), want)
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
