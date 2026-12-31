package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/petrosxen12/tiny_menu_bar/internal/dbustest"
	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
)

// startApp runs the whole app, with two pretend metrics, on a pretend desktop.
func startApp(t *testing.T, path string) (*dbustest.Desktop, <-chan error) {
	t.Helper()
	bus := dbustest.Start(t)
	desktop := bus.StartDesktop(t)
	value := "1"
	var samples atomic.Int64
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, bus.Connect(t), path, []metrics.Metric{
			fakeMetric(metrics.CPU, &value, &samples), fakeMetric(metrics.Fan, &value, &samples),
		}, func() bool { return true })
	}()
	dbustest.Eventually(t, "the icon", desktop.HasIcon)
	return desktop, done
}

func waitForLabel(t *testing.T, desktop *dbustest.Desktop, want string) {
	t.Helper()
	dbustest.Eventually(t, "label "+want, func() bool { return desktop.Label() == want })
}

func TestAppBacksUpSettingsWithMistakes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const typed = `{"top_bar": ["fna", "cpu", ""], "menu": ["cpu"]}`
	if err := os.WriteFile(path, []byte(typed), 0o644); err != nil {
		t.Fatal(err)
	}
	desktop, _ := startApp(t, path)
	waitForLabel(t, desktop, "cpu=1") // the default
	desktop.Click("Warnings")
	desktop.Click("Refresh Now")
	if b, err := os.ReadFile(path + ".bak"); err != nil || string(b) != typed {
		t.Errorf("backup = %q, %v; want %q", b, err, typed)
	}
}

func TestAppFollowsMenuChoicesAcrossARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	desktop, done := startApp(t, path)
	waitForLabel(t, desktop, "cpu=1")
	if desktop.Find("fan: --").Visible {
		t.Error("an unselected metric is listed")
	}

	desktop.Click("Top Bar: Middle", "fan= fan")
	waitForLabel(t, desktop, "cpu=1 fan=1")
	desktop.Click("Show in Menu", "fan")
	desktop.Click("Refresh Interval", "10 seconds")
	desktop.Click("Refresh Interval", "10 seconds on battery")
	desktop.Click("Warnings")
	desktop.Click("Refresh Now") // the changes above are applied once this returns
	if !desktop.Find("fan: detailed 1").Visible {
		t.Error("the selected metric is not listed")
	}
	if desktop.Find("Refresh Interval", "3 seconds").Checked {
		t.Error("the previous interval is still marked")
	}

	desktop.Click("Quit")
	if err := <-done; err != nil {
		t.Errorf("quitting failed, so systemd would restart the app: %v", err)
	}

	desktop, _ = startApp(t, path)
	if desktop.Find("Warnings").Checked {
		t.Error("warnings are on again")
	}
	waitForLabel(t, desktop, "cpu=1 fan=1")
	for _, labels := range [][]string{
		{"Top Bar: Middle", "fan= fan"}, {"Show in Menu", "fan"}, {"Refresh Interval", "10 seconds"},
		{"Refresh Interval", "10 seconds on battery"},
	} {
		if !desktop.Find(labels...).Checked {
			b, _ := os.ReadFile(path)
			t.Errorf("%s was not remembered: %s", strings.Join(labels, " > "), b)
		}
	}
}
