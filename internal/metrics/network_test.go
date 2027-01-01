package metrics

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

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
	want := func(want Reading) {
		t.Helper()
		if got, err := s.sample(); err != nil || got != want {
			t.Errorf("sample() = %+v, %v; want %+v", got, err, want)
		}
	}

	traffic("wlan0", "1000", "1000")
	measuring("first sample")
	measuring("immediate refresh")

	now = now.Add(2 * time.Second)
	traffic("wlan0", "3146728", "3048") // 1.5 MiB/s and 1 KiB/s
	rate := Reading{Short: "↓1.5M ↑1.0K", Detail: "↓ 1.5 MiB/s ↑ 1.0 KiB/s"}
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
	want(Reading{Short: "--", Detail: "offline"})
}
