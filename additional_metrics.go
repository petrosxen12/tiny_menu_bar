package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	hwmonRoot       = "/sys/class/hwmon" // where Linux exposes hardware sensors
	powerSupplyRoot = "/sys/class/power_supply"
	netRoot         = "/sys/class/net"
	routePath       = "/proc/net/route"
	route6Path      = "/proc/net/ipv6_route"
	loadPath        = "/proc/loadavg"
)

var errNotFound = errors.New("not found on this machine")

// sensorName identifies a sensor. The label is empty for drivers that do not
// label their readings.
type sensorName struct{ driver, label string }

// cpuSensors lists the sensors that report the temperature of the whole CPU,
// best first.
var cpuSensors = []sensorName{
	{"coretemp", "Package id 0"}, // Intel
	{"k10temp", "Tdie"},          // AMD
	{"k10temp", "Tctl"},          // AMD; on some models offset from the real temperature
	{"cpu_thermal", ""},          // ARM boards
}

var ssdSensors = []sensorName{
	{"nvme", "Composite"},
	{"drivetemp", ""}, // SATA
}

// sensor reads one value straight from its hwmon file. gopsutil can only read
// every sensor in the machine at once, which costs over 20 times more CPU time
// per refresh.
type sensor struct {
	find  func() (string, error)
	path  string
	scale float64 // raw units per reported unit
}

func newSensor(find func() (string, error), scale float64) (*sensor, error) {
	path, err := find()
	if err != nil {
		return nil, err
	}
	return &sensor{find: find, path: path, scale: scale}, nil
}

// newTemperature reads the first of the named sensors, in degrees Celsius.
func newTemperature(root string, names []sensorName) (*sensor, error) {
	return newSensor(func() (string, error) { return findTemperature(root, names) }, 1000)
}

// newFan reads the first fan, in revolutions per minute.
func newFan(root string) (*sensor, error) {
	return newSensor(func() (string, error) {
		inputs, err := filepath.Glob(filepath.Join(root, "hwmon*", "fan*_input"))
		if err != nil {
			return "", err
		}
		for _, input := range inputs {
			if _, err := readNumber(input); err == nil {
				return input, nil
			}
		}
		return "", errNotFound
	}, 1)
}

func (s *sensor) sample() (float64, error) {
	if value, err := readNumber(s.path); err == nil {
		return value / s.scale, nil
	}
	// The sensor's directory is renumbered when its driver is reloaded.
	path, err := s.find()
	if err != nil {
		return 0, err
	}
	s.path = path
	value, err := readNumber(path)
	return value / s.scale, err
}

func findTemperature(root string, names []sensorName) (string, error) {
	inputs, err := filepath.Glob(filepath.Join(root, "hwmon*", "temp*_input"))
	if err != nil {
		return "", err
	}
	for _, name := range names {
		for _, input := range inputs {
			driver := readText(filepath.Join(filepath.Dir(input), "name"))
			label := readText(strings.TrimSuffix(input, "_input") + "_label")
			if driver == name.driver && label == name.label {
				return input, nil
			}
		}
	}
	return "", errNotFound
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
	return "", errNotFound
}

func readBattery(dir string) (reading, error) {
	percent, err := readNumber(filepath.Join(dir, "capacity"))
	if err != nil {
		return reading{}, err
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
	return reading{short, detail}, nil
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

func readDisk(path string) (usageStats, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return usageStats{}, err
	}
	block := uint64(fs.Bsize)
	used := (fs.Blocks - fs.Bfree) * block
	stats := usageStats{used: used, total: fs.Blocks * block}
	// Like df: space reserved for root counts as neither used nor available.
	if usable := used + fs.Bavail*block; usable > 0 {
		stats.percent = 100 * float64(used) / float64(usable)
	}
	return stats, nil
}

func readLoad(path string) (reading, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return reading{}, err
	}
	fields := strings.Fields(string(b))
	if len(fields) < 3 {
		return reading{}, fmt.Errorf("unexpected content in %s: %q", path, b)
	}
	return reading{fields[0], strings.Join(fields[:3], " ")}, nil
}

// networkSampler reports traffic since the previous sample on the interface
// that leads to the internet.
type networkSampler struct {
	now                   func() time.Time
	root, routes, routes6 string
	iface                 string
	received, sent        float64
	lastAt                time.Time
	last                  reading
	lastErr               error
}

func newNetworkSampler() *networkSampler {
	return &networkSampler{now: time.Now, root: netRoot, routes: routePath, routes6: route6Path}
}

func (s *networkSampler) sample() (reading, error) {
	iface := defaultInterface(s.routes, s.routes6)
	if iface == "" {
		s.iface = ""
		return reading{"--", "offline"}, nil
	}
	now := s.now()
	elapsed := now.Sub(s.lastAt)
	if iface == s.iface && elapsed < minRateWindow {
		return s.last, s.lastErr
	}

	statistics := filepath.Join(s.root, iface, "statistics")
	received, err := readNumber(filepath.Join(statistics, "rx_bytes"))
	if err != nil {
		return reading{}, err
	}
	sent, err := readNumber(filepath.Join(statistics, "tx_bytes"))
	if err != nil {
		return reading{}, err
	}

	comparable := iface == s.iface && elapsed <= maxRateWindow && received >= s.received && sent >= s.sent
	if comparable {
		down := formatBytes(uint64((received - s.received) / elapsed.Seconds()))
		up := formatBytes(uint64((sent - s.sent) / elapsed.Seconds()))
		s.last = reading{
			"↓" + shortenBytes(down) + " ↑" + shortenBytes(up),
			"↓ " + down + "/s ↑ " + up + "/s",
		}
		s.lastErr = nil
	} else {
		s.last, s.lastErr = reading{}, errMeasuring
	}
	s.iface, s.received, s.sent, s.lastAt = iface, received, sent, now
	return s.last, s.lastErr
}

// shortenBytes turns "1.2 MB" into "1.2M".
func shortenBytes(s string) string {
	return strings.TrimSuffix(strings.ReplaceAll(s, " ", ""), "B")
}

// defaultInterface returns the interface of the preferred default route, or ""
// when offline. IPv6 is only considered without an IPv4 route.
func defaultInterface(routes, routes6 string) string {
	// Columns: Iface Destination Gateway Flags RefCnt Use Metric Mask ...
	best, bestMetric := "", uint64(math.MaxUint64)
	for _, line := range strings.Split(readText(routes), "\n") {
		f := strings.Fields(line)
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		if metric, err := strconv.ParseUint(f[6], 10, 64); err == nil && metric < bestMetric {
			best, bestMetric = f[0], metric
		}
	}
	if best != "" {
		return best
	}
	// Columns: destination, prefix length, source, prefix length, next hop,
	// metric (hex), reference count, use count, flags, interface
	for _, line := range strings.Split(readText(routes6), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || strings.Trim(f[0], "0") != "" || f[1] != "00" || f[9] == "lo" {
			continue
		}
		if metric, err := strconv.ParseUint(f[5], 16, 64); err == nil && metric < bestMetric {
			best, bestMetric = f[9], metric
		}
	}
	return best
}

// readText returns a file's content, or "" if it cannot be read.
func readText(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readNumber(path string) (float64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
}
