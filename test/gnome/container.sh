#!/bin/bash
# Runs as root in the container. Writes a tar file with the results to stdout.
set -euo pipefail
exec 3>&1 >&2
cd /src
CGO_ENABLED=0 go build -o /usr/bin/tiny-menu-bar .

# The simulated laptop. Files are named after their path under /sys/class.
put() { mkdir -p "/sys/class/$(dirname "$1")" && echo "$2" > "/sys/class/$1"; }
put power_supply/BAT1/type Battery
put power_supply/BAT1/status Discharging
put power_supply/BAT1/capacity 78
put power_supply/BAT1/power_now 6400000
put hwmon/hwmon0/name coretemp
put hwmon/hwmon0/temp1_label "Package id 0"
put hwmon/hwmon0/temp1_input 46000
put hwmon/hwmon1/name nvme
put hwmon/hwmon1/temp1_label Composite
put hwmon/hwmon1/temp1_input 39000
put hwmon/hwmon2/name fan
put hwmon/hwmon2/fan1_input 2400
chown -R demo /sys/class/power_supply /sys/class/hwmon

# Without this directory, GNOME does not expect a login manager.
rm -rf /run/systemd/seats
mkdir -p /run/dbus
dbus-daemon --system --fork

mkdir -p /tmp/out
chown demo /tmp/out
HOME=/home/demo setpriv --reuid demo --regid demo --init-groups \
    timeout 240 dbus-run-session -- /src/test/gnome/session.sh > /tmp/out/session.log 2>&1 || true
cp /home/demo/.config/tiny-menu-bar/* /tmp/out/ || true
python3 /src/test/gnome/gif.py /tmp/out || true
tar -C /tmp/out -c . >&3
