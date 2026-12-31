#!/bin/bash

# usage: packaging/build-deb.sh VERSION [amd64|arm64]
# Builds dist/tiny-menu-bar_VERSION_ARCH.deb.

set -euo pipefail
umask 022 # the files keep these permissions when installed
cd "$(dirname "${BASH_SOURCE[0]}")/.."

VERSION=${1:?usage: $0 VERSION [amd64|arm64]}
ARCH=${2:-amd64}

ROOT=$(mktemp -d)
trap 'rm -rf "$ROOT"' EXIT
chmod 755 "$ROOT"

CGO_ENABLED=0 GOARCH=$ARCH go build -trimpath -ldflags="-s -w" -o "$ROOT/usr/bin/tiny-menu-bar" .
install -D -m 644 packaging/tiny-menu-bar.service "$ROOT/usr/lib/systemd/user/tiny-menu-bar.service"
install -D -m 644 LICENSE "$ROOT/usr/share/doc/tiny-menu-bar/copyright"

mkdir "$ROOT/DEBIAN"
cat > "$ROOT/DEBIAN/control" << CONTROL
Package: tiny-menu-bar
Version: $VERSION
Architecture: $ARCH
Maintainer: Petros Xenofontos <petrosxen12@users.noreply.github.com>
Section: utils
Priority: optional
Installed-Size: $(du -sk "$ROOT/usr" | cut -f1)
Depends: default-dbus-session-bus | dbus-session-bus, systemd
Recommends: gnome-shell-extension-appindicator
Homepage: https://github.com/petrosxen12/tiny_menu_bar
Description: tiny system monitor for the GNOME top bar
 Shows three metrics of your choice, such as CPU, memory, battery and
 temperatures, with more detail in a menu.
CONTROL

cat > "$ROOT/DEBIAN/postinst" << 'SCRIPT'
#!/bin/sh
set -e
# Start at every login, unless this is an upgrade.
if [ "$1" = configure ] && [ -z "$2" ]; then
    systemctl --global enable tiny-menu-bar.service
fi
SCRIPT
cat > "$ROOT/DEBIAN/prerm" << 'SCRIPT'
#!/bin/sh
set -e
if [ "$1" = remove ]; then
    systemctl --global disable tiny-menu-bar.service
fi
SCRIPT
chmod 755 "$ROOT/DEBIAN/postinst" "$ROOT/DEBIAN/prerm"

mkdir -p dist
dpkg-deb --root-owner-group --build "$ROOT" "dist/tiny-menu-bar_${VERSION}_$ARCH.deb"
