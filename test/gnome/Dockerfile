FROM ubuntu:26.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    adwaita-icon-theme dbus-daemon dconf-gsettings-backend fonts-cantarell fonts-noto-color-emoji \
    gnome-shell gnome-shell-extension-appindicator golang-go ca-certificates procps python3-pil resources
RUN useradd --create-home demo
