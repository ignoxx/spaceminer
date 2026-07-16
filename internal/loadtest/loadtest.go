// Package loadtest drives independent headless clients through the production
// WebSocket and Protobuf boundary and emits a machine-readable release report.
package loadtest

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/networkprofile"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/server"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

const (
	ScenarioColocated    = "colocated_mvp_loop"
	ScenarioSpread       = "spread_interest_transitions"
	ScenarioActorNetwork = "actor_network_stress"
	ScenarioEndurance    = "endurance_accumulation"
	releaseRTTP95Millis  = 250.0
	releaseRTTP99Millis  = 500.0
	releaseTickP99Millis = 100.0
	releaseQueueCapacity = 512
	releaseHeapGrowth    = 64 << 20
	releaseObjectGrowth  = 200_000
)

var ReleaseScenarios = []string{ScenarioColocated, ScenarioSpread, ScenarioActorNetwork, ScenarioEndurance}

type Config struct {
	ServerAddress             string
	MetricsAddress            string
	Scenario                  string
	Clients                   int
	Duration                  time.Duration
	ConnectTimeout            time.Duration
	ActionInterval            time.Duration
	PingInterval              time.Duration
	PingTimeout               time.Duration
	ReconnectFraction         float64
	SafeLogoutFraction        float64
	RequireServerPing         bool
	RequireBehaviors          bool
	NetworkProfile            string
	ConditioningApplied       bool
	RequireLatencyCorrectness bool
}

func DefaultConfig() Config {
	return Config{
		ServerAddress: "ws://127.0.0.1:8080", MetricsAddress: "http://127.0.0.1:8081/debug/load-metrics",
		Scenario: ScenarioColocated, Clients: 100, Duration: 30 * time.Second, ConnectTimeout: 10 * time.Second,
		ActionInterval: 500 * time.Millisecond, PingInterval: 2 * time.Second, PingTimeout: 5 * time.Second,
		ReconnectFraction: .10, SafeLogoutFraction: .10, RequireServerPing: true, RequireBehaviors: true,
		NetworkProfile: "clean_local", RequireLatencyCorrectness: false,
	}
}

func (c Config) Validate() error {
	if _, err := url.ParseRequestURI(c.ServerAddress); err != nil {
		return fmt.Errorf("invalid server address: %w", err)
	}
	validScenario := false
	for _, scenario := range ReleaseScenarios {
		validScenario = validScenario || c.Scenario == scenario
	}
	if !validScenario {
		return fmt.Errorf("unknown scenario %q", c.Scenario)
	}
	if c.Clients <= 0 || c.Duration <= 0 || c.ConnectTimeout <= 0 || c.ActionInterval <= 0 || c.PingInterval <= 0 || c.PingTimeout <= 0 {
		return fmt.Errorf("clients and all durations must be positive")
	}
	if c.ReconnectFraction < 0 || c.ReconnectFraction > 1 || c.SafeLogoutFraction < 0 || c.SafeLogoutFraction > 1 {
		return fmt.Errorf("reconnect and safe-logout fractions must be between zero and one")
	}
	if _, err := networkprofile.Lookup(c.NetworkProfile); err != nil {
		return err
	}
	if c.NetworkProfile != "clean_local" && !c.ConditioningApplied {
		return fmt.Errorf("network profile %q requires an explicitly applied conditioning layer", c.NetworkProfile)
	}
	return nil
}

type Distribution struct {
	Samples uint64  `json:"samples"`
	Min     float64 `json:"min_millis"`
	Mean    float64 `json:"mean_millis"`
	P50     float64 `json:"p50_millis"`
	P95     float64 `json:"p95_millis"`
	P99     float64 `json:"p99_millis"`
	Max     float64 `json:"max_millis"`
}

type RateSummary struct {
	Total         uint64  `json:"total"`
	PerSecond     float64 `json:"per_second"`
	PerClientMin  float64 `json:"per_client_per_second_min"`
	PerClientMean float64 `json:"per_client_per_second_mean"`
	PerClientMax  float64 `json:"per_client_per_second_max"`
}

type TrafficResult struct {
	InboundBytes     RateSummary `json:"inbound_bytes"`
	InboundMessages  RateSummary `json:"inbound_messages"`
	OutboundBytes    RateSummary `json:"outbound_bytes"`
	OutboundMessages RateSummary `json:"outbound_messages"`
}

type ReplicationResult struct {
	ExpectedPlayers       int    `json:"expected_players"`
	MinimumPlayersSeen    int    `json:"minimum_players_seen"`
	ClientsSeeingAll      int    `json:"clients_seeing_all_players"`
	InterestEntries       uint64 `json:"interest_entries"`
	InterestLeaves        uint64 `json:"interest_leaves"`
	AuthoritativeOnlyNote string `json:"authoritative_only_note"`
}

type BehaviorResult struct {
	MovementCommands              uint64 `json:"movement_commands"`
	TargetCommands                uint64 `json:"target_commands"`
	MiningCommands                uint64 `json:"mining_commands"`
	MiningActiveObserved          uint64 `json:"mining_active_observed"`
	LootOrCargoObserved           uint64 `json:"loot_or_cargo_observed"`
	ChatCommands                  uint64 `json:"chat_commands"`
	ChatMessagesObserved          uint64 `json:"chat_messages_observed"`
	ReconnectAttempts             uint64 `json:"reconnect_attempts"`
	ReconnectsSucceeded           uint64 `json:"reconnects_succeeded"`
	RecoveryObserved              uint64 `json:"recovery_observed"`
	SafeLogoutCommands            uint64 `json:"safe_logout_commands"`
	SafeLogoutsAccepted           uint64 `json:"safe_logouts_accepted"`
	SellCommands                  uint64 `json:"sell_commands"`
	SalesAccepted                 uint64 `json:"sales_accepted"`
	ProgressionObserved           uint64 `json:"progression_observed"`
	ProgressionTransitions        uint64 `json:"authoritative_progression_transitions"`
	MovementUpdatesObserved       uint64 `json:"movement_updates_observed"`
	NewestMovementIntentsObserved uint64 `json:"newest_movement_intents_observed"`
	MovementIntentRewinds         uint64 `json:"movement_intent_rewinds"`
	MovementTimeRewinds           uint64 `json:"movement_time_rewinds"`
	ChatOrderViolations           uint64 `json:"chat_order_violations"`
}

type NetworkProfileResult struct {
	Name                    string  `json:"name"`
	ConditioningApplied     bool    `json:"conditioning_applied"`
	OneWayDelayMillis       float64 `json:"one_way_delay_millis"`
	JitterMillis            float64 `json:"jitter_millis"`
	DelayCorrelationPercent float64 `json:"delay_correlation_percent"`
	LossPercent             float64 `json:"loss_percent"`
	RateKbit                int     `json:"rate_kbit"`
	OutageAfterSeconds      float64 `json:"outage_after_seconds"`
	OutageDurationSeconds   float64 `json:"outage_duration_seconds"`
}

type RuntimeDelta struct {
	HeapAllocBytesStart uint64 `json:"heap_alloc_bytes_start"`
	HeapAllocBytesEnd   uint64 `json:"heap_alloc_bytes_end"`
	HeapObjectsStart    uint64 `json:"heap_objects_start"`
	HeapObjectsEnd      uint64 `json:"heap_objects_end"`
	TotalAllocBytes     uint64 `json:"total_alloc_bytes_delta"`
	GCCount             uint32 `json:"gc_count_delta"`
}

type LivenessResult struct {
	ClientPings         uint64 `json:"client_pings"`
	ServerPingsConsumed uint64 `json:"server_pings_consumed"`
}

type ClientResult struct {
	Identity         string  `json:"identity"`
	PlayersSeen      int     `json:"players_seen"`
	MaxPlayersSeen   int     `json:"max_players_seen"`
	InboundBytes     uint64  `json:"inbound_bytes"`
	InboundMessages  uint64  `json:"inbound_messages"`
	OutboundBytes    uint64  `json:"outbound_bytes"`
	OutboundMessages uint64  `json:"outbound_messages"`
	RTTMeanMillis    float64 `json:"rtt_mean_millis"`
	Error            string  `json:"error,omitempty"`
}

type Result struct {
	SchemaVersion      int                    `json:"schema_version"`
	Scenario           string                 `json:"scenario"`
	NetworkProfile     NetworkProfileResult   `json:"network_profile"`
	StartedAt          time.Time              `json:"started_at"`
	DurationSeconds    float64                `json:"duration_seconds"`
	ConfiguredClients  int                    `json:"configured_clients"`
	ConnectedClients   int                    `json:"connected_clients"`
	ConnectionFailures []string               `json:"connection_failures"`
	Traffic            TrafficResult          `json:"traffic"`
	RTT                Distribution           `json:"rtt"`
	Jitter             Distribution           `json:"jitter"`
	Replication        ReplicationResult      `json:"replication"`
	Behaviors          BehaviorResult         `json:"behaviors"`
	Liveness           LivenessResult         `json:"liveness"`
	Server             server.MetricsSnapshot `json:"server"`
	Runtime            RuntimeDelta           `json:"runtime"`
	Clients            []ClientResult         `json:"clients"`
	Passed             bool                   `json:"passed"`
	Failures           []string               `json:"failures,omitempty"`
}

type asteroidTarget struct {
	id       string
	position movement.Point
}

type behaviorCounters struct {
	movement, target, mining, miningActive, lootCargo, chat, chatObserved                atomic.Uint64
	reconnectAttempts, reconnectSuccess, recovery                                        atomic.Uint64
	safeCommands, safeAccepted, sell, salesAccepted, progression, progressionTransitions atomic.Uint64
	interestEntries, interestLeaves                                                      atomic.Uint64
	movementUpdates, newestMovementIntents, movementIntentRewinds, movementTimeRewinds   atomic.Uint64
	chatOrderViolations                                                                  atomic.Uint64
}

type botClient struct {
	identity                                   string
	index                                      int
	conn                                       *websocket.Conn
	stateMu                                    sync.Mutex
	entities                                   map[string]struct{}
	asteroids                                  map[string]asteroidTarget
	maxEntities                                int
	inBytes, inMessages, outBytes, outMessages atomic.Uint64
	clientPings, serverPings                   atomic.Uint64
	rttMu                                      sync.Mutex
	rtts, jitter                               []float64
	errMu                                      sync.Mutex
	err                                        error
	reconnecting                               atomic.Bool
	safeAccepted                               atomic.Bool
	progressionCredits, progressionScore       uint64
	playerShipID                               string
	nextMovementIntent, highestObservedIntent  uint64
	sentMovementIntents                        map[string]uint64
	lastMovementTime                           map[string]int64
	lastChatMessageID                          uint64
	behaviors                                  *behaviorCounters
}

func Run(ctx context.Context, config Config) Result {
	started := time.Now()
	result := Result{SchemaVersion: 3, Scenario: config.Scenario, StartedAt: started, ConfiguredClients: config.Clients}
	if err := config.Validate(); err != nil {
		result.Failures = []string{err.Error()}
		return result
	}
	profile, _ := networkprofile.Lookup(config.NetworkProfile)
	result.NetworkProfile = NetworkProfileResult{
		Name: profile.Name, ConditioningApplied: config.ConditioningApplied,
		OneWayDelayMillis: float64(profile.Delay) / float64(time.Millisecond), JitterMillis: float64(profile.Jitter) / float64(time.Millisecond),
		DelayCorrelationPercent: profile.DelayCorrelationPercent, LossPercent: profile.LossPercent, RateKbit: profile.RateKbit,
		OutageAfterSeconds: profile.OutageAfter.Seconds(), OutageDurationSeconds: profile.OutageDuration.Seconds(),
	}
	metricsAddress, err := resolveMetricsAddress(config)
	if err != nil {
		result.Failures = []string{err.Error()}
		return result
	}
	var before server.MetricsSnapshot
	metricsCtx, cancelMetrics := context.WithTimeout(ctx, 2*time.Second)
	_ = fetchMetrics(metricsCtx, metricsAddress, &before)
	cancelMetrics()
	result.Runtime = RuntimeDelta{HeapAllocBytesStart: before.HeapAllocBytes, HeapObjectsStart: before.HeapObjects}

	behaviors := &behaviorCounters{}
	clients := make([]*botClient, config.Clients)
	connectErrors := make([]error, config.Clients)
	var connectWG sync.WaitGroup
	for i := range clients {
		connectWG.Add(1)
		go func(index int) {
			defer connectWG.Done()
			client := &botClient{
				identity: fmt.Sprintf("load-%03d", index), index: index, entities: make(map[string]struct{}), asteroids: make(map[string]asteroidTarget), behaviors: behaviors,
				sentMovementIntents: make(map[string]uint64), lastMovementTime: make(map[string]int64),
			}
			connectCtx, cancel := context.WithTimeout(ctx, config.ConnectTimeout)
			defer cancel()
			if err := client.connect(connectCtx, config.ServerAddress); err != nil {
				connectErrors[index] = err
				return
			}
			clients[index] = client
		}(i)
	}
	connectWG.Wait()

	active := make([]*botClient, 0, config.Clients)
	for i, client := range clients {
		if connectErrors[i] != nil {
			result.ConnectionFailures = append(result.ConnectionFailures, fmt.Sprintf("load-%03d: %v", i, connectErrors[i]))
			continue
		}
		active = append(active, client)
	}
	result.ConnectedClients = len(active)

	runCtx, cancelRun := context.WithTimeout(ctx, config.Duration)
	var runWG sync.WaitGroup
	for _, client := range active {
		runWG.Add(1)
		go func(c *botClient) { defer runWG.Done(); c.run(runCtx, config) }(client)
	}
	<-runCtx.Done()
	cancelRun()
	runWG.Wait()
	for _, client := range active {
		client.close()
	}
	metricsCtx, cancelMetrics = context.WithTimeout(context.Background(), 2*time.Second)
	metricsErr := fetchMetrics(metricsCtx, metricsAddress, &result.Server)
	cancelMetrics()
	result.DurationSeconds = time.Since(started).Seconds()
	result.Runtime.HeapAllocBytesEnd = result.Server.HeapAllocBytes
	result.Runtime.HeapObjectsEnd = result.Server.HeapObjects
	result.Runtime.TotalAllocBytes = saturatingDelta(result.Server.TotalAllocBytes, before.TotalAllocBytes)
	result.Runtime.GCCount = uint32(saturatingDelta(uint64(result.Server.GCCount), uint64(before.GCCount)))
	result.summarize(active, config, behaviors, metricsErr)
	return result
}

func (c *botClient) connect(ctx context.Context, address string) error {
	c.stateMu.Lock()
	c.lastChatMessageID = 0
	c.stateMu.Unlock()
	options := &websocket.DialOptions{OnPingReceived: func(context.Context, []byte) bool { c.serverPings.Add(1); return true }}
	connection, _, err := websocket.Dial(ctx, address, options)
	if err != nil {
		return fmt.Errorf("dial: %w", err)
	}
	c.conn = connection
	hello, err := protocol.MarshalClientHello(protocol.CurrentCompatibilityVersion)
	if err != nil {
		c.close()
		return err
	}
	auth, err := protocol.MarshalDevAuth(c.identity)
	if err != nil {
		c.close()
		return err
	}
	for _, payload := range [][]byte{hello, auth} {
		if err := c.write(ctx, payload); err != nil {
			c.close()
			return err
		}
	}
	for {
		messageType, data, err := connection.Read(ctx)
		if err != nil {
			c.close()
			return fmt.Errorf("read initial state: %w", err)
		}
		c.recordInbound(data)
		if messageType != websocket.MessageBinary {
			c.close()
			return fmt.Errorf("server sent non-binary message")
		}
		envelope, err := protocol.UnmarshalServer(data)
		if err != nil {
			c.close()
			return err
		}
		c.observe(envelope)
		if rejection := envelope.GetHandshakeRejected(); rejection != nil {
			c.close()
			return fmt.Errorf("handshake rejected: %s", rejection.Reason)
		}
		if envelope.GetInputEnabled() != nil {
			return nil
		}
	}
}

func (c *botClient) run(ctx context.Context, config Config) {
	readDone := c.startReader(ctx, c.conn)
	actionOffset := time.Duration(c.index) * config.ActionInterval / time.Duration(max(1, config.Clients))
	pingOffset := time.Duration(c.index) * config.PingInterval / time.Duration(max(1, config.Clients))
	actions := time.NewTimer(config.ActionInterval + actionOffset)
	pings := time.NewTimer(config.PingInterval + pingOffset)
	defer actions.Stop()
	defer pings.Stop()
	step := 0
	reconnected := false
	started := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-actions.C:
			actions.Reset(config.ActionInterval)
			safeCohort := c.inFraction(config.SafeLogoutFraction, config.Clients)
			if !reconnected && safeCohort && step > 0 && !c.safeAccepted.Load() {
				step++
				continue
			}
			if !reconnected && safeCohort && step > 0 && c.safeAccepted.Load() {
				var reconnectErr error
				readDone, reconnectErr = c.reconnect(ctx, config, readDone)
				if reconnectErr != nil {
					c.setError(reconnectErr)
					return
				}
				reconnected = true
			}
			if !reconnected && c.shouldReconnect(config) && time.Since(started) >= config.Duration/2 {
				var reconnectErr error
				readDone, reconnectErr = c.reconnect(ctx, config, readDone)
				if reconnectErr != nil {
					c.setError(reconnectErr)
					return
				}
				reconnected = true
			}
			if err := c.act(ctx, config, step); err != nil {
				if ctx.Err() == nil {
					c.setError(err)
				}
				return
			}
			step++
		case <-pings.C:
			pings.Reset(config.PingInterval)
			if !reconnected && c.inFraction(config.SafeLogoutFraction, config.Clients) {
				continue
			}
			if err := c.ping(ctx, config.PingTimeout); err != nil {
				if ctx.Err() == nil {
					c.setError(err)
				}
				return
			}
		}
	}
}

func (c *botClient) reconnect(ctx context.Context, config Config, readDone <-chan struct{}) (<-chan struct{}, error) {
	c.behaviors.reconnectAttempts.Add(1)
	c.close()
	select {
	case <-readDone:
	case <-time.After(time.Second):
	}
	reconnectCtx, cancel := context.WithTimeout(ctx, config.ConnectTimeout)
	defer cancel()
	c.reconnecting.Store(true)
	if err := c.connect(reconnectCtx, config.ServerAddress); err != nil {
		return nil, fmt.Errorf("reconnect: %w", err)
	}
	c.behaviors.reconnectSuccess.Add(1)
	return c.startReader(ctx, c.conn), nil
}

func (c *botClient) startReader(ctx context.Context, connection *websocket.Conn) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			messageType, data, err := connection.Read(ctx)
			if err != nil {
				return
			}
			c.recordInbound(data)
			if messageType != websocket.MessageBinary {
				c.setError(fmt.Errorf("server sent non-binary message"))
				return
			}
			envelope, err := protocol.UnmarshalServer(data)
			if err != nil {
				c.setError(err)
				return
			}
			c.observe(envelope)
		}
	}()
	return done
}

func (c *botClient) act(ctx context.Context, config Config, step int) error {
	if step == 0 && c.inFraction(config.SafeLogoutFraction, config.Clients) {
		payload, err := protocol.MarshalSafeLogout()
		if err != nil {
			return err
		}
		c.behaviors.safeCommands.Add(1)
		return c.write(ctx, payload)
	}
	var payload []byte
	var err error
	switch step % 10 {
	case 0:
		return c.sendMoveTo(ctx, c.destination(config, step))
	case 1:
		target := c.target()
		if target.id == "" {
			return nil
		}
		payload, err = protocol.MarshalSelectTarget(target.id)
		c.behaviors.target.Add(1)
	case 2:
		payload, err = protocol.MarshalStartMining()
		c.behaviors.mining.Add(1)
	case 3:
		if c.index%20 != 0 {
			return nil
		}
		payload, err = protocol.MarshalPublishChat(fmt.Sprintf("load %03d step %d", c.index, step))
		c.behaviors.chat.Add(1)
	case 4:
		payload, err = protocol.MarshalStopMining()
		c.behaviors.mining.Add(1)
	case 5:
		if config.Scenario == ScenarioSpread {
			return nil
		}
		return c.sendMoveTo(ctx, movement.Point{})
	case 6:
		return nil
	case 7:
		return nil
	case 8:
		payload, err = protocol.MarshalSellCargo()
		c.behaviors.sell.Add(1)
	case 9:
		if config.Scenario == ScenarioSpread {
			return nil
		}
		return c.sendMoveTo(ctx, c.destination(config, step+17))
	}
	if err != nil {
		return err
	}
	if payload == nil {
		return nil
	}
	if err := c.write(ctx, payload); err != nil {
		return fmt.Errorf("write action: %w", err)
	}
	return nil
}

func (c *botClient) sendMoveTo(ctx context.Context, destination movement.Point) error {
	payload, err := protocol.MarshalMoveTo(destination)
	if err != nil {
		return err
	}
	x, y := movement.Quantize(destination)
	c.stateMu.Lock()
	c.nextMovementIntent++
	c.sentMovementIntents[movementKey(x, y)] = c.nextMovementIntent
	c.stateMu.Unlock()
	c.behaviors.movement.Add(1)
	if err := c.write(ctx, payload); err != nil {
		return fmt.Errorf("write movement action: %w", err)
	}
	return nil
}

func (c *botClient) destination(config Config, step int) movement.Point {
	angle := float64((c.index*137+step*29)%360) * math.Pi / 180
	radius := 140.0
	switch config.Scenario {
	case ScenarioSpread:
		radius = 2400 + float64(c.index%5)*300
	case ScenarioActorNetwork:
		radius = 850 + float64((c.index+step)%4)*120
	case ScenarioEndurance:
		radius = 450 + float64((c.index+step)%8)*80
	}
	return movement.Point{X: math.Cos(angle) * radius, Y: math.Sin(angle) * radius}
}

func (c *botClient) target() asteroidTarget {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	bestDistance := math.Inf(1)
	var best asteroidTarget
	for _, target := range c.asteroids {
		distance := math.Hypot(target.position.X, target.position.Y)
		if distance < bestDistance {
			best, bestDistance = target, distance
		}
	}
	return best
}

func (c *botClient) shouldReconnect(config Config) bool {
	if config.ReconnectFraction <= 0 {
		return false
	}
	return float64(c.index)/float64(max(1, config.Clients)) >= 1-config.ReconnectFraction
}
func (c *botClient) inFraction(fraction float64, clients int) bool {
	if fraction <= 0 {
		return false
	}
	return float64(c.index)/float64(max(1, clients)) < fraction
}

func (c *botClient) ping(ctx context.Context, timeout time.Duration) error {
	started := time.Now()
	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	err := c.conn.Ping(pingCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("liveness ping: %w", err)
	}
	c.clientPings.Add(1)
	value := float64(time.Since(started)) / float64(time.Millisecond)
	c.rttMu.Lock()
	if len(c.rtts) > 0 {
		c.jitter = append(c.jitter, math.Abs(value-c.rtts[len(c.rtts)-1]))
	}
	c.rtts = append(c.rtts, value)
	c.rttMu.Unlock()
	return nil
}

func (c *botClient) write(ctx context.Context, payload []byte) error {
	if err := c.conn.Write(ctx, websocket.MessageBinary, payload); err != nil {
		return err
	}
	c.outMessages.Add(1)
	c.outBytes.Add(uint64(len(payload)))
	return nil
}

func (c *botClient) recordInbound(data []byte) { c.inMessages.Add(1); c.inBytes.Add(uint64(len(data))) }

func (c *botClient) observe(envelope *spaceminerpb.ServerEnvelope) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	add := func(id string) {
		if id == "" {
			return
		}
		if _, exists := c.entities[id]; !exists {
			c.behaviors.interestEntries.Add(1)
		}
		c.entities[id] = struct{}{}
	}
	if world := envelope.GetWorld(); world != nil {
		c.playerShipID = world.PlayerShipId
	}
	if update := envelope.GetMovement(); update != nil {
		add(update.ShipId)
		c.observeMovement(update)
	}
	if snapshot := envelope.GetInterestSnapshot(); snapshot != nil {
		if c.reconnecting.CompareAndSwap(true, false) {
			c.behaviors.recovery.Add(1)
		}
		for _, update := range snapshot.Entities {
			add(update.ShipId)
			c.observeMovement(update)
		}
		for _, asteroid := range snapshot.Asteroids {
			c.observeAsteroid(asteroid)
		}
	}
	if recovery := envelope.GetRecoverySnapshot(); recovery != nil && recovery.Interest != nil {
		for _, update := range recovery.Interest.Entities {
			add(update.ShipId)
			c.observeMovement(update)
		}
	}
	if asteroid := envelope.GetAsteroid(); asteroid != nil {
		c.observeAsteroid(asteroid)
	}
	if left := envelope.GetEntityLeft(); left != nil {
		if _, exists := c.entities[left.EntityId]; exists {
			c.behaviors.interestLeaves.Add(1)
		}
		delete(c.entities, left.EntityId)
		delete(c.asteroids, left.EntityId)
	}
	if mining := envelope.GetPlayerMining(); mining != nil && mining.MiningActive {
		c.behaviors.miningActive.Add(1)
	}
	if envelope.GetLoot() != nil {
		c.behaviors.lootCargo.Add(1)
	}
	if cargo := envelope.GetCargo(); cargo != nil && cargo.Used > 0 {
		c.behaviors.lootCargo.Add(1)
	}
	if history := envelope.GetChatHistory(); history != nil {
		for _, message := range history.Messages {
			c.observeChatMessage(message)
		}
	}
	if message := envelope.GetChatMessage(); message != nil {
		c.observeChatMessage(message)
		c.behaviors.chatObserved.Add(1)
	}
	if value := envelope.GetSafeLogoutResult(); value != nil && value.Accepted {
		c.behaviors.safeAccepted.Add(1)
		c.safeAccepted.Store(true)
	}
	if envelope.GetRecoverySnapshot() != nil || envelope.GetRecoveryStarted() != nil {
		c.behaviors.recovery.Add(1)
	}
	if sale := envelope.GetSaleResult(); sale != nil && sale.Accepted {
		c.behaviors.salesAccepted.Add(1)
		if sale.CreditsEarned > 0 && sale.Credits == c.progressionCredits && sale.LifetimeScore == c.progressionScore {
			c.behaviors.progressionTransitions.Add(1)
		}
	}
	if progression := envelope.GetProgression(); progression != nil && (progression.Credits > 0 || progression.LifetimeScore > 0) {
		c.behaviors.progression.Add(1)
		c.progressionCredits, c.progressionScore = progression.Credits, progression.LifetimeScore
	}
	if len(c.entities) > c.maxEntities {
		c.maxEntities = len(c.entities)
	}
}

func (c *botClient) observeMovement(update *spaceminerpb.MovementUpdate) {
	if update == nil {
		return
	}
	c.behaviors.movementUpdates.Add(1)
	if previous, exists := c.lastMovementTime[update.ShipId]; exists && update.ServerTimeMillis < previous {
		c.behaviors.movementTimeRewinds.Add(1)
	}
	if update.ServerTimeMillis > c.lastMovementTime[update.ShipId] {
		c.lastMovementTime[update.ShipId] = update.ServerTimeMillis
	}
	if update.ShipId != c.playerShipID || update.Destination == nil {
		return
	}
	ordinal, exists := c.sentMovementIntents[movementKey(update.Destination.X, update.Destination.Y)]
	if !exists {
		return
	}
	if ordinal < c.highestObservedIntent {
		c.behaviors.movementIntentRewinds.Add(1)
		return
	}
	if ordinal > c.highestObservedIntent {
		c.highestObservedIntent = ordinal
		c.behaviors.newestMovementIntents.Add(1)
	}
}

func (c *botClient) observeChatMessage(message *spaceminerpb.ChatMessage) {
	if message == nil {
		return
	}
	if c.lastChatMessageID > 0 && message.Id <= c.lastChatMessageID {
		c.behaviors.chatOrderViolations.Add(1)
	}
	if message.Id > c.lastChatMessageID {
		c.lastChatMessageID = message.Id
	}
}

func movementKey(x, y int32) string { return fmt.Sprintf("%d:%d", x, y) }

func (c *botClient) observeAsteroid(value *spaceminerpb.AsteroidState) {
	if value == nil || value.Position == nil {
		return
	}
	c.asteroids[value.AsteroidId] = asteroidTarget{id: value.AsteroidId, position: movement.Dequantize(value.Position.X, value.Position.Y)}
}

func (c *botClient) close() {
	if c.conn != nil {
		_ = c.conn.CloseNow()
	}
}
func (c *botClient) setError(err error) {
	c.errMu.Lock()
	if c.err == nil {
		c.err = err
	}
	c.errMu.Unlock()
}

func (r *Result) summarize(clients []*botClient, config Config, b *behaviorCounters, metricsErr error) {
	seconds := config.Duration.Seconds()
	var inBytes, inMessages, outBytes, outMessages, pings, serverPings uint64
	byteRates, messageRates, outByteRates, outMessageRates := make([]float64, 0, len(clients)), make([]float64, 0, len(clients)), make([]float64, 0, len(clients)), make([]float64, 0, len(clients))
	allRTT, allJitter := make([]float64, 0), make([]float64, 0)
	minimumSeen := config.Clients
	for _, client := range clients {
		client.stateMu.Lock()
		seen, maxSeen := len(client.entities), client.maxEntities
		client.stateMu.Unlock()
		client.rttMu.Lock()
		rtts, jitter := append([]float64(nil), client.rtts...), append([]float64(nil), client.jitter...)
		client.rttMu.Unlock()
		client.errMu.Lock()
		runErr := client.err
		client.errMu.Unlock()
		ib, im, ob, om := client.inBytes.Load(), client.inMessages.Load(), client.outBytes.Load(), client.outMessages.Load()
		inBytes += ib
		inMessages += im
		outBytes += ob
		outMessages += om
		pings += client.clientPings.Load()
		serverPings += client.serverPings.Load()
		byteRates = append(byteRates, float64(ib)/seconds)
		messageRates = append(messageRates, float64(im)/seconds)
		outByteRates = append(outByteRates, float64(ob)/seconds)
		outMessageRates = append(outMessageRates, float64(om)/seconds)
		allRTT = append(allRTT, rtts...)
		allJitter = append(allJitter, jitter...)
		if maxSeen < minimumSeen {
			minimumSeen = maxSeen
		}
		if maxSeen >= config.Clients {
			r.Replication.ClientsSeeingAll++
		}
		value := ClientResult{Identity: client.identity, PlayersSeen: seen, MaxPlayersSeen: maxSeen, InboundBytes: ib, InboundMessages: im, OutboundBytes: ob, OutboundMessages: om, RTTMeanMillis: mean(rtts)}
		if runErr != nil {
			value.Error = runErr.Error()
			r.Failures = append(r.Failures, client.identity+": "+runErr.Error())
		}
		r.Clients = append(r.Clients, value)
	}
	if len(clients) == 0 {
		minimumSeen = 0
	}
	r.Replication.ExpectedPlayers = config.Clients
	r.Replication.MinimumPlayersSeen = minimumSeen
	r.Replication.InterestEntries = b.interestEntries.Load()
	r.Replication.InterestLeaves = b.interestLeaves.Load()
	r.Replication.AuthoritativeOnlyNote = "counts come only from real server movement/interest envelopes; bots do not inject render fixtures"
	r.Traffic = TrafficResult{InboundBytes: rateSummary(inBytes, seconds, byteRates), InboundMessages: rateSummary(inMessages, seconds, messageRates), OutboundBytes: rateSummary(outBytes, seconds, outByteRates), OutboundMessages: rateSummary(outMessages, seconds, outMessageRates)}
	r.RTT, r.Jitter = distribution(allRTT), distribution(allJitter)
	r.Liveness = LivenessResult{ClientPings: pings, ServerPingsConsumed: serverPings}
	r.Behaviors = BehaviorResult{
		MovementCommands: b.movement.Load(), TargetCommands: b.target.Load(), MiningCommands: b.mining.Load(), MiningActiveObserved: b.miningActive.Load(),
		LootOrCargoObserved: b.lootCargo.Load(), ChatCommands: b.chat.Load(), ChatMessagesObserved: b.chatObserved.Load(),
		ReconnectAttempts: b.reconnectAttempts.Load(), ReconnectsSucceeded: b.reconnectSuccess.Load(), RecoveryObserved: b.recovery.Load(),
		SafeLogoutCommands: b.safeCommands.Load(), SafeLogoutsAccepted: b.safeAccepted.Load(), SellCommands: b.sell.Load(), SalesAccepted: b.salesAccepted.Load(),
		ProgressionObserved: b.progression.Load(), ProgressionTransitions: b.progressionTransitions.Load(),
		MovementUpdatesObserved: b.movementUpdates.Load(), NewestMovementIntentsObserved: b.newestMovementIntents.Load(),
		MovementIntentRewinds: b.movementIntentRewinds.Load(), MovementTimeRewinds: b.movementTimeRewinds.Load(), ChatOrderViolations: b.chatOrderViolations.Load(),
	}
	if len(r.ConnectionFailures) > 0 {
		r.Failures = append(r.Failures, "one or more DevAuth sessions failed to connect")
	}
	if config.Scenario == ScenarioColocated && r.Replication.ClientsSeeingAll != config.Clients {
		r.Failures = append(r.Failures, "not every client replicated all colocated authoritative players")
	}
	if inMessages == 0 || pings == 0 {
		r.Failures = append(r.Failures, "clients did not consume inbound traffic and liveness responses")
	}
	if config.RequireServerPing && serverPings == 0 {
		r.Failures = append(r.Failures, "clients did not consume a server liveness ping")
	}
	if metricsErr != nil {
		r.Failures = append(r.Failures, metricsErr.Error())
	}
	if r.Server.DroppedEssentialMessages > 0 {
		r.Failures = append(r.Failures, "server dropped essential outbound messages")
	}
	r.requireResponsiveness(config)
	if config.RequireBehaviors {
		r.requireMVPBehaviors(config)
	}
	if config.RequireLatencyCorrectness {
		r.requireLatencyCorrectness()
	}
	r.Passed = len(r.Failures) == 0
}

func (r *Result) requireResponsiveness(config Config) {
	require := func(ok bool, message string) {
		if !ok {
			r.Failures = append(r.Failures, message)
		}
	}
	require(r.Server.WorldTickOverruns == 0, "world tick overrun budget exceeded")
	require(r.Server.WorldTickLatency.P99 <= releaseTickP99Millis, fmt.Sprintf("world tick p99 %.2f ms exceeds %.2f ms budget", r.Server.WorldTickLatency.P99, releaseTickP99Millis))
	if config.NetworkProfile == "" || config.NetworkProfile == "clean_local" {
		require(r.RTT.P95 <= releaseRTTP95Millis && r.RTT.P99 <= releaseRTTP99Millis, fmt.Sprintf("RTT tail p95/p99 %.2f/%.2f ms exceeds %.2f/%.2f ms budget", r.RTT.P95, r.RTT.P99, releaseRTTP95Millis, releaseRTTP99Millis))
	}
	require(r.Server.SessionOutboundMaxPerSessionDepth < releaseQueueCapacity, "a session outbound queue reached its bounded capacity")
	require(r.Server.WorldMailboxCurrentDepth >= 0, "world mailbox accounting became negative")
	if config.Scenario == ScenarioEndurance {
		heapGrowth := saturatingDelta(r.Runtime.HeapAllocBytesEnd, r.Runtime.HeapAllocBytesStart)
		objectGrowth := saturatingDelta(r.Runtime.HeapObjectsEnd, r.Runtime.HeapObjectsStart)
		require(heapGrowth <= releaseHeapGrowth, fmt.Sprintf("endurance heap grew %d bytes; budget is %d", heapGrowth, releaseHeapGrowth))
		require(objectGrowth <= releaseObjectGrowth, fmt.Sprintf("endurance heap objects grew %d; budget is %d", objectGrowth, releaseObjectGrowth))
	}
}

func (r *Result) requireLatencyCorrectness() {
	b := r.Behaviors
	require := func(ok bool, message string) {
		if !ok {
			r.Failures = append(r.Failures, message)
		}
	}
	require(b.MovementCommands > 1, "network profile did not send multiple movement intents")
	require(b.MovementUpdatesObserved > 0, "no authoritative movement updates were observed")
	require(b.NewestMovementIntentsObserved > 0, "no newer local movement intent became authoritative")
	require(b.MovementIntentRewinds == 0, fmt.Sprintf("observed %d authoritative movement intent rewinds", b.MovementIntentRewinds))
	require(b.MovementTimeRewinds == 0, fmt.Sprintf("observed %d authoritative movement time rewinds", b.MovementTimeRewinds))
	require(b.ChatCommands > 0 && b.ChatMessagesObserved > 0, "network profile did not send and observe an essential chat event")
	require(b.ChatOrderViolations == 0, fmt.Sprintf("observed %d essential chat ordering violations", b.ChatOrderViolations))
	require(b.ReconnectAttempts > 0 && b.ReconnectsSucceeded == b.ReconnectAttempts && b.RecoveryObserved > 0, "network profile did not complete reconnect recovery")
	require(r.Server.DroppedEssentialMessages == 0, "server dropped essential messages under network conditioning")
	require(r.Server.SessionOutboundMaxPerSessionDepth < releaseQueueCapacity, "network conditioning exhausted a bounded session queue")
}

func (r *Result) requireMVPBehaviors(config Config) {
	b := r.Behaviors
	require := func(ok bool, message string) {
		if !ok {
			r.Failures = append(r.Failures, message)
		}
	}
	require(b.MovementCommands > 0, "movement path was not exercised")
	require(b.TargetCommands > 0 && b.MiningCommands > 0 && b.MiningActiveObserved > 0, "mining path was not accepted and observed")
	require(b.ChatCommands > 0 && b.ChatMessagesObserved > 0, "chat path was not accepted and observed")
	require(b.ReconnectAttempts > 0 && b.ReconnectsSucceeded == b.ReconnectAttempts, "reconnect path was not completed")
	require(b.RecoveryObserved > 0, "reconnect did not provide a current authoritative interest snapshot")
	require(b.SafeLogoutCommands > 0 && b.SafeLogoutsAccepted > 0, "safe logout path was not accepted")
	require(b.SellCommands > 0 && b.SalesAccepted > 0 && b.ProgressionTransitions > 0, "accepted sale and correlated authoritative credits/lifetime-score progression were not observed")
	if config.Scenario == ScenarioSpread {
		require(r.Replication.InterestLeaves > 0, "spread scenario produced no interest leave transitions")
	}
}

func rateSummary(total uint64, seconds float64, rates []float64) RateSummary {
	value := RateSummary{Total: total, PerSecond: float64(total) / seconds}
	if len(rates) == 0 {
		return value
	}
	value.PerClientMin, value.PerClientMax = rates[0], rates[0]
	for _, rate := range rates {
		value.PerClientMean += rate
		value.PerClientMin = min(value.PerClientMin, rate)
		value.PerClientMax = max(value.PerClientMax, rate)
	}
	value.PerClientMean /= float64(len(rates))
	return value
}

func distribution(values []float64) Distribution {
	result := Distribution{Samples: uint64(len(values))}
	if len(values) == 0 {
		return result
	}
	sort.Float64s(values)
	result.Min, result.Max, result.Mean = values[0], values[len(values)-1], mean(values)
	result.P50, result.P95, result.P99 = percentile(values, .50), percentile(values, .95), percentile(values, .99)
	return result
}

func percentile(sorted []float64, p float64) float64 {
	index := int(math.Ceil(float64(len(sorted))*p)) - 1
	return sorted[max(0, index)]
}
func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}
func saturatingDelta(after, before uint64) uint64 {
	if after < before {
		return 0
	}
	return after - before
}

func resolveMetricsAddress(config Config) (string, error) {
	if config.MetricsAddress != "" {
		return config.MetricsAddress, nil
	}
	parsed, err := url.Parse(config.ServerAddress)
	if err != nil {
		return "", err
	}
	switch parsed.Scheme {
	case "ws":
		parsed.Scheme = "http"
	case "wss":
		parsed.Scheme = "https"
	default:
		return "", fmt.Errorf("server address must use ws or wss")
	}
	parsed.Path, parsed.RawQuery, parsed.Fragment = "/debug/load-metrics", "", ""
	return parsed.String(), nil
}

func fetchMetrics(ctx context.Context, address string, target *server.MetricsSnapshot) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("fetch server metrics: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch server metrics: status %s", response.Status)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode server metrics: %w", err)
	}
	return nil
}

func ExitCode(result Result) int {
	if result.Passed {
		return 0
	}
	return 1
}
