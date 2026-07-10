package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ignoxx/spaceminer/internal/foundation"
)

func main() {
	serverAddress := flag.String("server", foundation.DefaultServerAddress, "selected game server WebSocket address")
	flag.Parse()

	if err := (foundation.Endpoint{ServerAddress: *serverAddress}).Validate(); err != nil {
		slog.Error("invalid bot configuration", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	slog.Info("headless bot foundation ready", "address", *serverAddress)
	<-ctx.Done()
	slog.Info("headless bot foundation stopped cleanly")
}
