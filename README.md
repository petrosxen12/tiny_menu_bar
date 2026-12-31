# GNOME CPU & Memory Bar

A minimal, ultra-lightweight system monitor for Linux desktops, designed for maximum battery efficiency. This project provides a GNOME-compatible system tray indicator that displays real-time CPU usage, memory usage, CPU temperature and other metrics you choose, along with scripts for optimized building and power consumption benchmarking.

---

## Features

- **System Tray Monitor:**
  Displays CPU usage, memory usage and CPU temperature in the GNOME system tray with live updates.
- **Selectable Metrics:**
  Choose what the top bar and the menu show: CPU, memory, CPU temperature, battery, SSD temperature, fan speed, network, disk space or load average.
- **Configurable Refresh Interval:**
  Easily change how often stats are updated (1s, 3s, 5s, 10s) from the tray menu.
- **Ultra-Optimized Build:**
  Build script produces a highly optimized, stripped, and optionally compressed binary for minimal resource usage.
- **Power Consumption Benchmarking:**
  Scripted power and CPU usage comparison using `powerstat`, `powerjoular`

<img src="docs/settings-demo.gif" alt="Choosing metrics from the tray menu" width="400">

---

## Components

### 1. `main.go`, `monitor.go`, `metrics.go`, `additional_metrics.go`, `config.go` — System Tray Monitor

- Written in Go, using [`systray`](https://github.com/getlantern/systray) and [`gopsutil`](https://github.com/shirou/gopsutil).
- By default, shows CPU usage, memory usage and CPU temperature as tray icon text (e.g., `⚡23% 💾45% 🌡️45°C`).
- The menu shows detailed stats, such as core count and memory used/total.
- The temperature is that of the CPU itself, not the laptop surface. Metrics whose hardware or sensor is not found are not offered.
- CPU usage is averaged over the time since the previous update.
- Menu options:
  - **Refresh Now:** Manually update stats.
  - **Refresh Interval:** Choose update frequency.
  - **Top Bar: Left / Middle / Right:** Choose the metric at each position, or none.
  - **Menu Metrics:** Choose which metrics are listed in the menu.
  - **Quit:** Exit the monitor.
- Choices are saved in `~/.config/system-monitor-tray/config.json`. Only selected metrics are read.
- Designed for minimal CPU usage and battery impact.

#### Run Locally

```sh
go run .
```

---

### 2. `build.sh` — Ultra-Optimized Build & Install

- Compiles a stripped binary (requires cgo, see [Requirements](#requirements)).
- Optionally compresses it with `upx` (if available).
- Outputs: `system-monitor-optimized`
- Sets up a user-level systemd service for auto-start on login.

#### Usage

```sh
chmod +x build.sh
./build.sh
```

- After building, enable and start the service:

```sh
systemctl --user daemon-reload
systemctl --user enable --now system-monitor-toolbar.service
```

---

### 3. `power_compare.sh` — Power & CPU Usage Benchmarking

- Measures power consumption and CPU usage of the running system monitor service.
- Uses `powerstat` (and optionally `powerjoular`) to log power draw.
- Aggregates results into `power_runs/summary.csv`.

#### Usage

```sh
chmod +x power_compare.sh
./power_compare.sh                  # or: ./power_compare.sh my-unit.service
```

- Results are saved in the `power_runs/` directory.

---

## Requirements

- Go 1.23+, a C compiler, and GTK/AppIndicator headers (for building):
  `sudo apt install gcc pkg-config libgtk-3-dev libayatana-appindicator3-dev`
- Linux with systemd and GNOME (for tray integration)
- `powerstat`, `powerjoular` (optional, for benchmarking)
- `upx` (optional, for binary compression)

---

## Notes

- The monitor is designed for maximum efficiency: default update interval is 3 seconds, but can be set to 5 or 10 seconds for even lower impact.
- All scripts are safe to run and do not require root, except for `powerstat` which may need `sudo` for some metrics.

---

## License

MIT License

---
