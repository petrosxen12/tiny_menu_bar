package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/getlantern/systray"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
)

type SystemMonitor struct {
	refreshMenuItem   *systray.MenuItem
	quitMenuItem      *systray.MenuItem
	intervalMenuItems []*systray.MenuItem
	refreshInterval   time.Duration
	ticker            *time.Ticker
}

func NewSystemMonitor() *SystemMonitor {
	return &SystemMonitor{
		refreshInterval: 3 * time.Second, // Default 3 seconds
	}
}

func (sm *SystemMonitor) getCPUUsage() (float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	percentages, err := cpu.PercentWithContext(ctx, time.Second, false)
	if err != nil {
		return 0, err
	}
	if len(percentages) == 0 {
		return 0, fmt.Errorf("no CPU data available")
	}
	return percentages[0], nil
}

func (sm *SystemMonitor) getMemoryUsage() (float64, uint64, uint64, error) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return 0, 0, 0, err
	}
	return v.UsedPercent, v.Used, v.Total, nil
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

func (sm *SystemMonitor) updateSystemTray() {
	cpuUsage, err := sm.getCPUUsage()
	if err != nil {
		log.Printf("Error getting CPU usage: %v", err)
		cpuUsage = 0
	}

	memPercent, memUsed, memTotal, err := sm.getMemoryUsage()
	if err != nil {
		log.Printf("Error getting memory usage: %v", err)
		memPercent = 0
	}

	// Update the system tray title
	title := fmt.Sprintf("⚡%.0f%% 💾%.0f%%", cpuUsage, memPercent)
	systray.SetTitle(title)

	// Create detailed tooltip
	tooltip := fmt.Sprintf("System Monitor\n"+
		"CPU Usage: %.1f%%\n"+
		"Memory: %s / %s (%.1f%%)\n"+
		"CPU Cores: %d",
		cpuUsage,
		formatBytes(memUsed),
		formatBytes(memTotal),
		memPercent,
		runtime.NumCPU())

	systray.SetTooltip(tooltip)
}

func (sm *SystemMonitor) onReady() {
	// Set initial title and tooltip
	systray.SetTitle("Starting...")
	systray.SetTooltip("System Monitor - Starting up...")

	// You can embed an icon here if you want
	// systray.SetIcon(icon.Data)

	// Add menu items
	sm.refreshMenuItem = systray.AddMenuItem("Refresh Now", "Refresh system stats")

	// Add refresh interval submenu
	systray.AddSeparator()
	intervalMenu := systray.AddMenuItem("Refresh Interval", "Set refresh interval")
	sm.intervalMenuItems = make([]*systray.MenuItem, 4)
	sm.intervalMenuItems[0] = intervalMenu.AddSubMenuItem("1 second", "Update every 1 second")
	sm.intervalMenuItems[1] = intervalMenu.AddSubMenuItem("3 seconds", "Update every 3 seconds")
	sm.intervalMenuItems[2] = intervalMenu.AddSubMenuItem("5 seconds", "Update every 5 seconds")
	sm.intervalMenuItems[3] = intervalMenu.AddSubMenuItem("10 seconds", "Update every 10 seconds")

	// Check the default (3 seconds)
	sm.intervalMenuItems[1].Check()

	systray.AddSeparator()
	sm.quitMenuItem = systray.AddMenuItem("Quit", "Quit System Monitor")

	// Initial update
	sm.updateSystemTray()

	// Handle menu clicks
	go func() {
		intervals := []time.Duration{
			1 * time.Second,
			3 * time.Second,
			5 * time.Second,
			10 * time.Second,
		}

		for {
			select {
			case <-sm.refreshMenuItem.ClickedCh:
				sm.updateSystemTray()
			case <-sm.intervalMenuItems[0].ClickedCh:
				sm.setRefreshInterval(intervals[0], 0)
			case <-sm.intervalMenuItems[1].ClickedCh:
				sm.setRefreshInterval(intervals[1], 1)
			case <-sm.intervalMenuItems[2].ClickedCh:
				sm.setRefreshInterval(intervals[2], 2)
			case <-sm.intervalMenuItems[3].ClickedCh:
				sm.setRefreshInterval(intervals[3], 3)
			case <-sm.quitMenuItem.ClickedCh:
				if sm.ticker != nil {
					sm.ticker.Stop()
				}
				systray.Quit()
				return
			}
		}
	}()

	// Set up periodic updates with configurable interval
	sm.startTicker()
}

func (sm *SystemMonitor) setRefreshInterval(interval time.Duration, selectedIndex int) {
	sm.refreshInterval = interval

	// Update menu checkmarks
	for i, item := range sm.intervalMenuItems {
		if i == selectedIndex {
			item.Check()
		} else {
			item.Uncheck()
		}
	}

	// Restart ticker with new interval
	if sm.ticker != nil {
		sm.ticker.Stop()
	}
	sm.startTicker()

	log.Printf("Refresh interval changed to %v", interval)
}

func (sm *SystemMonitor) startTicker() {
	sm.ticker = time.NewTicker(sm.refreshInterval)
	go func() {
		for range sm.ticker.C {
			sm.updateSystemTray()
		}
	}()
}

func (sm *SystemMonitor) onExit() {
	if sm.ticker != nil {
		sm.ticker.Stop()
	}
	log.Println("System Monitor exiting...")
}

func (sm *SystemMonitor) Run() {
	// Handle graceful shutdown
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-c
		log.Println("Received shutdown signal, exiting...")
		systray.Quit()
	}()

	// Run the system tray
	systray.Run(sm.onReady, sm.onExit)
}

func main() {
	log.Println("Starting System Monitor...")
	monitor := NewSystemMonitor()
	monitor.Run()
}
