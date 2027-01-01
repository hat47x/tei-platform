package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// stopWait bounds how long a stopping server waits for the requests it accepted.
// shortcut: 10s is provisional, not measured (#6075); raise it once a save is seen to take longer.
const stopWait = 10 * time.Second

// stopOnSignal ends at the first interrupt or SIGTERM. A second one ends the
// process at once, because the default handling is back by then.
func stopOnSignal() (context.Context, context.CancelFunc) {
	stop, release := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(stop, release)
	return stop, release
}

// serveUntilStopped serves until stop ends. It then takes no new connection and
// returns once the accepted requests have been answered, so work in progress
// finishes on the process that started it (#6075). Requests still running after
// wait are cut off and reported: whether they saved is unknown to their callers.
func serveUntilStopped(stop context.Context, server *http.Server, listener net.Listener, wait time.Duration) error {
	drained := make(chan error, 1)
	notStopped := context.AfterFunc(stop, func() {
		limit, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		drained <- server.Shutdown(limit)
	})
	err := server.Serve(listener)
	if notStopped() {
		return err
	}
	// Serve returns as soon as the stop begins; the requests are still running.
	if drainErr := <-drained; drainErr != nil {
		_ = server.Close()
		return fmt.Errorf("WEB_TARGET_STOP_INCOMPLETE: requests were still running after %s; their results are unknown: %w", wait, drainErr)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
