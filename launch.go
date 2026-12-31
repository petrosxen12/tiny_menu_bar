package main

import (
	"log"
	"os"
	"os/exec"
)

// systemMonitors are programs that show what is keeping the computer busy, in
// order of preference.
var systemMonitors = []string{"resources", "gnome-system-monitor", "missioncenter", "plasma-systemmonitor"}

// findSystemMonitor returns the path of an installed system monitor, or "".
func findSystemMonitor() string {
	for _, name := range systemMonitors {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

// openProgram starts a program that keeps running when this one stops.
func openProgram(path, activationToken string) {
	token := "XDG_ACTIVATION_TOKEN=" + activationToken // lets the window take the focus
	cmd := exec.Command(path)
	cmd.Env = append(os.Environ(), token)
	// systemd stops everything a service has started along with the service, so
	// ask it to start the program separately.
	if systemdRun, err := exec.LookPath("systemd-run"); err == nil && os.Getenv("INVOCATION_ID") != "" {
		cmd = exec.Command(systemdRun, "--user", "--collect", "--quiet", "--setenv="+token, path)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("Error opening %s: %v", path, err)
		return
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Printf("Error from %s: %v", path, err)
		}
	}()
}
