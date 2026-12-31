package metrics

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
)

func newCPU() (Metric, error) {
	cores := runtime.NumCPU()
	sampler := newCPUSampler()
	return Metric{ID: CPU, Name: "CPU", Icon: "⚡", Sample: func() (Reading, error) {
		percent, err := sampler.sample()
		short := fmt.Sprintf("%.0f%%", percent)
		return Reading{Short: short, Detail: fmt.Sprintf("%s (%d cores)", short, cores)}, err
	}}, nil
}

// cpuSampler reports CPU usage since the previous sample, without blocking.
type cpuSampler struct {
	now    func() time.Time
	read   func() (float64, error)
	last   float64
	err    error // that came with last
	lastAt time.Time
}

func newCPUSampler() *cpuSampler {
	return &cpuSampler{now: time.Now, read: cpuSinceLastRead, err: errMeasuring, lastAt: time.Now()}
}

// cpuSinceLastRead returns usage since the previous call; gopsutil takes the
// first reference point when the process starts.
func cpuSinceLastRead() (float64, error) {
	percentages, err := cpu.Percent(0, false)
	if err != nil {
		return 0, err
	}
	if len(percentages) == 0 {
		return 0, errors.New("no CPU data available")
	}
	return percentages[0], nil
}

func (s *cpuSampler) sample() (float64, error) {
	now := s.now()
	if !s.lastAt.IsZero() && now.Sub(s.lastAt) < minRateWindow {
		return s.last, s.err
	}
	stale := !s.lastAt.IsZero() && now.Sub(s.lastAt) > maxRateWindow
	usage, err := s.read()
	if err != nil {
		return 0, err
	}
	s.last, s.err, s.lastAt = usage, nil, now
	if stale {
		s.last, s.err = 0, errMeasuring
	}
	return s.last, s.err
}
