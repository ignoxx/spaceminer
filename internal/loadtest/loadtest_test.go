package loadtest

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/server"
)

func TestRunUsesIndependentProtocolSessionsAndReplicatesAllColocatedPlayers(t *testing.T) {
	app := server.New()
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-app.Ready():
	case <-time.After(time.Second):
		t.Fatal("server did not become ready")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	httpServer := httptest.NewServer(server.NewHTTPHandler(app, logger, protocol.CurrentCompatibilityVersion))
	defer httpServer.Close()
	metricsServer := httptest.NewServer(server.NewMetricsHTTPHandler(app, logger))
	defer metricsServer.Close()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			t.Errorf("close server: %v", err)
		}
	}()

	config := DefaultConfig()
	config.ServerAddress = "ws" + strings.TrimPrefix(httpServer.URL, "http")
	config.MetricsAddress = metricsServer.URL + "/debug/load-metrics"
	config.Clients = 10
	config.Duration = 750 * time.Millisecond
	config.MoveInterval = 100 * time.Millisecond
	config.PingInterval = 100 * time.Millisecond
	config.RequireServerPing = false
	result := Run(context.Background(), config)
	if !result.Passed {
		t.Fatalf("load run failed: %+v", result.Failures)
	}
	if result.ConnectedClients != config.Clients || result.Replication.ClientsSeeingAll != config.Clients {
		t.Fatalf("connection/replication = %+v", result.Replication)
	}
	if result.RTT.Samples == 0 || result.Traffic.InboundMessages.Total == 0 || result.Server.WorldTicks == 0 {
		t.Fatalf("incomplete metrics: %+v", result)
	}
}

func TestExitCodeFailsMachineRun(t *testing.T) {
	if ExitCode(Result{Passed: false}) == 0 || ExitCode(Result{Passed: true}) != 0 {
		t.Fatal("exit code did not reflect result")
	}
}
