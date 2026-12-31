#!/bin/bash

# Build the binary and install a systemd user service that runs it from here.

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
sed "s|^ExecStart=.*|ExecStart=\"$PWD/$BINARY\"|" "packaging/$SERVICE" > "$SERVICE_DIR/$SERVICE"

echo
echo "Service installed. To start it now and at every login:"
echo "  systemctl --user daemon-reload"
echo "  systemctl --user reenable $SERVICE"
echo "  systemctl --user restart $SERVICE"
