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
	config.ActionInterval = 100 * time.Millisecond
	config.PingInterval = 100 * time.Millisecond
	config.RequireServerPing = false
	config.RequireBehaviors = false
	config.ReconnectFraction = 0
	config.SafeLogoutFraction = 0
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

func TestDistributionIncludesP99(t *testing.T) {
	value := distribution([]float64{1, 2, 3, 4, 50})
	if value.P50 != 3 || value.P95 != 50 || value.P99 != 50 || value.Max != 50 {
		t.Fatalf("distribution = %+v", value)
	}
}

func TestMVPBehaviorGateRequiresAcceptedResponses(t *testing.T) {
	result := Result{Behaviors: BehaviorResult{MovementCommands: 1, TargetCommands: 1, MiningCommands: 1, ChatCommands: 1, ReconnectAttempts: 1, ReconnectsSucceeded: 1, SafeLogoutCommands: 1, SellCommands: 1}}
	result.requireMVPBehaviors(DefaultConfig())
	if len(result.Failures) == 0 {
		t.Fatal("command-only workload passed without authoritative observations")
	}
}

func TestMVPBehaviorGateRequiresAcceptedSaleAndCorrelatedProgression(t *testing.T) {
	b := BehaviorResult{MovementCommands: 1, TargetCommands: 1, MiningCommands: 1, MiningActiveObserved: 1, ChatCommands: 1, ChatMessagesObserved: 1, ReconnectAttempts: 1, ReconnectsSucceeded: 1, RecoveryObserved: 1, SafeLogoutCommands: 1, SafeLogoutsAccepted: 1, SellCommands: 1, LootOrCargoObserved: 1, ProgressionObserved: 1}
	result := Result{Behaviors: b}
	result.requireMVPBehaviors(DefaultConfig())
	if len(result.Failures) == 0 {
		t.Fatal("rejected sale passed on loot and unrelated progression alone")
	}
	result.Failures = nil
	result.Behaviors.SalesAccepted = 1
	result.Behaviors.ProgressionTransitions = 1
	result.requireMVPBehaviors(DefaultConfig())
	if len(result.Failures) != 0 {
		t.Fatalf("accepted correlated sale failed: %v", result.Failures)
	}
}

func TestResponsivenessGateRejectsTailQueueAndEnduranceGrowth(t *testing.T) {
	result := Result{RTT: Distribution{P95: releaseRTTP95Millis + 1, P99: releaseRTTP99Millis + 1}, Runtime: RuntimeDelta{HeapAllocBytesEnd: releaseHeapGrowth + 1, HeapObjectsEnd: releaseObjectGrowth + 1}}
	result.Server.WorldTickOverruns = 1
	result.Server.WorldTickLatency.P99 = releaseTickP99Millis + 1
	result.Server.SessionOutboundMaxPerSessionDepth = releaseQueueCapacity
	result.requireResponsiveness(Config{Scenario: ScenarioEndurance})
	if len(result.Failures) < 5 {
		t.Fatalf("responsiveness failures = %v", result.Failures)
	}
}
