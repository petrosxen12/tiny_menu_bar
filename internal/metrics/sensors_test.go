package metrics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
	fan, err := newFanSpeed(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fan.sample(); err != nil || got != 2415 {
		t.Errorf("fan = %v, %v; want 2415", got, err)
	}
	if _, err := newFanSpeed(t.TempDir()); err == nil {
		t.Error("want an error without a fan")
	}
}

func TestLastingIgnoresShortPeaks(t *testing.T) {
	now := time.Unix(1000, 0)
	l := lasting{now: func() time.Time { return now }, atLeast: 10 * time.Second}
	for i, step := range []struct {
		holds, want bool
	}{
		{true, false}, {true, false}, {false, false}, // a 5 second peak
		{true, false}, {true, false}, {true, true}, {true, true}, {false, false}, {true, false},
	} {
		if got := l.sample(step.holds); got != step.want {
			t.Errorf("step %d: sample(%v) = %v", i, step.holds, got)
		}
		now = now.Add(5 * time.Second)
	}
}
