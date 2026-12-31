package metrics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBatteries(t *testing.T) {
	tests := map[string]struct {
		files  map[string]string
		detail string
		power  string
		alert  bool
	}{
		"power from current and voltage": {map[string]string{
			"BAT1/capacity": "78", "BAT1/status": "Charging",
			"BAT1/current_now": "3000000", "BAT1/voltage_now": "13000000",
		}, "78%, charging at 39.0 W", "+39.0W", false},
		"negative power": {map[string]string{
			"BAT1/capacity": "78", "BAT1/status": "Discharging", "BAT1/power_now": "-12500000",
		}, "78%, discharging at 12.5 W", "12.5W", false},
		"no power reading": {map[string]string{
			"BAT1/capacity": "78", "BAT1/status": "Discharging",
		}, "78%, discharging", "0.0W", false},
		"full":           {map[string]string{"BAT1/capacity": "100", "BAT1/status": "Full", "BAT1/power_now": "0"}, "100%, full", "0.0W", false},
		"unknown status": {map[string]string{"BAT1/capacity": "78", "BAT1/status": "Unknown"}, "78%", "0.0W", false},
		"low":            {map[string]string{"BAT1/capacity": "15", "BAT1/status": "Discharging"}, "15%, discharging", "0.0W", true},
		"low but charging": {map[string]string{
			"BAT1/capacity": "5", "BAT1/status": "Charging",
		}, "5%, charging", "0.0W", false},
		"two of different sizes, one idle": {map[string]string{
			"BAT0/type": "Battery", "BAT0/capacity": "100", "BAT0/status": "Not charging", "BAT0/energy_full": "20000000", "BAT0/power_now": "0",
			"BAT1/capacity": "50", "BAT1/status": "Discharging", "BAT1/energy_full": "60000000", "BAT1/power_now": "8000000",
		}, "62%, discharging at 8.0 W", "8.0W", false},
		"two of unknown sizes": {map[string]string{
			"BAT0/type": "Battery", "BAT0/capacity": "100", "BAT0/status": "Full",
			"BAT1/capacity": "50", "BAT1/status": "Charging",
		}, "75%, charging", "0.0W", false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{
				"AC/type":    "Mains",
				"APEN/type":  "Battery",
				"APEN/scope": "Device", "APEN/capacity": "0",
				"BAT1/type": "Battery",
			})
			writeFiles(t, root, tt.files)
			b, err := findBatteries(root)
			if err != nil {
				t.Fatal(err)
			}
			state, err := b.read()
			if err != nil {
				t.Fatal(err)
			}
			if got := state.reading(); got.Detail != tt.detail || got.Alert != tt.alert {
				t.Errorf("reading() = %+v, want %q, alert %v", got, tt.detail, tt.alert)
			}
			if got := state.powerReading().Short; got != tt.power {
				t.Errorf("power = %q, want %q", got, tt.power)
			}
		})
	}
}

func TestBatteryTakenOut(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"BAT0/type": "Battery", "BAT0/capacity": "100", "BAT1/type": "Battery", "BAT1/capacity": "50",
	})
	b, err := findBatteries(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []float64{75, 50} {
		if state, err := b.read(); err != nil || state.percent != want {
			t.Errorf("read() = %+v, %v; want %v%%", state, err, want)
		}
		if err := os.RemoveAll(filepath.Join(root, "BAT0")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(filepath.Join(root, "BAT1")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.read(); err == nil {
		t.Error("want an error without a battery")
	}
}
