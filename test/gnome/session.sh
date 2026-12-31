#!/bin/bash
# Runs GNOME Shell and the app in the container, on a private message bus.
export OUT=/tmp/out XDG_RUNTIME_DIR=/tmp/runtime XDG_CURRENT_DESKTOP=GNOME GSETTINGS_BACKEND=keyfile
export WAYLAND_DISPLAY=wayland-9
mkdir -m 700 "$XDG_RUNTIME_DIR"
mkdir -p ~/.local/share/gnome-shell/extensions "$OUT/frames"
cp -r /src/test/gnome/extension ~/.local/share/gnome-shell/extensions/walkthrough@tiny-menu-bar

gsettings set org.gnome.shell enabled-extensions "['ubuntu-appindicators@ubuntu.com', 'walkthrough@tiny-menu-bar']"
gsettings set org.gnome.shell welcome-dialog-last-shown-version 999
gsettings set org.gnome.desktop.interface color-scheme prefer-dark
gsettings set org.gnome.desktop.background picture-options none
gsettings set org.gnome.desktop.background primary-color '#2b2f3a'

start_app() { tiny-menu-bar >> "$OUT/app.log" 2>&1 & app=$!; }
start_app # before the desktop, as can happen at login
gnome-shell --headless --no-x11 --wayland-display "$WAYLAND_DISPLAY" --virtual-monitor 900x940 > "$OUT/shell.log" 2>&1 &
shell=$!

# Follow the walkthrough's instructions until it ends.
handled=0
while sleep 0.3 && kill -0 $shell; do
    mapfile -t signals < <(sed -n 's/^SIGNAL //p' "$OUT/log.txt" 2> /dev/null)
    for signal in "${signals[@]:handled}"; do
        handled=$((handled + 1))
        read -r action file value <<< "$signal"
        case $action in
            restart) kill $app; wait $app; start_app ;;
            put) echo "$value" > "/sys/class/$file" ;;
            remove) rm -r "/sys/class/$file" ;;
        esac
    done
    grep -qE '^(DONE|FAILED)' "$OUT/log.txt" 2> /dev/null && break
done
kill $app $shell
wait
