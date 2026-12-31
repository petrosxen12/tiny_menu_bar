package metrics

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
)

func newBattery() (Metric, error) {
	dir, err := findBattery("/sys/class/power_supply")
	if err != nil {
		return Metric{}, err
	}
	return Metric{Battery, "Battery", "🔋", func() (Reading, error) { return readBattery(dir) }}, nil
}

// findBattery returns the directory of the battery that powers the computer.
func findBattery(root string) (string, error) {
	supplies, err := filepath.Glob(filepath.Join(root, "*"))
	if err != nil {
		return "", err
	}
	for _, dir := range supplies {
		// Scope "Device" marks the batteries of mice, pens and other peripherals.
		if readText(filepath.Join(dir, "type")) == "Battery" && readText(filepath.Join(dir, "scope")) != "Device" {
			return dir, nil
		}
	}
	return "", errors.New("no battery found")
}

func readBattery(dir string) (Reading, error) {
	percent, err := readNumber(filepath.Join(dir, "capacity"))
	if err != nil {
		return Reading{}, err
	}
	short := fmt.Sprintf("%.0f%%", percent)
	detail := short
	status := strings.ToLower(readText(filepath.Join(dir, "status")))
	if status != "" && status != "unknown" {
		detail += ", " + status
	}
	if status == "charging" || status == "discharging" {
		if watts := batteryWatts(dir); watts > 0 {
			detail += fmt.Sprintf(" at %.1f W", watts)
		}
	}
	return Reading{short, detail}, nil
}

// batteryWatts returns 0 if the battery does not report its power. Some drivers
// report negative values while discharging.
func batteryWatts(dir string) float64 {
	if microwatts, err := readNumber(filepath.Join(dir, "power_now")); err == nil {
		return math.Abs(microwatts) / 1e6
	}
	microamps, err1 := readNumber(filepath.Join(dir, "current_now"))
	microvolts, err2 := readNumber(filepath.Join(dir, "voltage_now"))
	if err1 != nil || err2 != nil {
		return 0
	}
	return math.Abs(microamps*microvolts) / 1e12
}
