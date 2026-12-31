package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
)

func TestSetTopBar(t *testing.T) {
	tests := map[string]struct {
		position int
		id       string
		want     [3]string
	}{
		"replace":                        {1, metrics.Fan, [3]string{metrics.CPU, metrics.Fan, metrics.CPUTemperature}},
		"swap with another position":     {0, metrics.CPUTemperature, [3]string{metrics.CPUTemperature, metrics.Memory, metrics.CPU}},
		"same choice changes nothing":    {0, metrics.CPU, [3]string{metrics.CPU, metrics.Memory, metrics.CPUTemperature}},
		"none leaves the position empty": {2, "", [3]string{metrics.CPU, metrics.Memory, ""}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c := defaultConfig()
			c.setTopBar(tt.position, tt.id)
			if c.topBar != tt.want {
				t.Errorf("topBar = %q, want %q", c.topBar, tt.want)
			}
		})
	}
}

func TestToggleMenuLeavesCopiesAlone(t *testing.T) {
	c := defaultConfig()
	before := c
	c.toggleMenu(metrics.CPU)
	c.toggleMenu(metrics.Fan)
	if want := (config{c.interval, c.topBar, []string{metrics.Memory, metrics.CPUTemperature, metrics.Fan}, true, false}); !c.equal(want) {
		t.Errorf("menu = %q, want %q", c.menu, want.menu)
	}
	if !before.equal(defaultConfig()) {
		t.Errorf("the previous config changed to %v", before)
	}
}

func TestConfigSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "config.json")
	for _, want := range []config{
		{10 * time.Second, [3]string{metrics.Fan, "", metrics.Network}, []string{metrics.Load, metrics.Disk}, false, true},
		{time.Second, [3]string{}, nil, true, false}, // everything deselected is not the default
	} {
		if err := saveConfig(path, want); err != nil {
			t.Fatal(err)
		}
		if got, err := loadConfig(path); err != nil || !got.equal(want) {
			t.Errorf("loadConfig() = %v, %v; want %v", got, err, want)
		}
	}
}

func TestLoadConfigFallsBackToDefaults(t *testing.T) {
	with := func(change func(*config)) config {
		c := defaultConfig()
		change(&c)
		return c
	}
	tests := map[string]struct {
		content string
		want    config
		wantErr bool
	}{
		"empty object": {"{}", defaultConfig(), false},
		"broken file":  {`{"menu": [`, defaultConfig(), true},
		"unsupported interval": {`{"refresh_seconds": 7, "menu": ["fan"]}`,
			with(func(c *config) { c.menu = []string{metrics.Fan} }), true},
		"unknown metrics": {`{"top_bar": ["cpu", "nope", ""], "menu": ["nope", "disk"]}`,
			with(func(c *config) { c.menu = []string{metrics.Disk} }), true},
		"duplicate menu metrics are kept once": {`{"menu": ["disk", "disk", "cpu", "disk"]}`,
			with(func(c *config) { c.menu = []string{metrics.Disk, metrics.CPU} }), false},
		"duplicate in the top bar": {`{"refresh_seconds": 5, "top_bar": ["cpu", "cpu", ""]}`,
			with(func(c *config) { c.interval = 5 * time.Second }), true},
		"wrong number of positions": {`{"top_bar": ["fan"]}`, defaultConfig(), true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := loadConfig(path)
			if !got.equal(tt.want) || (err != nil) != tt.wantErr {
				t.Errorf("loadConfig() = %v, %v; want %v, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
	if got, err := loadConfig(filepath.Join(t.TempDir(), "missing")); err != nil || !got.equal(defaultConfig()) {
		t.Errorf("missing file: %v, %v", got, err)
	}
}
