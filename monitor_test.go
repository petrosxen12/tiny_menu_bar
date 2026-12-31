package main

import (
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"
)

// recordingView captures what the monitor puts on screen.
type recordingView struct {
	mu       sync.Mutex
	titles   []string
	cpu      []string
	memory   []string
	temps    []string
	selected []int
}

func (v *recordingView) SetTitle(s string) {
	v.mu.Lock()
	v.titles = append(v.titles, s)
	v.mu.Unlock()
}
func (v *recordingView) SetCPU(s string) { v.mu.Lock(); v.cpu = append(v.cpu, s); v.mu.Unlock() }
func (v *recordingView) SetMemory(s string) {
	v.mu.Lock()
	v.memory = append(v.memory, s)
	v.mu.Unlock()
}
func (v *recordingView) SetTemperature(s string) {
	v.mu.Lock()
	v.temps = append(v.temps, s)
	v.mu.Unlock()
}
func (v *recordingView) SelectInterval(i int) {
	v.mu.Lock()
	v.selected = append(v.selected, i)
	v.mu.Unlock()
}

const gib = 1 << 30

func steadyMemory() (memoryStats, error) {
	return memoryStats{used: 4 * gib, total: 16 * gib, percent: 25}, nil
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func last(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[len(s)-1]
}

func TestUpdateShowsReadings(t *testing.T) {
	v := &recordingView{}
	m := &monitor{
		sampleCPU:    func() (float64, error) { return 23.4, nil },
		sampleMemory: steadyMemory,
		cores:        8,
		view:         v,
	}
	m.update()

	if got, want := last(v.titles), "⚡23% 💾25%"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := last(v.cpu), "CPU: 23% (8 cores)"; got != want {
		t.Errorf("cpu = %q, want %q", got, want)
	}
	if got, want := last(v.memory), "Memory: 4.0 GB / 16.0 GB (25%)"; got != want {
		t.Errorf("memory = %q, want %q", got, want)
	}
	if len(v.temps) != 0 {
		t.Errorf("temperature = %q, want none without a sensor", v.temps)
	}
}

func TestUpdateShowsTemperature(t *testing.T) {
	v := &recordingView{}
	var err error
	m := &monitor{
		sampleCPU:         func() (float64, error) { return 23.4, nil },
		sampleMemory:      steadyMemory,
		sampleTemperature: func() (float64, error) { return 45.4, err },
		view:              v,
	}
	m.update()
	if got, want := last(v.titles), "⚡23% 💾25% 🌡️45°C"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := last(v.temps), "CPU temperature: 45°C"; got != want {
		t.Errorf("temperature = %q, want %q", got, want)
	}

	err = errors.New("boom")
	m.update()
	if got, want := last(v.titles), "⚡23% 💾25% 🌡️--"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := last(v.temps), "CPU temperature: unavailable"; got != want {
		t.Errorf("temperature = %q, want %q", got, want)
	}
}

// A failed read must not masquerade as a genuine 0%.
func TestUpdateMarksFailedReadingsUnavailable(t *testing.T) {
	v := &recordingView{}
	m := &monitor{
		sampleCPU:    func() (float64, error) { return 0, errors.New("boom") },
		sampleMemory: func() (memoryStats, error) { return memoryStats{}, errors.New("boom") },
		view:         v,
	}
	m.update()

	if got, want := last(v.titles), "⚡-- 💾--"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := last(v.cpu), "CPU: unavailable"; got != want {
		t.Errorf("cpu = %q, want %q", got, want)
	}
	if got, want := last(v.memory), "Memory: unavailable"; got != want {
		t.Errorf("memory = %q, want %q", got, want)
	}
}

// Every view call becomes D-Bus traffic that wakes the desktop shell.
func TestUpdateSkipsUnchangedText(t *testing.T) {
	v := &recordingView{}
	usage := 10.0
	m := &monitor{
		sampleCPU:    func() (float64, error) { return usage, nil },
		sampleMemory: steadyMemory,
		view:         v,
	}
	m.update()
	usage = 10.2 // still displays as 10%
	m.update()
	usage = 50
	m.update()

	if len(v.titles) != 2 || len(v.cpu) != 2 || len(v.memory) != 1 {
		t.Errorf("calls: titles=%q cpu=%q memory=%q; want 2, 2 and 1", v.titles, v.cpu, v.memory)
	}
}

type running struct {
	refresh  chan struct{}
	interval chan int
}

func startMonitor(t *testing.T, m *monitor) running {
	t.Helper()
	r := running{refresh: make(chan struct{}), interval: make(chan int)}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { m.run(stop, r.refresh, r.interval); close(done) }()
	t.Cleanup(func() {
		close(stop)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("run did not return after stop")
		}
	})
	return r
}

func send[T any](t *testing.T, ch chan<- T, v T) {
	t.Helper()
	select {
	case ch <- v:
	case <-time.After(2 * time.Second):
		t.Fatal("monitor loop is not accepting events")
	}
}

func TestRunRefreshesOnDemandAndSwitchesInterval(t *testing.T) {
	var mu sync.Mutex
	samples := 0
	count := func() int { mu.Lock(); defer mu.Unlock(); return samples }
	v := &recordingView{}
	m := &monitor{
		sampleCPU:    func() (float64, error) { mu.Lock(); samples++; mu.Unlock(); return 1, nil },
		sampleMemory: steadyMemory,
		view:         v,
		warmup:       time.Millisecond,
		intervals:    []time.Duration{2 * time.Millisecond, time.Hour},
		selected:     1,
	}
	r := startMonitor(t, m)

	eventually(t, "first reading after warmup", func() bool { return count() == 1 })
	send(t, r.refresh, struct{}{})
	eventually(t, "on-demand refresh", func() bool { return count() == 2 })

	send(t, r.interval, 0)
	eventually(t, "ticks at the short interval", func() bool { return count() > 10 })

	send(t, r.interval, 1)
	send(t, r.interval, 1) // accepted only once the first switch is fully applied
	settled := count()
	time.Sleep(30 * time.Millisecond)
	// The second switch takes one reading of its own, which may land after settled.
	if got := count(); got > settled+1 {
		t.Errorf("still ticking after switching to the hourly interval: %d -> %d", settled, got)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.selected) < 2 || v.selected[0] != 0 || v.selected[1] != 1 {
		t.Errorf("selected intervals = %v, want 0 then 1", v.selected)
	}
}

// Regression: each interval change used to strand a goroutine on a stopped ticker.
func TestRunDoesNotLeakGoroutinesOnIntervalChange(t *testing.T) {
	m := &monitor{
		sampleCPU:    func() (float64, error) { return 1, nil },
		sampleMemory: steadyMemory,
		view:         &recordingView{},
		warmup:       time.Millisecond,
		intervals:    []time.Duration{time.Hour, 2 * time.Hour},
	}
	r := startMonitor(t, m)
	send(t, r.interval, 1)
	before := runtime.NumGoroutine()
	for i := 0; i < 100; i++ {
		send(t, r.interval, i%2)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("goroutines grew from %d to %d over 100 interval changes", before, after)
	}
}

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

func TestFormatBytes(t *testing.T) {
	for in, want := range map[uint64]string{
		0:         "0 B",
		1023:      "1023 B",
		1024:      "1.0 KB",
		1536:      "1.5 KB",
		16 * gib:  "16.0 GB",
		1<<64 - 1: "16.0 EB",
	} {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}
