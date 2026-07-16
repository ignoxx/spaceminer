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
	flag.StringVar(&config.MetricsAddress, "metrics", config.MetricsAddress, "server load-metrics URL")
	flag.StringVar(&config.Scenario, "scenario", config.Scenario, "release scenario: colocated_mvp_loop, spread_interest_transitions, actor_network_stress, or endurance_accumulation")
	flag.IntVar(&config.Clients, "clients", config.Clients, "number of independent DevAuth clients")
	flag.DurationVar(&config.Duration, "duration", config.Duration, "bounded scenario duration")
	flag.DurationVar(&config.ConnectTimeout, "connect-timeout", config.ConnectTimeout, "timeout for connecting all clients")
	flag.DurationVar(&config.ActionInterval, "action-interval", config.ActionInterval, "real-protocol action interval per bot")
	flag.DurationVar(&config.PingInterval, "ping-interval", config.PingInterval, "client liveness and RTT sample interval")
	flag.DurationVar(&config.PingTimeout, "ping-timeout", config.PingTimeout, "timeout for one client RTT probe")
	flag.Float64Var(&config.ReconnectFraction, "reconnect-fraction", config.ReconnectFraction, "fraction of bots that reconnect during the run")
	flag.Float64Var(&config.SafeLogoutFraction, "safe-logout-fraction", config.SafeLogoutFraction, "fraction of bots that request safe logout")
	flag.BoolVar(&config.RequireServerPing, "require-server-ping", config.RequireServerPing, "require consumption of a server liveness ping")
	flag.BoolVar(&config.RequireBehaviors, "require-behaviors", config.RequireBehaviors, "fail unless the complete MVP protocol loop is observed")
	flag.StringVar(&config.NetworkProfile, "network-profile", config.NetworkProfile, "recorded named network profile")
	flag.BoolVar(&config.ConditioningApplied, "network-conditioning-applied", config.ConditioningApplied, "confirm that the recorded profile is applied outside the bot")
	flag.BoolVar(&config.RequireLatencyCorrectness, "require-latency-correctness", config.RequireLatencyCorrectness, "fail on movement rewind, stale intent, essential ordering, or bounded-queue violations")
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
