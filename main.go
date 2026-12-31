package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/getlantern/systray"
)

const (
	warmup          = 500 * time.Millisecond
	defaultInterval = 1 // index into refreshIntervals
)

var refreshIntervals = []time.Duration{
	1 * time.Second,
	3 * time.Second,
	5 * time.Second,
	10 * time.Second,
}

// trayView shows readings in the system tray. Details are menu entries because
// systray does not support tooltips on Linux.
type trayView struct {
	cpu, memory *systray.MenuItem
	temperature *systray.MenuItem // nil without a CPU sensor
	intervals   []*systray.MenuItem
}

func (v *trayView) SetTitle(s string)  { setTitle(s) }
func (v *trayView) SetCPU(s string)    { v.cpu.SetTitle(s) }
func (v *trayView) SetMemory(s string) { v.memory.SetTitle(s) }

func (v *trayView) SetTemperature(s string) { v.temperature.SetTitle(s) }

func (v *trayView) SelectInterval(index int) {
	for i, item := range v.intervals {
		if i == index {
			item.Check()
		} else {
			item.Uncheck()
		}
	}
}

func onReady(stop <-chan struct{}) {
	setTitle("Starting...")

	// Not disabled, though clicking them does nothing: GNOME's keyboard navigation
	// gets stuck on a menu that starts with disabled entries.
	v := &trayView{
		cpu:    systray.AddMenuItem("CPU: --", ""),
		memory: systray.AddMenuItem("Memory: --", ""),
	}

	var sampleTemperature func() (float64, error)
	if t, err := newCPUTemperature(hwmonRoot); err != nil {
		log.Printf("Not showing the CPU temperature: %v", err)
	} else {
		sampleTemperature = t.sample
		v.temperature = systray.AddMenuItem("CPU temperature: --", "")
	}

	systray.AddSeparator()
	refresh := systray.AddMenuItem("Refresh Now", "")

	selected := make(chan int)
	intervalMenu := systray.AddMenuItem("Refresh Interval", "")
	for i, d := range refreshIntervals {
		// On Linux only items created as checkboxes can show a check mark.
		item := intervalMenu.AddSubMenuItemCheckbox(intervalLabel(d), "", i == defaultInterval)
		v.intervals = append(v.intervals, item)
		go func(i int, clicked <-chan struct{}) {
			for range clicked {
				selected <- i
			}
		}(i, item.ClickedCh)
	}

	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "")
	go func() {
		<-quit.ClickedCh
		systray.Quit()
	}()

	m := &monitor{
		sampleCPU:    newCPUSampler().sample,
		sampleMemory: readMemory,
		cores:        runtime.NumCPU(),
		view:         v,
		warmup:       warmup,
		intervals:    refreshIntervals,
		selected:     defaultInterval,

		sampleTemperature: sampleTemperature,
	}
	m.run(stop, refresh.ClickedCh, selected)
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
