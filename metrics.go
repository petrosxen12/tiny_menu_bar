package main

import (
	"errors"
	"fmt"
	"log"
	"runtime"
)

const (
	cpuID            = "cpu"
	memoryID         = "memory"
	cpuTemperatureID = "cpu_temperature"
	batteryID        = "battery"
	ssdTemperatureID = "ssd_temperature"
	fanID            = "fan"
	networkID        = "network"
	diskID           = "disk"
	loadID           = "load"
)

// metricIDs lists every metric, including those this machine does not have.
var metricIDs = []string{
	cpuID, memoryID, cpuTemperatureID, batteryID, ssdTemperatureID, fanID, networkID, diskID, loadID,
}

// errMeasuring means a rate has no recent starting point yet; the next sample will.
var errMeasuring = errors.New("still measuring")

// reading is a metric's value: short for the top bar, detailed for the menu.
type reading struct {
	short, detail string
}

type metric struct {
	id, name, icon string
	sample         func() (reading, error)
}

// availableMetrics returns the metrics this machine has, in display order.
func availableMetrics() []metric {
	cores := runtime.NumCPU()
	usage := newCPUSampler()
	metrics := []metric{
		{cpuID, "CPU", "⚡", func() (reading, error) {
			percent, err := usage.sample()
			short := fmt.Sprintf("%.0f%%", percent)
			return reading{short, fmt.Sprintf("%s (%d cores)", short, cores)}, err
		}},
		{memoryID, "Memory", "💾", func() (reading, error) {
			stats, err := readMemory()
			return usageReading(stats), err
		}},
	}

	// add includes a metric only if its hardware was found.
	add := func(m metric, err error) {
		if err != nil {
			log.Printf("Not offering %s: %v", m.name, err)
			return
		}
		metrics = append(metrics, m)
	}
	cpuSensor, err := newTemperature(hwmonRoot, cpuSensors)
	add(metric{cpuTemperatureID, "CPU temperature", "🌡️", temperatureReading(cpuSensor)}, err)
	battery, err := findBattery(powerSupplyRoot)
	add(metric{batteryID, "Battery", "🔋", func() (reading, error) { return readBattery(battery) }}, err)
	ssdSensor, err := newTemperature(hwmonRoot, ssdSensors)
	add(metric{ssdTemperatureID, "SSD temperature", "💽", temperatureReading(ssdSensor)}, err)
	fan, err := newFan(hwmonRoot)
	add(metric{fanID, "Fan", "🌀", func() (reading, error) {
		rpm, err := fan.sample()
		return reading{fmt.Sprintf("%.0f", rpm), fmt.Sprintf("%.0f RPM", rpm)}, err
	}}, err)

	return append(metrics,
		// Always offered: at login the network is often not up yet.
		metric{networkID, "Network", "🌐", newNetworkSampler().sample},
		metric{diskID, "Disk", "📁", func() (reading, error) {
			stats, err := readDisk("/")
			return usageReading(stats), err
		}},
		metric{loadID, "Load average", "📈", func() (reading, error) { return readLoad(loadPath) }},
	)
}

func usageReading(s usageStats) reading {
	short := fmt.Sprintf("%.0f%%", s.percent)
	return reading{short, fmt.Sprintf("%s / %s (%s)", formatBytes(s.used), formatBytes(s.total), short)}
}

func temperatureReading(s *sensor) func() (reading, error) {
	return func() (reading, error) {
		degrees, err := s.sample()
		text := fmt.Sprintf("%.0f°C", degrees)
		return reading{text, text}, err
	}
}
