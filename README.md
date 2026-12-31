# Tiny Menu Bar

A tiny system monitor for the GNOME top bar, in pure Go: one small static binary, with no GTK or C libraries. It is designed to use as little battery as possible.

<img src="docs/settings-demo.gif" alt="Choosing metrics from the tray menu" width="400">

## Features

- **Three metrics at a glance**, such as `⚡23% 💾45% 🌡️45°C`, with more detail in the menu.
- **Your choice of metrics:** CPU, memory, CPU temperature, battery, battery power, SSD temperature, fan speed, network, disk space and load average. Those your hardware does not support are not offered.
- **Warnings** (⚠️) when the battery is at 15% or less, the CPU stays at 95°C or more for 10 seconds, or the disk is 95% full.
- **Light on the battery:** it reads only what it shows or can warn about, and can slow down when unplugged.

## Install

You need Linux with GNOME, systemd and support for tray icons. Ubuntu has it built in; elsewhere, install the [AppIndicator extension](https://extensions.gnome.org/extension/615/appindicator-support/).

On Ubuntu or Debian, download the `.deb` from the [latest release](https://github.com/petrosxen12/tiny_menu_bar/releases/latest) and install it:

```sh
sudo apt install ./tiny-menu-bar_*_amd64.deb
systemctl --user daemon-reload
systemctl --user start tiny-menu-bar.service   # from the next login, it starts by itself
```

Or build it with Go 1.23 or later:

```sh
git clone https://github.com/petrosxen12/tiny_menu_bar.git
cd tiny_menu_bar
./build.sh
systemctl --user daemon-reload
systemctl --user reenable tiny-menu-bar.service
systemctl --user restart tiny-menu-bar.service
```

The service then runs the binary from this folder, so keep it. If [`upx`](https://upx.github.io) is installed, `build.sh` also compresses the binary.

## Use

Click the metrics in the top bar to open the menu:

- **Top Bar: Left / Middle / Right:** the metric at each position, or none.
- **Show in Menu:** the metrics listed in the menu.
- **Refresh Interval:** 1, 3, 5 or 10 seconds, and optionally 10 seconds on battery.
- **Warnings:** on or off.
- **Open System Monitor:** the installed one, such as Resources, to see what is keeping the computer busy.

Your choices are saved in `~/.config/tiny-menu-bar/config.json`.

## Develop

```sh
go run .
go test ./...                   # needs dbus-daemon
test/gnome/run.sh /tmp/result   # clicks through the menu in a real GNOME Shell, in Docker
```

Start commit messages with `feat:`, `fix:` or another [Conventional Commits](https://www.conventionalcommits.org) type. From these, [release-please](https://github.com/googleapis/release-please) keeps a pull request open with the next version and changelog. Merging it publishes a release with `.deb` packages.

To add a metric, write a constructor in `internal/metrics` and add its ID and constructor to the lists in `metrics.go`.

`./power_compare.sh` measures the power and CPU use of the running service with `powerstat` and, if installed, `powerjoular`. Results go to `power_runs/`.

## License

[MIT](LICENSE)
