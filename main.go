package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/getlantern/systray"
)

const (
	warmup          = 500 * time.Millisecond
	defaultInterval = 3 * time.Second
)

var refreshIntervals = []time.Duration{
	1 * time.Second,
	3 * time.Second,
	5 * time.Second,
	10 * time.Second,
}

var topBarLabels = [3]string{"Top Bar: Left", "Top Bar: Middle", "Top Bar: Right"}

// trayView shows readings in the system tray. Details are menu entries because
// systray does not support tooltips on Linux.
type trayView struct {
	rows      map[string]*systray.MenuItem // by metric ID
	intervals map[time.Duration]*systray.MenuItem
	topBar    [3]map[string]*systray.MenuItem // by metric ID, "" for none
	menu      map[string]*systray.MenuItem    // by metric ID
}

func (v *trayView) SetTitle(s string) { setTitle(s) }

// SetRow relies on systray showing an item whenever its title is set.
func (v *trayView) SetRow(id, text string) { v.rows[id].SetTitle(text) }
func (v *trayView) HideRow(id string)      { v.rows[id].Hide() }

func (v *trayView) ShowChoices(c config) {
	for d, item := range v.intervals {
		setChecked(item, d == c.interval)
	}
	for position, items := range v.topBar {
		selected := c.topBar[position]
		if _, available := items[selected]; !available {
			selected = ""
		}
		for id, item := range items {
			setChecked(item, id == selected)
		}
	}
	for id, item := range v.menu {
		setChecked(item, slices.Contains(c.menu, id))
	}
}

func setChecked(item *systray.MenuItem, checked bool) {
	if checked {
		item.Check()
	} else {
		item.Uncheck()
	}
}

func onReady(stop <-chan struct{}) {
	setTitle("Starting...")

	path, err := configPath()
	if err != nil {
		log.Printf("Settings will not be saved: %v", err)
	}
	c := defaultConfig()
	if path != "" {
		if c, err = loadConfig(path); err != nil {
			log.Printf("Using default settings: %v", err)
		}
	}

	metrics := availableMetrics()
	changes := make(chan func(*config))
	v, refresh := buildMenu(metrics, changes)

	m := &monitor{
		metrics: metrics,
		config:  c,
		save: func(c config) error {
			if path == "" {
				return nil
			}
			return saveConfig(path, c)
		},
		view:   v,
		warmup: warmup,
	}
	m.run(stop, refresh, changes)
}

// buildMenu creates the menu. Clicks on settings are sent to changes, and clicks
// on "Refresh Now" to the returned channel.
func buildMenu(metrics []metric, changes chan<- func(*config)) (*trayView, <-chan struct{}) {
	v := &trayView{
		rows:      make(map[string]*systray.MenuItem),
		intervals: make(map[time.Duration]*systray.MenuItem),
		menu:      make(map[string]*systray.MenuItem),
	}

	// Entries cannot be inserted later, so every metric gets a hidden row now.
	// Rows are not disabled, though clicking them does nothing: GNOME's keyboard
	// navigation gets stuck on a menu that starts with disabled entries.
	for _, metric := range metrics {
		row := systray.AddMenuItem(metric.name+": --", "")
		row.Hide()
		v.rows[metric.id] = row
	}

	systray.AddSeparator()
	refresh := systray.AddMenuItem("Refresh Now", "")

	// On Linux only items created as checkboxes can show a check mark.
	addChoice := func(parent *systray.MenuItem, label string, change func(*config)) *systray.MenuItem {
		item := parent.AddSubMenuItemCheckbox(label, "", false)
		go func() {
			for range item.ClickedCh {
				changes <- change
			}
		}()
		return item
	}

	intervalMenu := systray.AddMenuItem("Refresh Interval", "")
	for _, d := range refreshIntervals {
		v.intervals[d] = addChoice(intervalMenu, intervalLabel(d), func(c *config) { c.interval = d })
	}
	for position, label := range topBarLabels {
		positionMenu := systray.AddMenuItem(label, "")
		items := make(map[string]*systray.MenuItem)
		for _, metric := range metrics {
			items[metric.id] = addChoice(positionMenu, metric.icon+" "+metric.name,
				func(c *config) { c.setTopBar(position, metric.id) })
		}
		items[""] = addChoice(positionMenu, "None", func(c *config) { c.setTopBar(position, "") })
		v.topBar[position] = items
	}
	metricsMenu := systray.AddMenuItem("Menu Metrics", "")
	for _, metric := range metrics {
		v.menu[metric.id] = addChoice(metricsMenu, metric.name, func(c *config) { c.toggleMenu(metric.id) })
	}

	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "")
	go func() {
		<-quit.ClickedCh
		systray.Quit()
	}()
	return v, refresh.ClickedCh
}

func intervalLabel(d time.Duration) string {
	if d == time.Second {
		return "1 second"
	}
	return fmt.Sprintf("%d seconds", int(d.Seconds()))
}

func main() {
	log.Println("Starting System Monitor...")

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		log.Println("Received shutdown signal, exiting...")
		systray.Quit()
	}()

	stop := make(chan struct{})
	systray.Run(
		func() { onReady(stop) },
		func() {
			close(stop)
			log.Println("System Monitor exiting...")
		},
	)
}
