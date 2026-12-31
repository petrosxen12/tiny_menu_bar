package main

import (
	"log"
	"slices"
	"strings"
	"time"

	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
)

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
	metrics []metrics.Metric // available ones, in display order
	config  config
	save    func(config) error
	view    view
	warmup  time.Duration // delay before the first reading

	onBattery func() bool   // nil without a battery
	interval  time.Duration // currently used by the ticker

	title string            // currently displayed
	rows  map[string]string // currently displayed, by metric ID
}

// run updates the view periodically and on request until stop is closed.
// Functions received from changes edit the user's choices.
func (m *monitor) run(stop, refresh <-chan struct{}, changes <-chan func(*config)) {
	m.view.ShowChoices(m.config)
	m.interval = m.warmup
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	adjustTicker := func() {
		if interval := m.wantedInterval(); interval != m.interval {
			m.interval = interval
			ticker.Reset(interval)
		}
	}

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			m.update()
			adjustTicker()
		case <-refresh:
			m.update()
		case change := <-changes:
			previous := m.config
			change(&m.config)
			if m.config.equal(previous) {
				continue
			}
			m.view.ShowChoices(m.config)
			m.update()
			adjustTicker()
			if err := m.save(m.config); err != nil {
				log.Printf("Error saving settings: %v", err)
			}
		}
	}
}

// slowInterval is how often to refresh on battery, if the user wants that.
const slowInterval = 10 * time.Second

func (m *monitor) wantedInterval() time.Duration {
	if m.config.slowOnBattery && m.onBattery != nil && m.onBattery() {
		return max(m.config.interval, slowInterval)
	}
	return m.config.interval
}

const alertIcon = "⚠️"

// update samples only the selected metrics, to save power, and those that can
// warn the user. Warnings appear in the top bar even for unselected metrics.
func (m *monitor) update() {
	var bar [len(m.config.topBar)]string
	var alerts []string
	for i := range m.metrics {
		metric := &m.metrics[i]
		position := slices.Index(m.config.topBar[:], metric.ID)
		inMenu := slices.Contains(m.config.menu, metric.ID)
		if position >= 0 || inMenu || m.config.warnings && metric.Alerts {
			r := metric.Read()
			short, detail := metric.Icon+r.Short, metric.Name+": "+r.Detail
			if r.Alert && m.config.warnings {
				short, detail = alertIcon+short, alertIcon+" "+detail
				if position < 0 {
					alerts = append(alerts, short)
				}
			}
			if position >= 0 {
				bar[position] = short
			}
			if inMenu {
				m.setRow(metric.ID, detail)
			}
		}
		if !inMenu {
			m.hideRow(metric.ID)
		}
	}

	shown := slices.DeleteFunc(append(bar[:], alerts...), func(s string) bool { return s == "" })
	title := strings.Join(shown, " ")
	if title == "" {
		title = emptyTitle
	}
	if title != m.title {
		m.title = title
		m.view.SetTitle(title)
	}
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
