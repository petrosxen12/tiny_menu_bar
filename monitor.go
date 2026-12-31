package main

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

const (
	// minRateWindow is the shortest span over which a rate is meaningful: the
	// kernel accounts CPU time in ticks of up to 10ms.
	minRateWindow = 100 * time.Millisecond
	// maxRateWindow is the longest span that still describes "now". A metric that
	// was not selected for a while has to start measuring afresh.
	maxRateWindow = 30 * time.Second
)

// usageStats describes how much of some space, in bytes, is in use.
type usageStats struct {
	used, total uint64
	percent     float64
}

func readMemory() (usageStats, error) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return usageStats{}, err
	}
	return usageStats{used: v.Used, total: v.Total, percent: v.UsedPercent}, nil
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

// view is where readings and choices are displayed.
type view interface {
	SetTitle(string)
	SetRow(id, text string) // also shows the row if it was hidden
	HideRow(id string)
	ShowChoices(config)
}

// emptyTitle keeps the menu reachable when no metric is in the top bar.
const emptyTitle = "📊"

// monitor owns all sampling state; only the goroutine in run touches it.
type monitor struct {
	metrics []metric // available ones, in display order
	config  config
	save    func(config) error
	view    view
	warmup  time.Duration // delay before the first reading

	title string            // currently displayed
	rows  map[string]string // currently displayed, by metric ID
}

// run updates the view periodically and on request until stop is closed.
// Functions received from changes edit the user's choices.
func (m *monitor) run(stop, refresh <-chan struct{}, changes <-chan func(*config)) {
	m.view.ShowChoices(m.config)
	ticker := time.NewTicker(m.warmup)
	defer ticker.Stop()
	warmingUp := true

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if warmingUp {
				warmingUp = false
				ticker.Reset(m.config.interval)
			}
			m.update()
		case <-refresh:
			m.update()
		case change := <-changes:
			previous := m.config
			change(&m.config)
			// Even if nothing changed: GTK toggles a clicked check mark by itself.
			m.view.ShowChoices(m.config)
			if m.config.equal(previous) {
				continue
			}
			if m.config.interval != previous.interval {
				warmingUp = false
				ticker.Reset(m.config.interval)
			}
			m.update()
			if err := m.save(m.config); err != nil {
				log.Printf("Error saving settings: %v", err)
			}
		}
	}
}

// update samples only the selected metrics, to save power.
func (m *monitor) update() {
	var bar [len(m.config.topBar)]string
	for _, metric := range m.metrics {
		position := slices.Index(m.config.topBar[:], metric.id)
		inMenu := slices.Contains(m.config.menu, metric.id)
		if position >= 0 || inMenu {
			r := metric.read()
			if position >= 0 {
				bar[position] = metric.icon + r.short
			}
			if inMenu {
				m.setRow(metric.id, metric.name+": "+r.detail)
			}
		}
		if !inMenu {
			m.hideRow(metric.id)
		}
	}

	title := strings.Join(slices.DeleteFunc(bar[:], func(s string) bool { return s == "" }), " ")
	if title == "" {
		title = emptyTitle
	}
	if title != m.title {
		m.title = title
		m.view.SetTitle(title)
	}
}

func (m metric) read() reading {
	r, err := m.sample()
	if errors.Is(err, errMeasuring) {
		return reading{"--", "measuring…"}
	}
	if err != nil {
		log.Printf("Error getting %s: %v", m.name, err)
		return reading{"--", "unavailable"}
	}
	return r
}

// setRow avoids redundant view calls: each one costs D-Bus traffic and a redraw
// in the desktop shell.
func (m *monitor) setRow(id, text string) {
	if m.rows[id] == text {
		return
	}
	if m.rows == nil {
		m.rows = make(map[string]string)
	}
	m.rows[id] = text
	m.view.SetRow(id, text)
}

func (m *monitor) hideRow(id string) {
	if _, shown := m.rows[id]; shown {
		delete(m.rows, id)
		m.view.HideRow(id)
	}
}

func formatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
