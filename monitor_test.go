package main

import (
	"errors"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// recordingView captures what the monitor puts on screen.
type recordingView struct {
	mu      sync.Mutex
	titles  []string
	rows    map[string][]string // texts by metric ID; "" when hidden
	choices []config
}

func (v *recordingView) SetTitle(s string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.titles = append(v.titles, s)
}

func (v *recordingView) SetRow(id, text string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.rows == nil {
		v.rows = make(map[string][]string)
	}
	v.rows[id] = append(v.rows[id], text)
}

func (v *recordingView) HideRow(id string) { v.SetRow(id, "") }

func (v *recordingView) ShowChoices(c config) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.choices = append(v.choices, c)
}

const gib = 1 << 30

// fakeMetric has the value *value and counts its samples.
func fakeMetric(id string, value *string, samples *atomic.Int64) metric {
	return metric{id, id, id + "=", func() (reading, error) {
		samples.Add(1)
		return reading{*value, "detailed " + *value}, nil
	}}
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

func TestUpdateSamplesAndShowsOnlySelectedMetrics(t *testing.T) {
	value := "1"
	var both, bar, menu, neither atomic.Int64
	v := &recordingView{}
	m := &monitor{
		metrics: []metric{
			fakeMetric("both", &value, &both), fakeMetric("bar", &value, &bar),
			fakeMetric("menu", &value, &menu), fakeMetric("neither", &value, &neither),
		},
		config: config{topBar: [3]string{"bar", "", "both"}, menu: []string{"menu", "both"}},
		view:   v,
	}
	m.update()

	if got, want := last(v.titles), "bar=1 both=1"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	want := map[string][]string{"both": {"both: detailed 1"}, "menu": {"menu: detailed 1"}}
	if !reflect.DeepEqual(v.rows, want) {
		t.Errorf("rows = %q, want %q", v.rows, want)
	}
	if both.Load() != 1 || bar.Load() != 1 || menu.Load() != 1 || neither.Load() != 0 {
		t.Errorf("samples = %d, %d, %d, %d; want 1, 1, 1, 0", both.Load(), bar.Load(), menu.Load(), neither.Load())
	}

	// Setting the text of a hidden row would show it again.
	m.config.menu = nil
	m.update()
	value = "2"
	m.update()
	if got := v.rows["menu"]; len(got) != 2 || got[1] != "" {
		t.Errorf("deselected row = %q, want hidden once and then left alone", got)
	}
}

// An empty label would leave nothing to click.
func TestUpdateKeepsAnEmptyTopBarClickable(t *testing.T) {
	v := &recordingView{}
	m := &monitor{config: config{topBar: [3]string{"missing", "", ""}}, view: v}
	m.update()
	if got := last(v.titles); got != emptyTitle {
		t.Errorf("title = %q, want %q", got, emptyTitle)
	}
}

// A failed read must not masquerade as a genuine 0%.
func TestUpdateMarksMissingReadings(t *testing.T) {
	for err, want := range map[error]string{
		errors.New("boom"): "CPU: unavailable",
		errMeasuring:       "CPU: measuring…",
	} {
		v := &recordingView{}
		m := &monitor{
			metrics: []metric{{cpuID, "CPU", "⚡", func() (reading, error) { return reading{"0%", "0%"}, err }}},
			config:  defaultConfig(),
			view:    v,
		}
		m.update()
		if got := last(v.titles); got != "⚡--" {
			t.Errorf("title = %q, want %q", got, "⚡--")
		}
		if got := last(v.rows[cpuID]); got != want {
			t.Errorf("row = %q, want %q", got, want)
		}
	}
}

// Every view call becomes D-Bus traffic that wakes the desktop shell.
func TestUpdateSkipsUnchangedText(t *testing.T) {
	v := &recordingView{}
	value := "1"
	var samples atomic.Int64
	m := &monitor{
		metrics: []metric{fakeMetric(cpuID, &value, &samples)},
		config:  defaultConfig(),
		view:    v,
	}
	m.update()
	m.update()
	value = "2"
	m.update()
	if len(v.titles) != 2 || len(v.rows[cpuID]) != 2 {
		t.Errorf("calls: titles=%q rows=%q; want 2 each", v.titles, v.rows)
	}
}

type running struct {
	refresh chan struct{}
	changes chan func(*config)
}

func startMonitor(t *testing.T, m *monitor) running {
	t.Helper()
	r := running{refresh: make(chan struct{}), changes: make(chan func(*config))}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { m.run(stop, r.refresh, r.changes); close(done) }()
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

func setInterval(d time.Duration) func(*config) {
	return func(c *config) { c.interval = d }
}

func noChange(*config) {}

func TestRunRefreshesOnDemandAndSwitchesInterval(t *testing.T) {
	var samples atomic.Int64
	value := "1"
	c := defaultConfig()
	c.interval = time.Hour
	m := &monitor{
		metrics: []metric{fakeMetric(cpuID, &value, &samples)},
		config:  c,
		save:    func(config) error { return nil },
		view:    &recordingView{},
		warmup:  time.Millisecond,
	}
	r := startMonitor(t, m)

	eventually(t, "first reading after warmup", func() bool { return samples.Load() == 1 })
	send(t, r.refresh, struct{}{})
	eventually(t, "on-demand refresh", func() bool { return samples.Load() == 2 })

	send(t, r.changes, setInterval(2*time.Millisecond))
	eventually(t, "ticks at the short interval", func() bool { return samples.Load() > 10 })

	send(t, r.changes, setInterval(time.Hour))
	send(t, r.changes, noChange) // accepted only once the switch is fully applied
	settled := samples.Load()
	time.Sleep(30 * time.Millisecond)
	if got := samples.Load(); got > settled {
		t.Errorf("still ticking after switching to the hourly interval: %d -> %d", settled, got)
	}
}

func TestRunAppliesAndSavesChanges(t *testing.T) {
	value := "1"
	var samples atomic.Int64
	var saved []config
	v := &recordingView{}
	m := &monitor{
		metrics: []metric{fakeMetric(cpuID, &value, &samples), fakeMetric(fanID, &value, &samples)},
		config:  defaultConfig(),
		save:    func(c config) error { saved = append(saved, c); return errors.New("disk full") },
		view:    v,
		warmup:  time.Hour,
	}
	r := startMonitor(t, m)
	send(t, r.changes, func(c *config) { c.setTopBar(0, fanID) })
	send(t, r.changes, func(c *config) { c.toggleMenu(fanID) }) // still works after a failed save
	send(t, r.changes, noChange)
	send(t, r.changes, noChange) // the previous one is fully applied

	if len(saved) != 2 || saved[1].topBar[0] != fanID || !slices.Contains(saved[1].menu, fanID) {
		t.Errorf("saved = %v, want one entry per actual change", saved)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if got := last(v.titles); got != "fan=1" {
		t.Errorf("title = %q, want the change to show at once", got)
	}
	if got := last(v.rows[fanID]); got != "fan: detailed 1" {
		t.Errorf("row = %q", got)
	}
	// Initially, per change, and to restore the check mark GTK toggled by itself.
	if len(v.choices) < 4 {
		t.Errorf("choices shown %d times, want at least 4", len(v.choices))
	}
}

// Regression: each interval change used to strand a goroutine on a stopped ticker.
func TestRunDoesNotLeakGoroutinesOnIntervalChange(t *testing.T) {
	m := &monitor{
		config: defaultConfig(),
		save:   func(config) error { return nil },
		view:   &recordingView{},
		warmup: time.Millisecond,
	}
	r := startMonitor(t, m)
	send(t, r.changes, setInterval(time.Hour))
	before := runtime.NumGoroutine()
	for i := 0; i < 100; i++ {
		send(t, r.changes, setInterval(time.Duration(1+i%2)*time.Hour))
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
