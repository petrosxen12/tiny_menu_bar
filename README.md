# GNOME CPU & Memory Bar

A minimal, ultra-lightweight system monitor for Linux desktops, designed for maximum battery efficiency. This project provides a GNOME-compatible system tray indicator that displays real-time CPU and memory usage, along with scripts for optimized building and power consumption benchmarking.

---

## Features

- **System Tray Monitor:**
  Displays CPU and memory usage in the GNOME system tray with live updates.
- **Configurable Refresh Interval:**
  Easily change how often stats are updated (1s, 3s, 5s, 10s) from the tray menu.
- **Ultra-Optimized Build:**
  Build script produces a highly optimized, stripped, and optionally compressed binary for minimal resource usage.
- **Power Consumption Benchmarking:**
  Scripted power and CPU usage comparison using `powerstat`, `powerjoular`

---

## Components

### 1. `main.go`, `monitor.go` — System Tray Monitor

- Written in Go, using [`systray`](https://github.com/getlantern/systray) and [`gopsutil`](https://github.com/shirou/gopsutil).
- Shows CPU and memory usage as tray icon text (e.g., `⚡23% 💾45%`).
- The menu shows detailed stats: CPU %, core count, and memory used/total.
- CPU usage is averaged over the time since the previous update.
- Menu options:
  - **Refresh Now:** Manually update stats.
  - **Refresh Interval:** Choose update frequency.
  - **Quit:** Exit the monitor.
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

- Go 1.21+, a C compiler, and GTK/AppIndicator headers (for building):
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
