package main

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

// minCPUWindow is the shortest span over which a CPU percentage is meaningful:
// the kernel accounts CPU time in ticks of up to 10ms.
const minCPUWindow = 100 * time.Millisecond

type memoryStats struct {
	used, total uint64
	percent     float64
}

func readMemory() (memoryStats, error) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return memoryStats{}, err
	}
	return memoryStats{used: v.Used, total: v.Total, percent: v.UsedPercent}, nil
}

// cpuSampler reports CPU usage since the previous sample, without blocking.
type cpuSampler struct {
	now    func() time.Time
	read   func() (float64, error)
	last   float64
	lastAt time.Time
}

func newCPUSampler() *cpuSampler {
	return &cpuSampler{now: time.Now, read: cpuSinceLastRead}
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
	if !s.lastAt.IsZero() && now.Sub(s.lastAt) < minCPUWindow {
		return s.last, nil
	}
	usage, err := s.read()
	if err != nil {
		return 0, err
	}
	s.last, s.lastAt = usage, now
	return usage, nil
}

// view is where readings are displayed.
type view interface {
	SetTitle(string)
	SetCPU(string)
	SetMemory(string)
	SetTemperature(string)
	SelectInterval(index int)
}

// monitor owns all sampling state; only the goroutine in run touches it.
type monitor struct {
	sampleCPU    func() (float64, error)
	sampleMemory func() (memoryStats, error)
	cores        int
	view         view

	sampleTemperature func() (float64, error) // nil without a CPU sensor

	warmup    time.Duration // delay before the first reading
	intervals []time.Duration
	selected  int // index into intervals

	title, cpuText, memoryText, temperatureText string // currently displayed
}

// run updates the view periodically and on request until stop is closed.
func (m *monitor) run(stop, refresh <-chan struct{}, interval <-chan int) {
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
				ticker.Reset(m.intervals[m.selected])
			}
			m.update()
		case <-refresh:
			m.update()
		case i := <-interval:
			m.selected = i
			warmingUp = false
			ticker.Reset(m.intervals[i])
			m.view.SelectInterval(i)
			m.update()
			log.Printf("Refresh interval changed to %v", m.intervals[i])
		}
	}
}

func (m *monitor) update() {
	cpuShort, cpuText := "--", "CPU: unavailable"
	if usage, err := m.sampleCPU(); err != nil {
		log.Printf("Error getting CPU usage: %v", err)
	} else {
		cpuShort = fmt.Sprintf("%.0f%%", usage)
		cpuText = fmt.Sprintf("CPU: %s (%d cores)", cpuShort, m.cores)
	}

	memoryShort, memoryText := "--", "Memory: unavailable"
	if stats, err := m.sampleMemory(); err != nil {
		log.Printf("Error getting memory usage: %v", err)
	} else {
		memoryShort = fmt.Sprintf("%.0f%%", stats.percent)
		memoryText = fmt.Sprintf("Memory: %s / %s (%s)",
			formatBytes(stats.used), formatBytes(stats.total), memoryShort)
	}

	title := "⚡" + cpuShort + " 💾" + memoryShort
	if m.sampleTemperature != nil {
		temperatureShort, temperatureText := "--", "CPU temperature: unavailable"
		if degrees, err := m.sampleTemperature(); err != nil {
			log.Printf("Error getting CPU temperature: %v", err)
		} else {
			temperatureShort = fmt.Sprintf("%.0f°C", degrees)
			temperatureText = "CPU temperature: " + temperatureShort
		}
		title += " 🌡️" + temperatureShort
		setIfChanged(&m.temperatureText, temperatureText, m.view.SetTemperature)
	}

	setIfChanged(&m.title, title, m.view.SetTitle)
	setIfChanged(&m.cpuText, cpuText, m.view.SetCPU)
	setIfChanged(&m.memoryText, memoryText, m.view.SetMemory)
}

// setIfChanged avoids redundant view calls: each one costs D-Bus traffic and a
// redraw in the desktop shell.
func setIfChanged(shown *string, text string, set func(string)) {
	if *shown != text {
		*shown = text
		set(text)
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
