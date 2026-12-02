package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"peakshift/internal/httpapi"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8090", "HTTP listen address")
	demoPath := flag.String("demo", "data/demo.json", "forecast and scenario JSON file")
	webPath := flag.String("web", "web", "dashboard directory")
	flag.Parse()

	if err := run(*address, *demoPath, *webPath); err != nil {
		slog.Error("PeakShift stopped", "error", err)
		os.Exit(1)
	}
}

func run(address, demoPath, webPath string) error {
	demoFile, err := os.Open(demoPath)
	if err != nil {
		return fmt.Errorf("open demo: %w", err)
	}
	handler, err := httpapi.NewHandler(demoFile, os.DirFS(webPath))
	_ = demoFile.Close()
	if err != nil {
		return fmt.Errorf("load demo %q: %w", demoPath, err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer listener.Close()

	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.Serve(listener)
	}()
	slog.Info("PeakShift is ready", "url", "http://"+listener.Addr().String())
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
