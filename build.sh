#!/bin/bash

# Ultra-optimized build script for maximum battery efficiency

echo "Building ultra-optimized system monitor..."

# Set maximum optimization flags
export CGO_ENABLED=0
export GOOS=linux
export GOARCH=amd64

# Build with ULTRA maximum optimizations
go build \
    -ldflags="-s -w -X main.version=$(date +%Y%m%d) -extldflags '-static'" \
    -trimpath \
    -buildmode=exe \
    -a \
    -installsuffix cgo \
    -tags 'netgo osusergo static_build' \
    -gcflags="-l=4 -B -C" \
    -asmflags="-trimpath" \
    -buildvcs=false \
    -o system-monitor-ultra \
    .

# Strip the binary further (if strip is available)
if command -v strip &> /dev/null; then
    echo "Stripping binary for smaller size..."
    strip -s system-monitor-optimized
fi

# Compress binary (optional, for even smaller size)
if command -v upx &> /dev/null; then
    echo "Compressing binary with UPX..."
    upx --best --lzma system-monitor-optimized
fi

echo "Build complete!"
echo "Binary size: $(du -h system-monitor-optimized | cut -f1)"

# Set up systemd service for auto-start
echo ""
echo "Creating systemd user service for auto-start..."

SERVICE_DIR="$HOME/.config/systemd/user"
mkdir -p "$SERVICE_DIR"

cat > "$SERVICE_DIR/system-monitor-toolbar.service" << EOF
[Unit]
Description=Ultra-Light System Monitor
After=graphical-session.target

[Service]
Type=simple
ExecStart=$(pwd)/system-monitor-optimized
Restart=always
RestartSec=5
Environment=DISPLAY=:0

[Install]
WantedBy=default.target
EOF

echo "Systemd service created. To enable auto-start:"
echo "systemctl --user enable system-monitor-toolbar.service"
echo "systemctl --user start system-monitor-toolbar.service"

echo ""
echo "Build and setup complete!"
echo "The monitor will use minimal CPU and update every 5 seconds for maximum battery efficiency."
