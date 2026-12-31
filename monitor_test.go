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

	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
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
func fakeMetric(id string, value *string, samples *atomic.Int64) metrics.Metric {
	return metrics.Metric{ID: id, Name: id, Icon: id + "=", Sample: func() (metrics.Reading, error) {
		samples.Add(1)
		return metrics.Reading{Short: *value, Detail: "detailed " + *value}, nil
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
		metrics: []metrics.Metric{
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

// Every view call becomes D-Bus traffic that wakes the desktop shell.
func TestUpdateSkipsUnchangedText(t *testing.T) {
	v := &recordingView{}
	value := "1"
	var samples atomic.Int64
	m := &monitor{
		metrics: []metrics.Metric{fakeMetric(metrics.CPU, &value, &samples)},
		config:  defaultConfig(),
		view:    v,
	}
	m.update()
	m.update()
	value = "2"
	m.update()
	if len(v.titles) != 2 || len(v.rows[metrics.CPU]) != 2 {
		t.Errorf("calls: titles=%q rows=%q; want 2 each", v.titles, v.rows)
	}
}

func TestWarnings(t *testing.T) {
	alert := true
	alerting := func(id string) metrics.Metric {
		return metrics.Metric{ID: id, Name: id, Icon: id + "=", Alerts: true, Sample: func() (metrics.Reading, error) {
			return metrics.Reading{Short: "1", Detail: "detailed 1", Alert: alert}, nil
		}}
	}
	v := &recordingView{}
	m := &monitor{
		metrics: []metrics.Metric{alerting("bar"), alerting("menu"), alerting("neither")},
		config:  config{topBar: [3]string{"bar", "", ""}, menu: []string{"menu"}, warnings: true},
		view:    v,
	}
	check := func(title, row string) {
		t.Helper()
		m.update()
		if got := last(v.titles); got != title {
			t.Errorf("title = %q, want %q", got, title)
		}
		if got := last(v.rows["menu"]); got != row {
			t.Errorf("row = %q, want %q", got, row)
		}
	}
	check("⚠️bar=1 ⚠️menu=1 ⚠️neither=1", "⚠️ menu: detailed 1")
	alert = false
	check("bar=1", "menu: detailed 1")
	alert = true
	m.config.warnings = false
	check("bar=1", "menu: detailed 1")
}

func TestSlowsDownOnBattery(t *testing.T) {
	var onBattery bool
	for _, tt := range []struct {
		interval, want time.Duration
		option, on     bool
	}{
		{time.Second, 10 * time.Second, true, true},
		{time.Second, time.Second, true, false},
		{time.Second, time.Second, false, true},
		{time.Hour, time.Hour, true, true}, // never faster
	} {
		onBattery = tt.on
		m := &monitor{
			config:    config{interval: tt.interval, slowOnBattery: tt.option},
			onBattery: func() bool { return onBattery },
		}
		if got := m.wantedInterval(); got != tt.want {
			t.Errorf("%+v: interval = %v", tt, got)
		}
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
		metrics: []metrics.Metric{fakeMetric(metrics.CPU, &value, &samples)},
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
		metrics: []metrics.Metric{fakeMetric(metrics.CPU, &value, &samples), fakeMetric(metrics.Fan, &value, &samples)},
		config:  defaultConfig(),
		save:    func(c config) error { saved = append(saved, c); return errors.New("disk full") },
		view:    v,
		warmup:  time.Hour,
	}
	r := startMonitor(t, m)
	send(t, r.changes, func(c *config) { c.setTopBar(0, metrics.Fan) })
	send(t, r.changes, func(c *config) { c.toggleMenu(metrics.Fan) }) // still works after a failed save
	send(t, r.changes, noChange)
	send(t, r.changes, noChange) // the previous one is fully applied

	if len(saved) != 2 || saved[1].topBar[0] != metrics.Fan || !slices.Contains(saved[1].menu, metrics.Fan) {
		t.Errorf("saved = %v, want one entry per actual change", saved)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if got := last(v.titles); got != "fan=1" {
		t.Errorf("title = %q, want the change to show at once", got)
	}
	if got := last(v.rows[metrics.Fan]); got != "fan: detailed 1" {
		t.Errorf("row = %q", got)
	}
	if len(v.choices) != 3 {
		t.Errorf("choices shown %d times, want 3: initially and per change", len(v.choices))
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
