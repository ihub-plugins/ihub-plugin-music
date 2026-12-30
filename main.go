package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	kit "ihub-plugin-music/kit"
)

func main() {
	app := NewApp()
	defer app.Close()

	// Ensure immediate audio teardown on SIGINT/SIGTERM even while HTTP requests drain.
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		<-sigCh
		app.Close()
	}()

	// Parent-death watchdog: kill ffplay children before exiting if the host vanishes.
	initialPPID := os.Getppid()
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if initialPPID != 1 && os.Getppid() != initialPPID {
				app.Close()
				os.Exit(0)
			}
		}
	}()

	if err := kit.Run("music", NewHandler(app)); err != nil {
		app.Close()
		os.Exit(1)
	}
	app.Close()
}
