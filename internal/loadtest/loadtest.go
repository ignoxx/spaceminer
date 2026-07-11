// Package loadtest drives independent headless clients through the production
// WebSocket and Protobuf boundary and reports a bounded baseline run.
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
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/server"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type Config struct {
	ServerAddress     string
	MetricsAddress    string
	Clients           int
	Duration          time.Duration
	ConnectTimeout    time.Duration
	MoveInterval      time.Duration
	PingInterval      time.Duration
	RequireServerPing bool
}

func DefaultConfig() Config {
	return Config{
		ServerAddress: "ws://127.0.0.1:8080", MetricsAddress: "http://127.0.0.1:8081/debug/load-metrics", Clients: 100, Duration: 15 * time.Second,
		ConnectTimeout: 10 * time.Second, MoveInterval: time.Second, PingInterval: 2 * time.Second,
		RequireServerPing: true,
	}
}

func (c Config) Validate() error {
	if _, err := url.ParseRequestURI(c.ServerAddress); err != nil {
		return fmt.Errorf("invalid server address: %w", err)
	}
	if c.Clients <= 0 || c.Duration <= 0 || c.ConnectTimeout <= 0 || c.MoveInterval <= 0 || c.PingInterval <= 0 {
		return fmt.Errorf("clients and all durations must be positive")
	}
	return nil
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

type RTTResult struct {
	Samples uint64  `json:"samples"`
	Min     float64 `json:"min_millis"`
	Mean    float64 `json:"mean_millis"`
	P50     float64 `json:"p50_millis"`
	P95     float64 `json:"p95_millis"`
	Max     float64 `json:"max_millis"`
}

type ReplicationResult struct {
	ExpectedPlayers    int `json:"expected_players"`
	MinimumPlayersSeen int `json:"minimum_players_seen"`
	ClientsSeeingAll   int `json:"clients_seeing_all_players"`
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
	StartedAt          time.Time              `json:"started_at"`
	DurationSeconds    float64                `json:"duration_seconds"`
	ConfiguredClients  int                    `json:"configured_clients"`
	ConnectedClients   int                    `json:"connected_clients"`
	ConnectionFailures []string               `json:"connection_failures"`
	Traffic            TrafficResult          `json:"traffic"`
	RTT                RTTResult              `json:"rtt"`
	Replication        ReplicationResult      `json:"replication"`
	Liveness           LivenessResult         `json:"liveness"`
	Server             server.MetricsSnapshot `json:"server"`
	Clients            []ClientResult         `json:"clients"`
	Passed             bool                   `json:"passed"`
	Failures           []string               `json:"failures,omitempty"`
}

type botClient struct {
	identity    string
	index       int
	conn        *websocket.Conn
	entitiesMu  sync.Mutex
	entities    map[string]struct{}
	maxEntities int
	inBytes     atomic.Uint64
	inMessages  atomic.Uint64
	outBytes    atomic.Uint64
	outMessages atomic.Uint64
	clientPings atomic.Uint64
	serverPings atomic.Uint64
	rttMu       sync.Mutex
	rtts        []float64
	errMu       sync.Mutex
	err         error
}

func Run(ctx context.Context, config Config) Result {
	started := time.Now()
	result := Result{SchemaVersion: 1, Scenario: "colocated_destination_movement", StartedAt: started, ConfiguredClients: config.Clients}
	if err := config.Validate(); err != nil {
		result.Failures = []string{err.Error()}
		return result
	}
	metricsAddress, err := resolveMetricsAddress(config)
	if err != nil {
		result.Failures = []string{err.Error()}
		return result
	}

	clients := make([]*botClient, config.Clients)
	connectErrors := make([]error, config.Clients)
	var connectWG sync.WaitGroup
	for i := range clients {
		connectWG.Add(1)
		go func(index int) {
			defer connectWG.Done()
			identity := fmt.Sprintf("load-%03d", index)
			client := &botClient{identity: identity, index: index, entities: make(map[string]struct{})}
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
		runWG.Add(3)
		go func(c *botClient) { defer runWG.Done(); c.read(runCtx) }(client)
		go func(c *botClient) { defer runWG.Done(); c.move(runCtx, config.MoveInterval) }(client)
		go func(c *botClient) { defer runWG.Done(); c.ping(runCtx, config.PingInterval) }(client)
	}
	<-runCtx.Done()
	cancelRun()
	metricsCtx, cancelMetrics := context.WithTimeout(context.Background(), 2*time.Second)
	metricsErr := fetchMetrics(metricsCtx, metricsAddress, &result.Server)
	cancelMetrics()
	for _, client := range active {
		client.close()
	}
	runWG.Wait()
	result.DurationSeconds = time.Since(started).Seconds()
	result.summarize(active, config, metricsErr)
	return result
}

func (c *botClient) connect(ctx context.Context, address string) error {
	options := &websocket.DialOptions{OnPingReceived: func(context.Context, []byte) bool {
		c.serverPings.Add(1)
		return true
	}}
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

func (c *botClient) read(ctx context.Context) {
	for {
		messageType, data, err := c.conn.Read(ctx)
		if err != nil {
			if ctx.Err() == nil && websocket.CloseStatus(err) == -1 {
				c.setError(fmt.Errorf("read inbound: %w", err))
			}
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
}

func (c *botClient) move(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	step := 0
	for {
		angle := float64((c.index*37+step*23)%360) * math.Pi / 180
		radius := 200.0 + float64((c.index+step)%5)*10
		payload, err := protocol.MarshalMoveTo(movement.Point{X: math.Cos(angle) * radius, Y: math.Sin(angle) * radius})
		if err != nil || c.write(ctx, payload) != nil {
			if err != nil {
				c.setError(err)
			} else if ctx.Err() == nil {
				c.setError(fmt.Errorf("write movement failed"))
			}
			return
		}
		step++
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *botClient) ping(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		started := time.Now()
		pingCtx, cancel := context.WithTimeout(ctx, interval)
		err := c.conn.Ping(pingCtx)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				c.setError(fmt.Errorf("liveness ping: %w", err))
			}
			return
		}
		c.clientPings.Add(1)
		c.rttMu.Lock()
		c.rtts = append(c.rtts, float64(time.Since(started))/float64(time.Millisecond))
		c.rttMu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *botClient) write(ctx context.Context, payload []byte) error {
	if err := c.conn.Write(ctx, websocket.MessageBinary, payload); err != nil {
		return err
	}
	c.outMessages.Add(1)
	c.outBytes.Add(uint64(len(payload)))
	return nil
}

func (c *botClient) recordInbound(data []byte) {
	c.inMessages.Add(1)
	c.inBytes.Add(uint64(len(data)))
}

func (c *botClient) observe(envelope *spaceminerpb.ServerEnvelope) {
	c.entitiesMu.Lock()
	defer c.entitiesMu.Unlock()
	if update := envelope.GetMovement(); update != nil {
		c.entities[update.ShipId] = struct{}{}
	}
	if snapshot := envelope.GetInterestSnapshot(); snapshot != nil {
		for _, update := range snapshot.Entities {
			c.entities[update.ShipId] = struct{}{}
		}
	}
	if left := envelope.GetEntityLeft(); left != nil {
		delete(c.entities, left.EntityId)
	}
	if len(c.entities) > c.maxEntities {
		c.maxEntities = len(c.entities)
	}
}

func (c *botClient) close() {
	if c.conn != nil {
		_ = c.conn.Close(websocket.StatusNormalClosure, "load run complete")
	}
}

func (c *botClient) setError(err error) {
	c.errMu.Lock()
	if c.err == nil {
		c.err = err
	}
	c.errMu.Unlock()
}

func (r *Result) summarize(clients []*botClient, config Config, metricsErr error) {
	seconds := config.Duration.Seconds()
	var inBytes, inMessages, outBytes, outMessages, pings, serverPings uint64
	byteRates, messageRates, outByteRates, outMessageRates := make([]float64, 0, len(clients)), make([]float64, 0, len(clients)), make([]float64, 0, len(clients)), make([]float64, 0, len(clients))
	allRTT := make([]float64, 0)
	minimumSeen := config.Clients
	for _, client := range clients {
		client.entitiesMu.Lock()
		seen, maxSeen := len(client.entities), client.maxEntities
		client.entitiesMu.Unlock()
		client.rttMu.Lock()
		samples := append([]float64(nil), client.rtts...)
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
		allRTT = append(allRTT, samples...)
		if maxSeen < minimumSeen {
			minimumSeen = maxSeen
		}
		if maxSeen >= config.Clients {
			r.Replication.ClientsSeeingAll++
		}
		clientResult := ClientResult{Identity: client.identity, PlayersSeen: seen, MaxPlayersSeen: maxSeen, InboundBytes: ib, InboundMessages: im, OutboundBytes: ob, OutboundMessages: om, RTTMeanMillis: mean(samples)}
		if runErr != nil {
			clientResult.Error = runErr.Error()
			r.Failures = append(r.Failures, client.identity+": "+runErr.Error())
		}
		r.Clients = append(r.Clients, clientResult)
	}
	if len(clients) == 0 {
		minimumSeen = 0
	}
	r.Replication.ExpectedPlayers, r.Replication.MinimumPlayersSeen = config.Clients, minimumSeen
	r.Traffic = TrafficResult{
		InboundBytes: rateSummary(inBytes, seconds, byteRates), InboundMessages: rateSummary(inMessages, seconds, messageRates),
		OutboundBytes: rateSummary(outBytes, seconds, outByteRates), OutboundMessages: rateSummary(outMessages, seconds, outMessageRates),
	}
	r.RTT = rttSummary(allRTT)
	r.Liveness = LivenessResult{ClientPings: pings, ServerPingsConsumed: serverPings}
	if len(r.ConnectionFailures) > 0 {
		r.Failures = append(r.Failures, "one or more DevAuth sessions failed to connect")
	}
	if r.Replication.ClientsSeeingAll != config.Clients {
		r.Failures = append(r.Failures, "not every client replicated all colocated players")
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
	r.Passed = len(r.Failures) == 0
}

func rateSummary(total uint64, seconds float64, clientRates []float64) RateSummary {
	summary := RateSummary{Total: total, PerSecond: float64(total) / seconds}
	if len(clientRates) == 0 {
		return summary
	}
	summary.PerClientMin, summary.PerClientMax = clientRates[0], clientRates[0]
	for _, rate := range clientRates {
		summary.PerClientMean += rate
		if rate < summary.PerClientMin {
			summary.PerClientMin = rate
		}
		if rate > summary.PerClientMax {
			summary.PerClientMax = rate
		}
	}
	summary.PerClientMean /= float64(len(clientRates))
	return summary
}

func rttSummary(samples []float64) RTTResult {
	result := RTTResult{Samples: uint64(len(samples))}
	if len(samples) == 0 {
		return result
	}
	sort.Float64s(samples)
	result.Min, result.Max, result.Mean = samples[0], samples[len(samples)-1], mean(samples)
	result.P50 = percentile(samples, .50)
	result.P95 = percentile(samples, .95)
	return result
}

func percentile(sorted []float64, p float64) float64 {
	index := int(math.Ceil(float64(len(sorted))*p)) - 1
	if index < 0 {
		index = 0
	}
	return sorted[index]
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var total float64
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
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
