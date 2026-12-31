package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeSensors creates a fake /sys/class/hwmon from relative paths and contents.
func writeSensors(t *testing.T, root string, files map[string]string) {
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
			writeSensors(t, root, tt.files)
			c, err := newCPUTemperature(root)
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
	writeSensors(t, root, map[string]string{"hwmon0/name": "nvme", "hwmon0/temp1_input": "30000"})
	if _, err := newCPUTemperature(root); err == nil {
		t.Error("want an error when there is no CPU sensor")
	}
}

// hwmon directories are renumbered when a driver is reloaded.
func TestCPUTemperatureFollowsARenumberedSensor(t *testing.T) {
	root := t.TempDir()
	writeSensors(t, root, map[string]string{
		"hwmon1/name": "coretemp", "hwmon1/temp1_label": "Package id 0", "hwmon1/temp1_input": "45000",
	})
	c, err := newCPUTemperature(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "hwmon1")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.sample(); err == nil {
		t.Error("want an error while the sensor is gone")
	}
	writeSensors(t, root, map[string]string{
		"hwmon7/name": "coretemp", "hwmon7/temp1_label": "Package id 0", "hwmon7/temp1_input": "50000",
	})
	if got, err := c.sample(); err != nil || got != 50 {
		t.Errorf("sample() = %v, %v; want 50", got, err)
	}
}
