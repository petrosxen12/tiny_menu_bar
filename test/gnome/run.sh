#!/bin/bash

# usage: test/gnome/run.sh OUTPUT_DIR [STEPS_FILE]
# Clicks through the menu in a real GNOME Shell inside a Docker container that
# simulates a laptop. Saves what the menu showed (log.txt) and a demo.gif.

set -euo pipefail
OUTPUT=$(realpath -m "${1:?usage: $0 OUTPUT_DIR [STEPS_FILE]}")
STEPS=$(cat "${2:-$(dirname "${BASH_SOURCE[0]}")/steps.json}")
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

# Files go through pipes, so that this also works if Docker cannot see them.
docker build -q -t tiny-menu-bar-gnome - < test/gnome/Dockerfile > /dev/null
mkdir -p "$OUTPUT"
# AppArmor would block writes to the simulated hardware. The real /sys stays
# read-only.
tar -c --exclude=./.git --exclude=./dist . |
    docker run --rm -i -e STEPS="$STEPS" --security-opt apparmor=unconfined \
        --tmpfs /sys/class/power_supply --tmpfs /sys/class/hwmon \
        tiny-menu-bar-gnome bash -c 'mkdir /src && tar -x --no-same-owner -C /src && /src/test/gnome/container.sh' |
    tar -x -C "$OUTPUT"
cat "$OUTPUT/log.txt"
grep -qx DONE "$OUTPUT/log.txt"
