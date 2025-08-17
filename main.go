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
	refreshMenuItem *systray.MenuItem
	quitMenuItem    *systray.MenuItem
}

func NewSystemMonitor() *SystemMonitor {
	return &SystemMonitor{}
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
	systray.AddSeparator()
	sm.quitMenuItem = systray.AddMenuItem("Quit", "Quit System Monitor")

	// Initial update
	sm.updateSystemTray()

	// Handle menu clicks
	go func() {
		for {
			select {
			case <-sm.refreshMenuItem.ClickedCh:
				sm.updateSystemTray()
			case <-sm.quitMenuItem.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()

	// Set up periodic updates every 3 seconds
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				sm.updateSystemTray()
			}
		}
	}()
}

func (sm *SystemMonitor) onExit() {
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
