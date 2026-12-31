package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// hwmonRoot is where Linux exposes hardware sensors.
const hwmonRoot = "/sys/class/hwmon"

var errNoCPUSensor = errors.New("no CPU temperature sensor found")

// cpuSensors lists the sensors that report the temperature of the whole CPU,
// best first. The label is empty for drivers that do not label their readings.
var cpuSensors = []struct{ driver, label string }{
	{"coretemp", "Package id 0"}, // Intel
	{"k10temp", "Tdie"},          // AMD
	{"k10temp", "Tctl"},          // AMD; on some models offset from the real temperature
	{"cpu_thermal", ""},          // ARM boards
}

// cpuTemperature reads the CPU temperature straight from its sensor file.
// gopsutil can only read every sensor in the machine at once, which costs over
// 20 times more CPU time per refresh.
type cpuTemperature struct {
	root, path string
}

func newCPUTemperature(root string) (*cpuTemperature, error) {
	path, err := findCPUSensor(root)
	if err != nil {
		return nil, err
	}
	return &cpuTemperature{root: root, path: path}, nil
}

// sample returns the temperature in degrees Celsius.
func (c *cpuTemperature) sample() (float64, error) {
	if degrees, err := readTemperature(c.path); err == nil {
		return degrees, nil
	}
	// The sensor's directory is renumbered when its driver is reloaded.
	path, err := findCPUSensor(c.root)
	if err != nil {
		return 0, err
	}
	c.path = path
	return readTemperature(path)
}

func findCPUSensor(root string) (string, error) {
	inputs, err := filepath.Glob(filepath.Join(root, "hwmon*", "temp*_input"))
	if err != nil {
		return "", err
	}
	for _, sensor := range cpuSensors {
		for _, input := range inputs {
			driver := readText(filepath.Join(filepath.Dir(input), "name"))
			label := readText(strings.TrimSuffix(input, "_input") + "_label")
			if driver == sensor.driver && label == sensor.label {
				return input, nil
			}
		}
	}
	return "", errNoCPUSensor
}

// readText returns a sysfs file's content, or "" if it cannot be read.
func readText(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readTemperature(path string) (float64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	millidegrees, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err != nil {
		return 0, err
	}
	return millidegrees / 1000, nil
}
