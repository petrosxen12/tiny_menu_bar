# Tiny Menu Bar

A lightweight system monitor for the GNOME top bar, written in Go and designed to use as little battery as possible.

<img src="docs/settings-demo.gif" alt="Choosing metrics from the tray menu" width="400">

## Features

- **Three metrics at a glance**, such as `⚡23% 💾45% 🌡️45°C`, with more detail in the menu.
- **Your choice of metrics:** CPU, memory, CPU temperature, battery, SSD temperature, fan speed, network, disk space and load average. Only the ones you select are read, and those your hardware does not support are not offered.
- **Adjustable refresh interval:** 1, 3, 5 or 10 seconds.

## Install

You need Linux with GNOME and systemd, support for tray icons (Ubuntu has it built in; elsewhere, install the [AppIndicator extension](https://extensions.gnome.org/extension/615/appindicator-support/)), and Go 1.23 or later.

```sh
sudo apt install gcc pkg-config libgtk-3-dev libayatana-appindicator3-dev
git clone https://github.com/petrosxen12/tiny_menu_bar.git
cd tiny_menu_bar
./build.sh
systemctl --user daemon-reload
systemctl --user enable --now tiny-menu-bar.service
```

This starts the monitor now and at every login. The service runs the binary from this folder, so keep it. If [`upx`](https://upx.github.io) is installed, `build.sh` also compresses the binary.

## Use

Click the metrics in the top bar to open the menu:

- **Top Bar: Left / Middle / Right:** the metric at each position, or none.
- **Menu Metrics:** the metrics listed in the menu.
- **Refresh Interval** and **Refresh Now**.

Your choices are saved in `~/.config/tiny-menu-bar/config.json`.

## Develop

```sh
go run .
go test ./...
```

| Path | Contents |
|------|----------|
| `main.go` | Startup |
| `tray.go`, `title.go` | Menu and top bar label |
| `monitor.go` | Update loop |
| `config.go` | Saved choices |
| `internal/metrics` | One file per metric, independent of GTK |

To add a metric, write a constructor in `internal/metrics` and add its ID and constructor to the lists in `metrics.go`.

`./power_compare.sh` measures the power and CPU use of the running service with `powerstat` and, if installed, `powerjoular`. Results go to `power_runs/`.

## License

[MIT](LICENSE)
