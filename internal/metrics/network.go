package metrics

import (
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// newNetwork always succeeds: at login the network is often not up yet.
func newNetwork() (Metric, error) {
	return Metric{ID: Network, Name: "Network", Icon: "🌐", Sample: newNetworkSampler().sample}, nil
}

// networkSampler reports traffic since the previous sample on the interface
// that leads to the internet.
type networkSampler struct {
	now                   func() time.Time
	root, routes, routes6 string
	iface                 string
	received, sent        float64
	lastAt                time.Time
	last                  Reading
	lastErr               error
}

func newNetworkSampler() *networkSampler {
	return &networkSampler{now: time.Now, root: "/sys/class/net", routes: "/proc/net/route", routes6: "/proc/net/ipv6_route"}
}

func (s *networkSampler) sample() (Reading, error) {
	iface := defaultInterface(s.routes, s.routes6)
	if iface == "" {
		s.iface = ""
		return Reading{Short: "--", Detail: "offline"}, nil
	}
	now := s.now()
	elapsed := now.Sub(s.lastAt)
	if iface == s.iface && elapsed < minRateWindow {
		return s.last, s.lastErr
	}

	statistics := filepath.Join(s.root, iface, "statistics")
	received, err := readNumber(filepath.Join(statistics, "rx_bytes"))
	if err != nil {
		return Reading{}, err
	}
	sent, err := readNumber(filepath.Join(statistics, "tx_bytes"))
	if err != nil {
		return Reading{}, err
	}

	comparable := iface == s.iface && elapsed <= maxRateWindow && received >= s.received && sent >= s.sent
	if comparable {
		down := formatBytes(uint64((received - s.received) / elapsed.Seconds()))
		up := formatBytes(uint64((sent - s.sent) / elapsed.Seconds()))
		s.last = Reading{
			Short:  "↓" + shortenBytes(down) + " ↑" + shortenBytes(up),
			Detail: "↓ " + down + "/s ↑ " + up + "/s",
		}
		s.lastErr = nil
	} else {
		s.last, s.lastErr = Reading{}, errMeasuring
	}
	s.iface, s.received, s.sent, s.lastAt = iface, received, sent, now
	return s.last, s.lastErr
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
