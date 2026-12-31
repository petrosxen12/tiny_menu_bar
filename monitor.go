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
		position := slices.Index(m.config.topBar[:], metric.ID)
		inMenu := slices.Contains(m.config.menu, metric.ID)
		if position >= 0 || inMenu {
			r := metric.Read()
			if position >= 0 {
				bar[position] = metric.Icon + r.Short
			}
			if inMenu {
				m.setRow(metric.ID, metric.Name+": "+r.Detail)
			}
		}
		if !inMenu {
			m.hideRow(metric.ID)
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
