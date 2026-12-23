#!/bin/bash

# Build a small system monitor binary and install its systemd user service.

set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

BINARY=system-monitor-optimized
SERVICE=system-monitor-toolbar.service

# systray is a cgo wrapper around GTK, so a C compiler and headers are required.
if ! pkg-config --exists gtk+-3.0 ayatana-appindicator3-0.1; then
    echo "Missing build dependencies. On Debian/Ubuntu run:" >&2
    echo "  sudo apt install gcc pkg-config libgtk-3-dev libayatana-appindicator3-dev" >&2
    exit 1
fi

echo "Building $BINARY..."
CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o "$BINARY" .

# Compress binary (optional, for even smaller size)
if command -v upx &> /dev/null; then
    echo "Compressing binary with UPX..."
    upx --best --lzma "$BINARY"
fi

echo "Build complete! Binary size: $(du -h "$BINARY" | cut -f1)"

SERVICE_DIR="$HOME/.config/systemd/user"
mkdir -p "$SERVICE_DIR"

# Restart=on-failure, not always: otherwise "Quit" in the menu is undone by systemd.
cat > "$SERVICE_DIR/$SERVICE" << UNIT
[Unit]
Description=Ultra-Light System Monitor
After=graphical-session.target

[Service]
Type=simple
ExecStart="$PWD/$BINARY"
Restart=on-failure
RestartSec=5
Environment=DISPLAY=:0

[Install]
WantedBy=default.target
UNIT

echo
echo "Systemd service created. To enable auto-start:"
echo "  systemctl --user daemon-reload"
echo "  systemctl --user enable --now $SERVICE"
