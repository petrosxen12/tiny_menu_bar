package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
	"github.com/petrosxen12/tiny_menu_bar/internal/tray"
)

const warmup = 500 * time.Millisecond

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		log.Fatalf("Error connecting to the desktop session: %v", err)
	}
	defer conn.Close()

	path, err := configPath()
	if err != nil {
		log.Printf("Settings will not be saved: %v", err)
	}

	log.Println("Starting Tiny Menu Bar...")
	if err := run(ctx, conn, path, metrics.Available(), metrics.OnBattery()); err != nil {
		log.Fatal(err)
	}
	log.Println("Tiny Menu Bar exiting...")
}

// run shows the metrics until ctx is done or the user quits. Without a path,
// settings are not saved. Without a battery, onBattery is nil.
func run(ctx context.Context, conn *dbus.Conn, path string, available []metrics.Metric, onBattery func() bool) error {
	ctx, quit := context.WithCancel(ctx)
	defer quit()

	c := defaultConfig()
	if path != "" {
		var err error
		if c, err = loadConfig(path); err != nil {
			log.Printf("Using defaults for invalid settings: %v", err)
			if backup, err := backUpConfig(path); err != nil {
				log.Printf("Error backing up the settings: %v", err)
			} else {
				log.Printf("The settings are backed up in %s", backup)
			}
		}
	}

	var t *tray.Tray
	menu := newAppMenu(available, onBattery != nil, quit)
	if program := findSystemMonitor(); program != "" {
		menu.addSystemMonitor(func() { openProgram(program, t.ActivationToken()) })
	}
	t, err := tray.New(conn, "tiny-menu-bar", "Tiny Menu Bar", menu.items)
	if err != nil {
		return err
	}
	m := &monitor{
		metrics: available,
		config:  c,
		save: func(c config) error {
			if path == "" {
				return nil
			}
			return saveConfig(path, c)
		},
		view:   trayView{t, menu},
		warmup: warmup,

		onBattery: onBattery,
	}
	m.view.SetTitle("Starting...")
	go m.run(ctx.Done(), menu.refresh, menu.changes)
	return t.Run(ctx)
}
