package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ignoxx/spaceminer/internal/server"
)

func main() {
	config := server.DefaultConfig()
	flag.DurationVar(&config.ShutdownTimeout, "shutdown-timeout", config.ShutdownTimeout, "maximum graceful shutdown time")
	flag.StringVar(&config.ListenAddress, "listen", config.ListenAddress, "HTTP address for the game WebSocket")
	flag.Uint64Var(&config.CompatibilityVersion, "compatibility-version", config.CompatibilityVersion, "exact client compatibility version accepted by the server")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := server.Run(ctx, config, slog.Default()); err != nil {
		slog.Error("server stopped with an error", "err", err)
		os.Exit(1)
	}
}
