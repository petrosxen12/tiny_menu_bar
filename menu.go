package main

import (
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
	"github.com/petrosxen12/tiny_menu_bar/internal/tray"
)

var topBarLabels = [3]string{"Top Bar: Left", "Top Bar: Middle", "Top Bar: Right"}

// appMenu is the menu. Clicks are sent to its channels.
type appMenu struct {
	items   []*tray.Item
	refresh chan struct{}
	changes chan func(*config)

	rows      map[string]*tray.Item // by metric ID
	intervals map[time.Duration]*tray.Item
	topBar    [3]map[string]*tray.Item // by metric ID, "" for none
	inMenu    map[string]*tray.Item    // by metric ID
}

func newAppMenu(available []metrics.Metric, quit func()) *appMenu {
	m := &appMenu{
		refresh:   make(chan struct{}),
		changes:   make(chan func(*config)),
		rows:      make(map[string]*tray.Item),
		intervals: make(map[time.Duration]*tray.Item),
		inMenu:    make(map[string]*tray.Item),
	}
	choice := func(kind tray.Kind, label string, change func(*config)) *tray.Item {
		return &tray.Item{Kind: kind, Label: label, OnClick: func() { m.changes <- change }}
	}

	// Rows are not disabled, though clicking them does nothing: GNOME's keyboard
	// navigation gets stuck on a menu that starts with disabled entries.
	for _, metric := range available {
		m.rows[metric.ID] = &tray.Item{Label: metric.Name + ": --", Hidden: true}
		m.items = append(m.items, m.rows[metric.ID])
	}
	m.items = append(m.items,
		&tray.Item{Kind: tray.Separator},
		&tray.Item{Label: "Refresh Now", OnClick: func() { m.refresh <- struct{}{} }},
	)

	intervals := &tray.Item{Label: "Refresh Interval"}
	for _, d := range refreshIntervals {
		m.intervals[d] = choice(tray.Radio, intervalLabel(d), func(c *config) { c.interval = d })
		intervals.Children = append(intervals.Children, m.intervals[d])
	}
	m.items = append(m.items, intervals)

	for position, label := range topBarLabels {
		m.topBar[position] = make(map[string]*tray.Item)
		submenu := &tray.Item{Label: label}
		add := func(id, label string) {
			item := choice(tray.Radio, label, func(c *config) { c.setTopBar(position, id) })
			m.topBar[position][id] = item
			submenu.Children = append(submenu.Children, item)
		}
		for _, metric := range available {
			add(metric.ID, metric.Icon+" "+metric.Name)
		}
		add("", "None")
		m.items = append(m.items, submenu)
	}

	inMenu := &tray.Item{Label: "Menu Metrics"}
	for _, metric := range available {
		m.inMenu[metric.ID] = choice(tray.Check, metric.Name, func(c *config) { c.toggleMenu(metric.ID) })
		inMenu.Children = append(inMenu.Children, m.inMenu[metric.ID])
	}
	m.items = append(m.items, inMenu,
		&tray.Item{Kind: tray.Separator},
		&tray.Item{Label: "Quit", OnClick: quit},
	)
	return m
}

// showChoices marks the user's current choices.
func (m *appMenu) showChoices(c config) {
	for d, item := range m.intervals {
		item.SetChecked(d == c.interval)
	}
	for position, items := range m.topBar {
		selected := c.topBar[position]
		if _, available := items[selected]; !available {
			selected = ""
		}
		for id, item := range items {
			item.SetChecked(id == selected)
		}
	}
	for id, item := range m.inMenu {
		item.SetChecked(slices.Contains(c.menu, id))
	}
}

func intervalLabel(d time.Duration) string {
	if d == time.Second {
		return "1 second"
	}
	return fmt.Sprintf("%d seconds", int(d.Seconds()))
}

// trayView displays the monitor's readings in the tray.
type trayView struct {
	tray *tray.Tray
	menu *appMenu
}

func (v trayView) SetTitle(s string) {
	if err := v.tray.SetLabel(s); err != nil {
		log.Printf("Error updating the top bar: %v", err)
	}
}

func (v trayView) SetRow(id, text string) {
	v.menu.rows[id].SetLabel(text)
	v.menu.rows[id].SetHidden(false)
}

func (v trayView) HideRow(id string)    { v.menu.rows[id].SetHidden(true) }
func (v trayView) ShowChoices(c config) { v.menu.showChoices(c) }
