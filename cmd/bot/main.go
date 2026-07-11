package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/loadtest"
)

func main() {
	config := loadtest.DefaultConfig()
	flag.StringVar(&config.ServerAddress, "server", foundation.DefaultServerAddress, "selected game server WebSocket address")
	flag.StringVar(&config.MetricsAddress, "metrics", "", "server load-metrics URL; derived from -server when empty")
	flag.IntVar(&config.Clients, "clients", config.Clients, "number of independent DevAuth clients")
	flag.DurationVar(&config.Duration, "duration", config.Duration, "bounded scenario duration")
	flag.DurationVar(&config.ConnectTimeout, "connect-timeout", config.ConnectTimeout, "timeout for connecting all clients")
	flag.DurationVar(&config.MoveInterval, "move-interval", config.MoveInterval, "destination update interval per bot")
	flag.DurationVar(&config.PingInterval, "ping-interval", config.PingInterval, "client liveness and RTT sample interval")
	flag.BoolVar(&config.RequireServerPing, "require-server-ping", config.RequireServerPing, "require consumption of a server liveness ping")
	flag.Parse()

	if err := (foundation.Endpoint{ServerAddress: config.ServerAddress}).Validate(); err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(loadtest.Result{SchemaVersion: 1, Failures: []string{err.Error()}})
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result := loadtest.Run(ctx, config)
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		os.Exit(1)
	}
	os.Exit(loadtest.ExitCode(result))
}
