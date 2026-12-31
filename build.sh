#!/bin/bash

# Build a small binary and install its systemd user service.

set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

BINARY=tiny-menu-bar
SERVICE=tiny-menu-bar.service

echo "Building $BINARY..."
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$BINARY" .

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
Description=Tiny Menu Bar system monitor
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
