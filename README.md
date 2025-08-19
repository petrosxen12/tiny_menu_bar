gnome_cpu_mem_bar/README.md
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

### 1. `main.go` — System Tray Monitor

- Written in Go, using [`systray`](https://github.com/getlantern/systray) and [`gopsutil`](https://github.com/shirou/gopsutil).
- Shows CPU and memory usage as tray icon text (e.g., `⚡23% 💾45%`).
- Tooltip provides detailed stats: CPU %, memory used/total, and core count.
- Menu options:
  - **Refresh Now:** Manually update stats.
  - **Refresh Interval:** Choose update frequency.
  - **Quit:** Exit the monitor.
- Designed for minimal CPU usage and battery impact.

#### Run Locally

```sh
go run main.go
```

---

### 2. `build.sh` — Ultra-Optimized Build & Install

- Compiles `main.go` with aggressive optimizations for size and efficiency.
- Strips and optionally compresses the binary with `upx` (if available).
- Outputs: `system-monitor-optimized`
- Sets up a user-level systemd service for auto-start on login.

#### Usage

```sh
chmod +x build.sh
./build.sh
```

- After building, enable and start the service:

```sh
systemctl --user enable system-monitor.service
systemctl --user start system-monitor.service
```

---

### 3. `power_compare.sh` — Power & CPU Usage Benchmarking

- Measures power consumption and CPU usage of the running system monitor service.
- Uses `powerstat` (and optionally `powerjoular`) to log power draw.
- Optionally collects a Go `pprof` CPU profile if available.
- Aggregates results into `power_runs/summary.csv`.

#### Usage

```sh
chmod +x power_compare.sh
./power_compare.sh
```

- Results are saved in the `power_runs/` directory.

---

## Requirements

- Go 1.18+ (for building)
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
