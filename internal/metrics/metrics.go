// Package metrics reads the state of the computer: CPU, memory, sensors and more.
package metrics

import (
	"errors"
	"log"
	"time"
)

// The ID of every metric, as used in the settings file.
const (
	CPU            = "cpu"
	Memory         = "memory"
	CPUTemperature = "cpu_temperature"
	Battery        = "battery"
	BatteryPower   = "battery_power"
	SSDTemperature = "ssd_temperature"
	Fan            = "fan"
	Network        = "network"
	Disk           = "disk"
	Load           = "load"
)

// IDs lists every metric, including those this machine does not have.
var IDs = []string{CPU, Memory, CPUTemperature, Battery, BatteryPower, SSDTemperature, Fan, Network, Disk, Load}

const (
	// minRateWindow is the shortest span over which a rate is meaningful: the
	// kernel accounts CPU time in ticks of up to 10ms.
	minRateWindow = 100 * time.Millisecond
	// maxRateWindow is the longest span that still describes "now". A metric that
	// was not selected for a while has to start measuring afresh.
	maxRateWindow = 30 * time.Second
)

// errMeasuring means a rate has no recent starting point yet; the next sample will.
var errMeasuring = errors.New("still measuring")

// Reading is a metric's value: short for the top bar, detailed for the menu.
type Reading struct {
	Short, Detail string
	Alert         bool // the user should do something about it
}

// Metric is something that can be measured on this machine. It is not safe for
// concurrent use.
type Metric struct {
	ID, Name, Icon string
	Alerts         bool // whether readings can be alerts
	Sample         func() (Reading, error)

	lastError string // to log each problem only once
}

// Available returns the metrics this machine has, in display order.
func Available() []Metric {
	var available []Metric
	for _, newMetric := range []func() (Metric, error){
		newCPU,
		newMemory,
		newCPUTemperature,
		newBattery,
		newBatteryPower,
		newSSDTemperature,
		newFan,
		newNetwork,
		newDisk,
		newLoad,
	} {
		m, err := newMetric()
		if err != nil {
			log.Printf("Not offering a metric: %v", err)
			continue
		}
		available = append(available, m)
	}
	return available
}

// Read samples the metric. Failures are shown as missing values, and logged when
// they begin and end.
func (m *Metric) Read() Reading {
	r, err := m.Sample()
	if errors.Is(err, errMeasuring) {
		return Reading{Short: "--", Detail: "measuring…"}
	}
	if err != nil {
		if err.Error() != m.lastError {
			m.lastError = err.Error()
			log.Printf("Error getting %s: %v", m.Name, err)
		}
		return Reading{Short: "--", Detail: "unavailable"}
	}
	if m.lastError != "" {
		m.lastError = ""
		log.Printf("%s is available again", m.Name)
	}
	return r
}
