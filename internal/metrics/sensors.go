package metrics

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// hwmonRoot is where Linux exposes hardware sensors.
const hwmonRoot = "/sys/class/hwmon"

const hotCPU = 95 // °C

var errNoSensor = errors.New("no sensor found")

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

func newCPUTemperature() (Metric, error) {
	s, err := newTemperature(hwmonRoot, cpuSensors)
	if err != nil {
		return Metric{}, fmt.Errorf("CPU temperature: %w", err)
	}
	hot := lasting{now: time.Now, atLeast: 10 * time.Second}
	return Metric{ID: CPUTemperature, Name: "CPU temperature", Icon: "🌡️", Alerts: true, Sample: func() (Reading, error) {
		degrees, err := s.sample()
		r := temperatureReading(degrees)
		r.Alert = hot.sample(err == nil && degrees >= hotCPU)
		return r, err
	}}, nil
}

func newSSDTemperature() (Metric, error) {
	s, err := newTemperature(hwmonRoot, ssdSensors)
	if err != nil {
		return Metric{}, fmt.Errorf("SSD temperature: %w", err)
	}
	return Metric{ID: SSDTemperature, Name: "SSD temperature", Icon: "💽", Sample: func() (Reading, error) {
		degrees, err := s.sample()
		return temperatureReading(degrees), err
	}}, nil
}

func newFan() (Metric, error) {
	s, err := newFanSpeed(hwmonRoot)
	if err != nil {
		return Metric{}, fmt.Errorf("fan: %w", err)
	}
	return Metric{ID: Fan, Name: "Fan", Icon: "🌀", Sample: func() (Reading, error) {
		rpm, err := s.sample()
		return Reading{Short: fmt.Sprintf("%.0f", rpm), Detail: fmt.Sprintf("%.0f RPM", rpm)}, err
	}}, nil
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

// newFanSpeed reads the first fan, in revolutions per minute.
func newFanSpeed(root string) (*sensor, error) {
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
		return "", errNoSensor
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

func temperatureReading(degrees float64) Reading {
	text := fmt.Sprintf("%.0f°C", degrees)
	return Reading{Short: text, Detail: text}
}

// lasting tells a lasting condition from a short one, such as the brief heat
// peaks that are normal for laptop CPUs.
type lasting struct {
	now     func() time.Time
	atLeast time.Duration
	since   time.Time // zero while the condition does not hold
}

func (l *lasting) sample(holds bool) bool {
	if !holds {
		l.since = time.Time{}
		return false
	}
	if l.since.IsZero() {
		l.since = l.now()
	}
	return l.now().Sub(l.since) >= l.atLeast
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
	return "", errNoSensor
}
