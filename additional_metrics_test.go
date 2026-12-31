package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeFiles creates files under root from relative paths and contents.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCPUTemperatureFindsTheCPUSensor(t *testing.T) {
	tests := map[string]struct {
		files map[string]string
		want  float64
	}{
		"Intel package, not a core or another device": {map[string]string{
			"hwmon0/name": "nvme", "hwmon0/temp1_label": "Composite", "hwmon0/temp1_input": "30000",
			"hwmon1/name": "coretemp", "hwmon1/temp1_label": "Package id 0", "hwmon1/temp1_input": "45500",
			"hwmon1/temp2_label": "Core 0", "hwmon1/temp2_input": "39000",
		}, 45.5},
		"AMD": {map[string]string{
			"hwmon0/name": "k10temp", "hwmon0/temp1_label": "Tctl", "hwmon0/temp1_input": "52000",
		}, 52},
		"AMD prefers the real temperature to the offset one": {map[string]string{
			"hwmon0/name": "k10temp", "hwmon0/temp1_label": "Tctl", "hwmon0/temp1_input": "72000",
			"hwmon0/temp2_label": "Tdie", "hwmon0/temp2_input": "52000",
		}, 52},
		"ARM sensor without a label": {map[string]string{
			"hwmon0/name": "cpu_thermal", "hwmon0/temp1_input": "48000",
		}, 48},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, tt.files)
			c, err := newTemperature(root, cpuSensors)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := c.sample(); err != nil || got != tt.want {
				t.Errorf("sample() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestCPUTemperatureReportsMissingSensor(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"hwmon0/name": "nvme", "hwmon0/temp1_input": "30000"})
	if _, err := newTemperature(root, cpuSensors); err == nil {
		t.Error("want an error when there is no CPU sensor")
	}
}

// hwmon directories are renumbered when a driver is reloaded.
func TestCPUTemperatureFollowsARenumberedSensor(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"hwmon1/name": "coretemp", "hwmon1/temp1_label": "Package id 0", "hwmon1/temp1_input": "45000",
	})
	c, err := newTemperature(root, cpuSensors)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "hwmon1")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.sample(); err == nil {
		t.Error("want an error while the sensor is gone")
	}
	writeFiles(t, root, map[string]string{
		"hwmon7/name": "coretemp", "hwmon7/temp1_label": "Package id 0", "hwmon7/temp1_input": "50000",
	})
	if got, err := c.sample(); err != nil || got != 50 {
		t.Errorf("sample() = %v, %v; want 50", got, err)
	}
}

func TestSSDAndFanSensors(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"hwmon0/name": "coretemp", "hwmon0/temp1_label": "Package id 0", "hwmon0/temp1_input": "45000",
		"hwmon1/name": "nvme", "hwmon1/temp1_label": "Composite", "hwmon1/temp1_input": "38850",
		"hwmon2/name": "acpi_fan", "hwmon2/fan1_input": "2415",
	})
	ssd, err := newTemperature(root, ssdSensors)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ssd.sample(); err != nil || got != 38.85 {
		t.Errorf("SSD = %v, %v; want 38.85", got, err)
	}
	fan, err := newFan(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fan.sample(); err != nil || got != 2415 {
		t.Errorf("fan = %v, %v; want 2415", got, err)
	}
	if _, err := newFan(t.TempDir()); err == nil {
		t.Error("want an error without a fan")
	}
}

func TestBattery(t *testing.T) {
	tests := map[string]struct {
		files map[string]string
		want  string
	}{
		"power from current and voltage": {map[string]string{
			"status": "Charging", "current_now": "3000000", "voltage_now": "13000000"}, "78%, charging at 39.0 W"},
		"negative power": {map[string]string{
			"status": "Discharging", "power_now": "-12500000"}, "78%, discharging at 12.5 W"},
		"no power reading": {map[string]string{"status": "Discharging"}, "78%, discharging"},
		"idle":             {map[string]string{"status": "Full", "power_now": "0"}, "78%, full"},
		"unknown status":   {map[string]string{"status": "Unknown"}, "78%"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{
				"AC/type":    "Mains",
				"APEN/type":  "Battery",
				"APEN/scope": "Device", "APEN/capacity": "0",
				"BAT1/type": "Battery", "BAT1/capacity": "78",
			})
			writeFiles(t, filepath.Join(root, "BAT1"), tt.files)
			dir, err := findBattery(root)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := readBattery(dir); err != nil || got != (reading{"78%", tt.want}) {
				t.Errorf("readBattery() = %v, %v; want %q", got, err, tt.want)
			}
		})
	}
}

const routeHeader = "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n"

func TestDefaultInterface(t *testing.T) {
	const zeros = "00000000000000000000000000000000"
	tests := map[string]struct{ routes, routes6, want string }{
		"offline": {routeHeader, zeros + " 00 " + zeros + " 00 " + zeros + " ffffffff 1 0 200200 lo", ""},
		"lowest metric wins": {routeHeader +
			"wlan0 00000000 01 0003 0 0 600 00000000 0 0 0\n" +
			"eth0 00000000 01 0003 0 0 100 00000000 0 0 0\n" +
			"docker0 000011AC 00 0001 0 0 0 0000FFFF 0 0 0", "", "eth0"},
		"IPv6 only": {routeHeader, zeros + " 00 " + zeros + " 00 " + zeros + " 00000258 1 0 3 wlan0", "wlan0"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"route": tt.routes, "route6": tt.routes6})
			if got := defaultInterface(filepath.Join(root, "route"), filepath.Join(root, "route6")); got != tt.want {
				t.Errorf("defaultInterface() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNetworkSampler(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1000, 0)
	s := &networkSampler{now: func() time.Time { return now }, root: root, routes: filepath.Join(root, "route")}
	traffic := func(iface, received, sent string) {
		writeFiles(t, root, map[string]string{
			"route":                        routeHeader + iface + " 00000000 01 0003 0 0 1 00000000 0 0 0",
			iface + "/statistics/rx_bytes": received,
			iface + "/statistics/tx_bytes": sent,
		})
	}
	measuring := func(when string) {
		t.Helper()
		if _, err := s.sample(); !errors.Is(err, errMeasuring) {
			t.Errorf("%s: err = %v, want errMeasuring", when, err)
		}
	}
	want := func(want reading) {
		t.Helper()
		if got, err := s.sample(); err != nil || got != want {
			t.Errorf("sample() = %q, %v; want %q", got, err, want)
		}
	}

	traffic("wlan0", "1000", "1000")
	measuring("first sample")
	measuring("immediate refresh")

	now = now.Add(2 * time.Second)
	traffic("wlan0", "3146728", "3048") // 1.5 MB/s and 1 KB/s
	rate := reading{"↓1.5M ↑1.0K", "↓ 1.5 MB/s ↑ 1.0 KB/s"}
	want(rate)
	now = now.Add(5 * time.Millisecond)
	want(rate) // too soon for a new one

	now = now.Add(time.Second)
	traffic("wlan0", "0", "0")
	measuring("counter reset")
	now = now.Add(time.Second)
	traffic("eth0", "5000", "5000")
	measuring("interface change")
	now = now.Add(time.Hour)
	measuring("long pause")

	now = now.Add(time.Second)
	writeFiles(t, root, map[string]string{"route": routeHeader})
	want(reading{"--", "offline"})
}

func TestLoadAndDisk(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"loadavg": "0.49 0.23 0.19 1/1461 177079", "bad": "?"})
	if got, err := readLoad(filepath.Join(root, "loadavg")); err != nil || got != (reading{"0.49", "0.49 0.23 0.19"}) {
		t.Errorf("readLoad() = %q, %v", got, err)
	}
	if _, err := readLoad(filepath.Join(root, "bad")); err == nil {
		t.Error("want an error for unexpected content")
	}
	if got, err := readDisk("/"); err != nil || got.total == 0 || got.used > got.total || got.percent > 100 {
		t.Errorf("readDisk() = %+v, %v", got, err)
	}
}
