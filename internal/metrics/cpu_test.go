package metrics

import (
	"errors"
	"testing"
	"time"
)

// Two reads milliseconds apart cover too few clock ticks to mean anything,
// so a refresh right after a tick reuses the previous reading.
func TestCPUSamplerReusesReadingInsideMinimumWindow(t *testing.T) {
	now := time.Unix(1000, 0)
	readings := []float64{20, 100, 40}
	s := &cpuSampler{
		now:  func() time.Time { return now },
		read: func() (float64, error) { r := readings[0]; readings = readings[1:]; return r, nil },
	}
	check := func(want float64) {
		t.Helper()
		if got, err := s.sample(); err != nil || got != want {
			t.Errorf("sample() = %v, %v; want %v, nil", got, err, want)
		}
	}
	check(20)
	now = now.Add(5 * time.Millisecond)
	check(20)
	now = now.Add(time.Second)
	check(100)
}

// After CPU was deselected for a while, its usage since then says nothing about now.
func TestCPUSamplerStartsAfreshAfterAPause(t *testing.T) {
	now := time.Unix(1000, 0)
	s := &cpuSampler{
		now:  func() time.Time { return now },
		read: func() (float64, error) { return 20, nil },
	}
	s.sample()
	now = now.Add(time.Hour)
	for range 2 { // also when repeated immediately
		if _, err := s.sample(); !errors.Is(err, errMeasuring) {
			t.Errorf("err = %v, want errMeasuring", err)
		}
	}
	now = now.Add(time.Second)
	if got, err := s.sample(); err != nil || got != 20 {
		t.Errorf("sample() = %v, %v; want 20, nil", got, err)
	}
}

func TestCPUSamplerRetriesAfterError(t *testing.T) {
	fail := true
	s := &cpuSampler{
		now: func() time.Time { return time.Unix(1000, 0) },
		read: func() (float64, error) {
			if fail {
				return 0, errors.New("boom")
			}
			return 30, nil
		},
	}
	if _, err := s.sample(); err == nil {
		t.Fatal("expected the read error to surface")
	}
	fail = false
	if got, err := s.sample(); err != nil || got != 30 {
		t.Errorf("sample() = %v, %v; want 30, nil", got, err)
	}
}
