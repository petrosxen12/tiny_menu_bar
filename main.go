package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/getlantern/systray"

	"github.com/petrosxen12/tiny_menu_bar/internal/metrics"
)

const warmup = 500 * time.Millisecond

func main() {
	log.Println("Starting Tiny Menu Bar...")

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		log.Println("Received shutdown signal, exiting...")
		systray.Quit()
	}()

	stop := make(chan struct{})
	systray.Run(
		func() { onReady(stop) },
		func() {
			close(stop)
			log.Println("Tiny Menu Bar exiting...")
		},
	)
}

func onReady(stop <-chan struct{}) {
	setTitle("Starting...")

	path, err := configPath()
	if err != nil {
		log.Printf("Settings will not be saved: %v", err)
	}
	c := defaultConfig()
	if path != "" {
		if c, err = loadConfig(path); err != nil {
			log.Printf("Using default settings: %v", err)
		}
	}

	available := metrics.Available()
	changes := make(chan func(*config))
	v, refresh := buildMenu(available, changes)

	m := &monitor{
		metrics: available,
		config:  c,
		save: func(c config) error {
			if path == "" {
				return nil
			}
			return saveConfig(path, c)
		},
		view:   v,
		warmup: warmup,
	}
	m.run(stop, refresh, changes)
}
