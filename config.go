package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
)

const defaultInterval = 3 * time.Second

var refreshIntervals = []time.Duration{
	1 * time.Second,
	3 * time.Second,
	5 * time.Second,
	10 * time.Second,
}

// config holds the user's choices. Metrics are referred to by ID, and "" is an
// empty top bar position.
type config struct {
	interval time.Duration
	topBar   [3]string
	menu     []string
}

// configFile is the JSON form of config.
type configFile struct {
	RefreshSeconds int      `json:"refresh_seconds"`
	TopBar         []string `json:"top_bar"`
	Menu           []string `json:"menu"`
}

func defaultConfig() config {
	return config{
		interval: defaultInterval,
		topBar:   [3]string{metrics.CPU, metrics.Memory, metrics.CPUTemperature},
		menu:     []string{metrics.CPU, metrics.Memory, metrics.CPUTemperature},
	}
}

func (c config) equal(other config) bool {
	return c.interval == other.interval && c.topBar == other.topBar && slices.Equal(c.menu, other.menu)
}

// setTopBar shows a metric at a top bar position. If it is already at another
// position, the two positions trade places.
func (c *config) setTopBar(position int, id string) {
	if id != "" {
		if other := slices.Index(c.topBar[:], id); other >= 0 {
			c.topBar[other] = c.topBar[position]
		}
	}
	c.topBar[position] = id
}

func (c *config) toggleMenu(id string) {
	if slices.Contains(c.menu, id) {
		c.menu = slices.DeleteFunc(slices.Clone(c.menu), func(s string) bool { return s == id })
	} else {
		c.menu = append(slices.Clone(c.menu), id)
	}
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tiny-menu-bar", "config.json"), nil
}

// loadConfig always returns a usable config: defaults replace whatever is
// missing or invalid.
func loadConfig(path string) (config, error) {
	c := defaultConfig()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	var f configFile
	if err := json.Unmarshal(b, &f); err != nil {
		return c, err
	}

	if d := time.Duration(f.RefreshSeconds) * time.Second; slices.Contains(refreshIntervals, d) {
		c.interval = d
	}
	if validTopBar(f.TopBar) {
		c.topBar = [3]string(f.TopBar)
	}
	if f.Menu != nil {
		c.menu = slices.DeleteFunc(f.Menu, func(id string) bool { return !slices.Contains(metrics.IDs, id) })
	}
	return c, nil
}

func validTopBar(ids []string) bool {
	if len(ids) != 3 {
		return false
	}
	for i, id := range ids {
		if id != "" && (!slices.Contains(metrics.IDs, id) || slices.Contains(ids[:i], id)) {
			return false
		}
	}
	return true
}

// saveConfig replaces the file in one step, so a crash cannot leave half of it.
func saveConfig(path string, c config) error {
	b, err := json.MarshalIndent(configFile{
		RefreshSeconds: int(c.interval.Seconds()),
		TopBar:         c.topBar[:],
		Menu:           append([]string{}, c.menu...), // never null, which would mean the default
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
