package metrics

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
)

const powerSupplyRoot = "/sys/class/power_supply"

const lowBattery = 15 // percent

var errNoBattery = errors.New("no battery found")

func newBattery() (Metric, error) {
	b, err := findBatteries(powerSupplyRoot)
	if err != nil {
		return Metric{}, err
	}
	return Metric{ID: Battery, Name: "Battery", Icon: "🔋", Alerts: true, Sample: func() (Reading, error) {
		state, err := b.read()
		return state.reading(), err
	}}, nil
}

func newBatteryPower() (Metric, error) {
	b, err := findBatteries(powerSupplyRoot)
	if err != nil {
		return Metric{}, fmt.Errorf("battery power: %w", err)
	}
	if state, err := b.read(); err != nil {
		return Metric{}, fmt.Errorf("battery power: %w", err)
	} else if !state.hasWatts {
		return Metric{}, errors.New("battery power: not reported by the battery")
	}
	return Metric{ID: BatteryPower, Name: "Battery power", Icon: "🔌", Sample: func() (Reading, error) {
		state, err := b.read()
		return state.powerReading(), err
	}}, nil
}

// OnBattery returns a function that reports whether the computer is running on
// battery, or nil if it has none.
func OnBattery() func() bool {
	b, err := findBatteries(powerSupplyRoot)
	if err != nil {
		return nil
	}
	return func() bool {
		state, err := b.read()
		return err == nil && state.status == "discharging"
	}
}

// batteries are those that power the computer. Some laptops have two.
type batteries struct {
	root string
	dirs []string
}

func findBatteries(root string) (*batteries, error) {
	b := &batteries{root: root}
	return b, b.find()
}

func (b *batteries) find() error {
	supplies, err := filepath.Glob(filepath.Join(b.root, "*"))
	if err != nil {
		return err
	}
	b.dirs = nil
	for _, dir := range supplies {
		// Scope "Device" marks the batteries of mice, pens and other peripherals.
		if readText(filepath.Join(dir, "type")) == "Battery" && readText(filepath.Join(dir, "scope")) != "Device" {
			b.dirs = append(b.dirs, dir)
		}
	}
	if len(b.dirs) == 0 {
		return errNoBattery
	}
	return nil
}

// batteryState describes all batteries together.
type batteryState struct {
	percent  float64
	status   string  // in lower case, or "" if unknown
	watts    float64 // flowing in, or out if negative
	hasWatts bool
}

func (b *batteries) read() (batteryState, error) {
	state, err := readBatteries(b.dirs)
	if err == nil {
		return state, nil
	}
	// One of them may have been taken out.
	if err := b.find(); err != nil {
		return batteryState{}, err
	}
	return readBatteries(b.dirs)
}

func readBatteries(dirs []string) (batteryState, error) {
	var total batteryState
	var charge, capacity, percentages float64
	sized := true
	for _, dir := range dirs {
		percent, err := readNumber(filepath.Join(dir, "capacity"))
		if err != nil {
			return batteryState{}, err
		}
		percentages += percent
		size := batterySize(dir)
		sized = sized && size > 0
		charge += percent * size
		capacity += size

		status := strings.ToLower(readText(filepath.Join(dir, "status")))
		if status == "unknown" {
			status = ""
		}
		// Laptops use one battery at a time, while the other one is idle.
		if status == "discharging" || status == "charging" && total.status != "discharging" || total.status == "" {
			total.status = status
		}
		if watts, ok := batteryWatts(dir); ok {
			total.hasWatts = true
			switch status {
			case "charging":
				total.watts += watts
			case "discharging":
				total.watts -= watts
			}
		}
	}
	total.percent = percentages / float64(len(dirs))
	if sized {
		total.percent = charge / capacity
	}
	return total, nil
}

// batterySize returns how much the battery holds when full, or 0 if unknown.
// The unit differs between batteries that report energy and charge, but not
// within one laptop.
func batterySize(dir string) float64 {
	for _, name := range []string{"energy_full", "charge_full"} {
		if size, err := readNumber(filepath.Join(dir, name)); err == nil {
			return size
		}
	}
	return 0
}

// batteryWatts returns the power flowing in or out. Some drivers report negative
// values while discharging and others do not, so the direction is dropped.
func batteryWatts(dir string) (watts float64, ok bool) {
	if microwatts, err := readNumber(filepath.Join(dir, "power_now")); err == nil {
		return math.Abs(microwatts) / 1e6, true
	}
	microamps, err1 := readNumber(filepath.Join(dir, "current_now"))
	microvolts, err2 := readNumber(filepath.Join(dir, "voltage_now"))
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return math.Abs(microamps*microvolts) / 1e12, true
}

func (s batteryState) reading() Reading {
	r := Reading{Short: fmt.Sprintf("%.0f%%", s.percent)}
	r.Detail = r.Short
	if s.status != "" {
		r.Detail += ", " + s.status
	}
	if s.watts != 0 {
		r.Detail += fmt.Sprintf(" at %.1f W", math.Abs(s.watts))
	}
	r.Alert = s.status == "discharging" && s.percent <= lowBattery
	return r
}

func (s batteryState) powerReading() Reading {
	r := Reading{Short: fmt.Sprintf("%.1fW", math.Abs(s.watts)), Detail: fmt.Sprintf("%.1f W", math.Abs(s.watts))}
	if s.watts > 0 {
		r.Short = "+" + r.Short // going into the battery
	}
	if s.status != "" {
		r.Detail += ", " + s.status
	}
	return r
}
