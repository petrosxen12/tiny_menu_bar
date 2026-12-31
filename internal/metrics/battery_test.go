package metrics

import (
	"path/filepath"
	"testing"
)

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
			if got, err := readBattery(dir); err != nil || got != (Reading{"78%", tt.want}) {
				t.Errorf("readBattery() = %v, %v; want %q", got, err, tt.want)
			}
		})
	}
}
