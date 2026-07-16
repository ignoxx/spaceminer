package loadtest

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/server"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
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

func TestConditionedProfileMustBeExplicitlyApplied(t *testing.T) {
	config := DefaultConfig()
	config.NetworkProfile = "unstable_mobile"
	if err := config.Validate(); err == nil || !strings.Contains(err.Error(), "conditioning layer") {
		t.Fatalf("validation error = %v", err)
	}
	config.ConditioningApplied = true
	if err := config.Validate(); err != nil {
		t.Fatalf("applied profile rejected: %v", err)
	}
}

func TestMovementAndEssentialOrderingAssertionsDetectRewinds(t *testing.T) {
	counters := &behaviorCounters{}
	client := &botClient{
		playerShipID: "ship:one", behaviors: counters,
		sentMovementIntents: map[string]uint64{}, lastMovementTime: map[string]int64{},
	}
	first, second := movement.Point{X: 10}, movement.Point{X: 20}
	fx, fy := movement.Quantize(first)
	sx, sy := movement.Quantize(second)
	client.sentMovementIntents[movementKey(fx, fy)] = 1
	client.sentMovementIntents[movementKey(sx, sy)] = 2
	client.observeMovement(&spaceminerpb.MovementUpdate{ShipId: "ship:one", Destination: &spaceminerpb.QuantizedPoint{X: sx, Y: sy}, ServerTimeMillis: 20})
	client.observeMovement(&spaceminerpb.MovementUpdate{ShipId: "ship:one", Destination: &spaceminerpb.QuantizedPoint{X: fx, Y: fy}, ServerTimeMillis: 10})
	client.observeChatMessage(&spaceminerpb.ChatMessage{Id: 2})
	client.observeChatMessage(&spaceminerpb.ChatMessage{Id: 1})

	result := Result{Behaviors: BehaviorResult{
		MovementCommands: 2, MovementUpdatesObserved: counters.movementUpdates.Load(), NewestMovementIntentsObserved: counters.newestMovementIntents.Load(),
		MovementIntentRewinds: counters.movementIntentRewinds.Load(), MovementTimeRewinds: counters.movementTimeRewinds.Load(),
		ChatCommands: 1, ChatMessagesObserved: 1, ChatOrderViolations: counters.chatOrderViolations.Load(), ReconnectAttempts: 1, ReconnectsSucceeded: 1, RecoveryObserved: 1,
	}}
	result.requireLatencyCorrectness()
	if len(result.Failures) < 3 {
		t.Fatalf("failures = %v", result.Failures)
	}
}

func TestLatencyCorrectnessGateAcceptsOrderedAuthoritativeTraffic(t *testing.T) {
	result := Result{Behaviors: BehaviorResult{
		MovementCommands: 2, MovementUpdatesObserved: 2, NewestMovementIntentsObserved: 2,
		ChatCommands: 1, ChatMessagesObserved: 1, ReconnectAttempts: 1, ReconnectsSucceeded: 1, RecoveryObserved: 1,
	}}
	result.requireLatencyCorrectness()
	if len(result.Failures) != 0 {
		t.Fatalf("failures = %v", result.Failures)
	}
}
