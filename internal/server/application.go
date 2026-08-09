// Package server owns the bootable Hollywood actor system.
package server

import (
	"context"
	cryptorand "crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"math/rand/v2"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/coder/websocket"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/interest"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/progression"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"
	"github.com/ignoxx/spaceminer/internal/worldcells"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
	"github.com/mlange-42/ark/ecs"
)

var ErrAlreadyStarted = errors.New("server application already started")

type Config struct {
	Production            bool
	ShutdownTimeout       time.Duration
	ListenAddress         string
	MetricsListenAddress  string
	CompatibilityVersion  uint64
	ContentDirectory      string
	ContentAssetDirectory string
	ContentReload         bool
	ContentUpdates        <-chan struct{}
	ContentDebounce       time.Duration
	DatabasePath          string
	Interest              InterestConfig
	World                 WorldConfig
	ExplorationTileSize   float64
	Chat                  ChatConfig
	IdentityProvider      session.IdentityProvider
}

type WorldConfig struct {
	Seed           uint64
	CellSize       float64
	PrefetchMargin float64
	UnloadCooldown time.Duration
}

type InterestConfig struct {
	CellSize             float64
	NearRadius           float64
	FarRadius            float64
	LeaveHysteresis      float64
	NearUpdateEveryTicks uint64
	FarUpdateEveryTicks  uint64
	DisconnectGrace      time.Duration
}

func DefaultConfig() Config {
	return Config{
		ShutdownTimeout:      5 * time.Second,
		ListenAddress:        "127.0.0.1:8080",
		MetricsListenAddress: "127.0.0.1:8081",
		CompatibilityVersion: protocol.CurrentCompatibilityVersion,
		ContentDirectory:     "content/src", ContentAssetDirectory: "content/assets", ContentReload: true, ContentDebounce: 150 * time.Millisecond,
		DatabasePath:        "spaceminer.db",
		ExplorationTileSize: 1000,
		Chat:                defaultChatConfig(),
		IdentityProvider:    session.DevAuthProvider{},
		Interest: InterestConfig{
			CellSize: 500, NearRadius: 1000, FarRadius: 2000, LeaveHysteresis: .10,
			NearUpdateEveryTicks: 1, FarUpdateEveryTicks: 5, DisconnectGrace: 60 * time.Second,
		},
		World: WorldConfig{Seed: 0x53504143454d494e, CellSize: 5000, PrefetchMargin: 500, UnloadCooldown: 30 * time.Second},
	}
}

func (c Config) Validate() error {
	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("shutdown timeout must be positive")
	}
	if c.ListenAddress == "" {
		return fmt.Errorf("listen address must not be empty")
	}
	if c.CompatibilityVersion == 0 {
		return fmt.Errorf("compatibility version must be positive")
	}
	if c.ContentDirectory == "" || c.ContentAssetDirectory == "" {
		return fmt.Errorf("content and content asset directories must not be empty")
	}
	if c.ContentDebounce <= 0 {
		return fmt.Errorf("content debounce must be positive")
	}
	if c.DatabasePath == "" {
		return fmt.Errorf("database path must not be empty")
	}
	if c.Production {
		if _, ok := c.IdentityProvider.(*session.SteamProvider); !ok {
			return fmt.Errorf("production requires Steam authentication")
		}
		if c.ContentReload {
			return fmt.Errorf("production content reload watchers must be disabled; publish through the explicit live-content update path")
		}
		if c.MetricsListenAddress != "" {
			return fmt.Errorf("production load-metrics endpoint must be disabled")
		}
		if !filepath.IsAbs(c.DatabasePath) {
			return fmt.Errorf("production database path must be absolute and located on the persistent volume")
		}
	}
	if c.ExplorationTileSize <= 0 {
		return fmt.Errorf("exploration tile size must be positive")
	}
	if c.IdentityProvider == nil {
		return fmt.Errorf("identity provider is required")
	}
	if validator, ok := c.IdentityProvider.(interface{ Validate() error }); ok {
		if err := validator.Validate(); err != nil {
			return fmt.Errorf("identity provider: %w", err)
		}
	}
	if err := c.Chat.validate(); err != nil {
		return err
	}
	if c.Interest.CellSize <= 0 || c.Interest.NearRadius <= 0 || c.Interest.FarRadius < c.Interest.NearRadius {
		return fmt.Errorf("interest cell size and radii must be positive, with far radius at least near radius")
	}
	if c.Interest.LeaveHysteresis < 0 || c.Interest.NearUpdateEveryTicks == 0 || c.Interest.FarUpdateEveryTicks == 0 {
		return fmt.Errorf("interest hysteresis must not be negative and update tick intervals must be positive")
	}
	if c.Interest.DisconnectGrace <= 0 {
		return fmt.Errorf("disconnect grace must be positive")
	}
	if c.World.CellSize <= 0 || c.World.PrefetchMargin < 0 || c.World.UnloadCooldown <= 0 {
		return fmt.Errorf("world cell size and unload cooldown must be positive and prefetch margin must not be negative")
	}
	return nil
}

// Application owns the local Hollywood engine and its root WorldActor.
type Application struct {
	mu                   sync.Mutex
	started              bool
	closing              bool
	engine               *actor.Engine
	world                *actor.PID
	worldTicker          *actor.PID
	sessions             *actor.PID
	persistence          *actor.PID
	chat                 *actor.PID
	recovery             *actor.PID
	producer             actor.Producer
	repository           persistence.Repository
	logger               *slog.Logger
	activator            *gamecontent.Activator
	compatibilityVersion uint64
	identityProvider     session.IdentityProvider
	config               InterestConfig
	chatConfig           ChatConfig
	worldConfig          WorldConfig
	explorationTileSize  float64
	metrics              *serverMetrics
	shutdown             <-chan struct{}
	ready                chan struct{}
	stopped              chan struct{}
	closed               chan struct{}
	cleanup              sync.Once
}

const maxDestinationCoordinate = float64(math.MaxInt32) / movement.UnitsPerWireUnit

type MovementUpdate struct {
	ShipID             string
	ShipDefinitionID   string
	Title              string
	State              movement.State
	Mode               protocol.TravelMode
	SavedDestinationID string
}

func New() *Application {
	return NewWithConfig(DefaultConfig())
}

func NewWithConfig(config Config) *Application {
	snapshot, err := gamecontent.Load(config.ContentDirectory, config.ContentAssetDirectory)
	if err != nil && config.ContentDirectory == "content/src" && config.ContentAssetDirectory == "content/assets" {
		snapshot, err = gamecontent.Load(resolveDevelopmentPath(config.ContentDirectory), resolveDevelopmentPath(config.ContentAssetDirectory))
	}
	if err != nil {
		panic(fmt.Sprintf("load default authored content: %v", err))
	}
	app, err := NewWithSnapshot(config, snapshot)
	if err != nil {
		panic(err)
	}
	return app
}

func NewWithSnapshot(config Config, snapshot *gamecontent.Snapshot) (*Application, error) {
	return NewWithRepository(config, snapshot, persistence.NewMemoryRepository(), slog.Default())
}

func NewWithRepository(config Config, snapshot *gamecontent.Snapshot, repository persistence.Repository, logger *slog.Logger) (*Application, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if repository == nil {
		return nil, fmt.Errorf("persistence repository is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	activator, err := gamecontent.NewActivator(snapshot, config.CompatibilityVersion)
	if err != nil {
		return nil, err
	}
	metrics := &serverMetrics{}
	app := &Application{
		ready:                make(chan struct{}),
		stopped:              make(chan struct{}),
		closed:               make(chan struct{}),
		config:               config.Interest,
		chatConfig:           config.Chat,
		worldConfig:          config.World,
		explorationTileSize:  config.ExplorationTileSize,
		metrics:              metrics,
		compatibilityVersion: config.CompatibilityVersion,
		identityProvider:     config.IdentityProvider,
		repository:           metricsRepository{next: repository, metrics: metrics},
		logger:               logger,
		activator:            activator,
	}
	return app, nil
}

func resolveDevelopmentPath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return path
	}
	return filepath.Join(filepath.Dir(file), "..", "..", path)
}

func (a *Application) ProposeContent(snapshot *gamecontent.Snapshot) error {
	if snapshot == nil {
		return fmt.Errorf("candidate content snapshot is required")
	}
	if snapshot.CompatibilityVersion() != a.compatibilityVersion {
		return fmt.Errorf("content compatibility version %d does not match server version %d", snapshot.CompatibilityVersion(), a.compatibilityVersion)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.engine == nil || a.world == nil || a.closing {
		return fmt.Errorf("server application is not running")
	}
	sendWorldEngine(a.engine, a.world, a.metrics, proposeContent{snapshot: snapshot})
	return nil
}

func (a *Application) Start() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.started {
		return ErrAlreadyStarted
	}

	engine, err := actor.NewEngine(actor.NewEngineConfig())
	if err != nil {
		return fmt.Errorf("start Hollywood actor engine: %w", err)
	}
	a.engine = engine
	a.recovery = engine.Spawn(newRecoveryActor(), "recovery", actor.WithID("root"), actor.WithMaxRestarts(3))
	a.persistence = engine.Spawn(newPersistenceActor(a.repository, a.logger, a.recovery), "persistence", actor.WithID("root"), actor.WithMaxRestarts(3))
	a.chat = engine.Spawn(newChatActor(a.chatConfig, a.persistence), "chat", actor.WithID("root"))
	if a.producer == nil {
		a.producer = newWorldActor(a.ready, a.stopped, a.config, a.worldConfig, a.explorationTileSize, a.metrics, a.activator, a.persistence, a.recovery)
	}
	a.world = engine.Spawn(a.producer, "world", actor.WithID("root"))
	a.worldTicker = engine.Spawn(newWorldTickerActor(a.world, a.metrics), "world-ticker", actor.WithID("root"))
	a.sessions = engine.Spawn(newSessionSupervisor(a.world, a.chat, a.identityProvider, a.metrics, a.explorationTileSize), "sessions", actor.WithID("root"))
	a.started = true
	return nil
}

func (a *Application) Ready() <-chan struct{} { return a.ready }

func (a *Application) Stopped() <-chan struct{} { return a.stopped }

func (a *Application) Metrics() MetricsSnapshot { return a.metrics.snapshot() }

func (a *Application) AcceptSession(connection *websocket.Conn, compatibilityVersion uint64, logger *slog.Logger) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.engine == nil || a.world == nil || a.sessions == nil || a.closing {
		return fmt.Errorf("server application is not running")
	}
	a.engine.Send(a.sessions, spawnSession{connection: connection, compatibilityVersion: compatibilityVersion, logger: logger})
	return nil
}

// Close gracefully drains and stops world and session actor trees.
func (a *Application) Close(ctx context.Context) error {
	a.mu.Lock()
	if a.engine == nil || a.world == nil {
		a.mu.Unlock()
		return nil
	}
	a.closing = true
	if a.shutdown == nil {
		engine, worldActor, worldTicker, persistenceActor, chatActor, recoveryActor := a.engine, a.world, a.worldTicker, a.persistence, a.chat, a.recovery
		combined := make(chan struct{})
		go func() {
			// HTTP ingress has already stopped before Application.Close. Drain the
			// authoritative world first, then give persistence its independent ADR
			// deadline, and finally stop the remaining connection/chat actors.
			<-engine.Poison(worldTicker).Done()
			<-engine.Poison(worldActor).Done()
			persistenceCtx, cancelPersistence := context.WithTimeout(context.Background(), 10*time.Second)
			drained := make(chan struct{})
			engine.Send(persistenceActor, drainPersistence{ctx: persistenceCtx, done: drained})
			select {
			case <-drained:
			case <-persistenceCtx.Done():
			}
			<-engine.PoisonCtx(persistenceCtx, persistenceActor).Done()
			cancelPersistence()
			<-engine.Poison(a.sessions).Done()
			<-engine.Poison(chatActor).Done()
			<-engine.Poison(recoveryActor).Done()
			close(combined)
		}()
		a.shutdown = combined
	}
	shutdown := a.shutdown
	a.mu.Unlock()

	select {
	case <-shutdown:
		a.finishShutdown(shutdown)
		return nil
	case <-ctx.Done():
		// Prefer a completed actor shutdown if both signals became ready together.
		select {
		case <-shutdown:
			a.finishShutdown(shutdown)
			return nil
		default:
		}
		go a.finishShutdown(shutdown)
		return fmt.Errorf("stop WorldActor: %w", ctx.Err())
	}
}

func (a *Application) finishShutdown(shutdown <-chan struct{}) {
	<-shutdown
	a.cleanup.Do(func() {
		a.mu.Lock()
		if a.shutdown == shutdown {
			a.world = nil
			a.sessions = nil
			a.persistence = nil
			a.chat = nil
			a.recovery = nil
			a.engine = nil
		}
		a.mu.Unlock()
		close(a.closed)
	})
}

type worldActor struct {
	world               *ecs.World
	nextSession         uint64
	ready               chan<- struct{}
	stopped             chan<- struct{}
	ships               map[string]movement.State
	shipDefinitions     map[string]string
	sessions            map[string]worldSession
	accounts            map[string]string
	authoritySequences  map[string]uint64
	disconnected        map[string]time.Time
	versions            map[string]uint64
	grid                *interest.Grid
	config              InterestConfig
	tick                uint64
	metrics             *serverMetrics
	lastTickAt          time.Time
	lastRadiationAt     time.Time
	lastRepairAt        time.Time
	content             *gamecontent.Activator
	persistence         *actor.PID
	progression         map[string]persistence.Account
	explorationTileSize float64
	miners              map[string]*mining.Player
	expeditions         map[string]*expedition
	cargoOrigins        map[string]map[string]map[string]uint32
	asteroids           map[string]*mining.Asteroid
	cells               *worldcells.Manager
	asteroidEntities    map[string]ecs.Entity
	asteroidMap         *ecs.Map1[asteroidComponent]
	random              *rand.Rand
	autopilot           map[string]string
	recovery            *actor.PID
	recovering          bool
	recoveryPending     []any
	recoveryTickPending bool
	insurancePending    map[insurancePendingKey]string
	readyOnce           *sync.Once
	stoppedOnce         *sync.Once
}

type worldSession struct {
	accountID     string
	shipID        string
	actor         *actor.PID
	interest      map[string]relevanceTier
	lastPublished map[string]uint64
	asteroids     map[string]bool
}

type insurancePendingKey struct {
	accountID string
	shipID    string
}

type expedition struct {
	StartedAt               time.Time
	LastPosition            movement.Point
	Distance, FurthestPoint float64
	ShipDefinitionID        string
	Extracted               map[string]uint32
}

type asteroidComponent struct{ Asteroid *mining.Asteroid }

type relevanceTier uint8

const (
	relevanceFar relevanceTier = iota + 1
	relevanceNear
)

type enterUniverse struct {
	identity     session.Identity
	authSequence uint64
	// localIdentity is an actor-level DevAuth test seam. Network sessions always
	// arrive with identity already verified by their configured provider.
	localIdentity string
	session       *actor.PID
	queuedAt      time.Time
}
type pendingUniverseEntry struct {
	identity session.Identity
	session  *actor.PID
	sequence uint64
}
type universeEntered struct {
	state        session.InitialState
	movement     []MovementUpdate
	asteroids    []mining.Asteroid
	mining       PlayerMiningUpdate
	cargo        CargoUpdate
	progression  ProgressionUpdate
	activeMining []MiningStateUpdate
	personalMap  exploration.Map
}
type worldRecoveryStarted struct{}
type worldResynchronized struct {
	movement     []MovementUpdate
	asteroids    []mining.Asteroid
	mining       PlayerMiningUpdate
	cargo        CargoUpdate
	progression  ProgressionUpdate
	activeMining []MiningStateUpdate
	personalMap  exploration.Map
}
type universeEntryRejected struct{ reason string }
type sessionReplaced struct{}
type MiningCommandRejected struct{ Reason string }
type moveTo struct {
	sessionID   string
	destination movement.Point
	at          time.Time
	queuedAt    time.Time
}
type startAutopilot struct {
	sessionID, savedDestinationID string
	at, queuedAt                  time.Time
}
type stopAutopilot struct {
	sessionID string
	queuedAt  time.Time
}
type selectTarget struct {
	sessionID, asteroidID string
	queuedAt              time.Time
}
type startMining struct {
	sessionID string
	queuedAt  time.Time
}
type stopMining struct {
	sessionID string
	queuedAt  time.Time
}
type sellCargo struct {
	sessionID string
	queuedAt  time.Time
}
type saveCoordinate struct {
	sessionID string
	kind      persistence.CoordinateKind
	value     exploration.SavedCoordinate
	queuedAt  time.Time
}
type deleteCoordinate struct {
	sessionID string
	kind      persistence.CoordinateKind
	id        string
	queuedAt  time.Time
}
type leaveUniverse struct {
	sessionID string
	queuedAt  time.Time
}
type requestSafeLogout struct {
	sessionID string
	queuedAt  time.Time
}
type simulationTick struct{}
type trackedWorldMessage struct {
	queuedAt time.Time
	payload  any
}
type worldTickPulse struct{}
type forceRecoverySnapshot struct{ done chan<- struct{} }
type recoverySnapshotStored struct{ done chan<- struct{} }
type panicWorldActor struct{}
type proposeContent struct{ snapshot *gamecontent.Snapshot }
type setShipCondition struct {
	shipID       string
	hull, energy float64
}
type setShipCargo struct {
	shipID string
	items  map[string]uint32
}
type inspectExpedition struct {
	accountID string
	reply     chan expeditionSnapshot
}
type inspectShipMovement struct {
	shipID string
	reply  chan movement.State
}
type purchaseShip struct {
	sessionID, shipID string
	queuedAt          time.Time
}
type buyInsurance struct {
	sessionID, shipID string
}
type selectHangarShip struct {
	sessionID, shipID string
}
type selectTitle struct {
	sessionID, title string
}
type socialQuery struct {
	sessionID, profileAccountID string
	profileRequestID            uint64
	leaderboard                 *protocol.LeaderboardQuery
}
type requestStationState struct{ sessionID string }
type expeditionSnapshot struct {
	Docked                           bool
	ShipID                           string
	CargoUsed                        uint32
	Hull, MaxHull, Energy, MaxEnergy float64
	Account                          persistence.Account
}
type publicContentUpdated struct{ content session.PublicContent }
type EntityLeft struct{ EntityID string }
type AsteroidUpdate struct{ Asteroid mining.Asteroid }
type PlayerMiningUpdate struct {
	TargetID     string
	MiningIntent bool
	MiningActive bool
	Energy       float64
	Hull         float64
	MaxHull      float64
	MaxEnergy    float64
	Radiation    float64
}
type MiningStateUpdate struct {
	ShipID, AsteroidID string
	Active             bool
}
type CargoUpdate struct {
	Used, Capacity uint32
	Items          map[string]uint32
}
type LootUpdate struct{ Extracted map[string]uint32 }
type ProgressionUpdate struct {
	Credits, LifetimeScore uint64
}
type ProgressNotificationUpdate struct {
	ID, Label string
	Kind      spaceminerpb.ProgressNotificationKind
}
type SaleResult struct {
	Accepted      bool
	Reason        string
	OperationID   string
	CreditsEarned uint64
	Credits       uint64
	LifetimeScore uint64
}
type PurchaseResult struct {
	Accepted                    bool
	Reason, OperationID, ShipID string
	Cost, Credits               uint64
}
type InsuranceResult struct {
	Accepted                    bool
	Reason, OperationID, ShipID string
	Cost, Credits               uint64
	Insured                     bool
}
type DeathNotice struct {
	ShipID, ReplacementShipID    string
	Recovered, CargoLost         bool
	RecoveryHull, RecoveryEnergy float64
	Reason                       string
	ShipStatistics               persistence.Statistics
}
type ShipSelectionResult struct {
	Accepted       bool
	Reason, ShipID string
}
type TitleSelectionResult struct {
	Accepted bool
	Reason   string
	Title    string
}
type SafeLogoutResult struct {
	Accepted bool
	Reason   string
}
type ProfileResult struct {
	Profile   progression.Profile
	RequestID uint64
}
type LeaderboardResult struct {
	Category           string
	Ranks              []progression.Rank
	RequesterAccountID string
}
type StationStateUpdate struct {
	Docked       bool
	Account      persistence.Account
	Achievements []gamecontent.Achievement
}
type ExpeditionSummaryUpdate struct{ Summary protocol.ExpeditionSummary }

const (
	worldTickInterval = 100 * time.Millisecond
	maxSimulationStep = time.Second
)

func sendWorld(ctx *actor.Context, world *actor.PID, metrics *serverMetrics, payload any) {
	if metrics == nil {
		ctx.Send(world, payload)
		return
	}
	metrics.worldMessageQueued()
	ctx.Send(world, trackedWorldMessage{queuedAt: time.Now(), payload: payload})
}

func sendWorldEngine(engine *actor.Engine, world *actor.PID, metrics *serverMetrics, payload any) {
	if metrics == nil {
		engine.Send(world, payload)
		return
	}
	metrics.worldMessageQueued()
	engine.Send(world, trackedWorldMessage{queuedAt: time.Now(), payload: payload})
}

type worldTickerActor struct {
	world   *actor.PID
	metrics *serverMetrics
	ticker  actor.SendRepeater
}

func newWorldTickerActor(world *actor.PID, metrics *serverMetrics) actor.Producer {
	return func() actor.Receiver { return &worldTickerActor{world: world, metrics: metrics} }
}
func (a *worldTickerActor) Receive(ctx *actor.Context) {
	switch ctx.Message().(type) {
	case actor.Started:
		a.ticker = ctx.SendRepeat(ctx.PID(), worldTickPulse{}, worldTickInterval)
	case worldTickPulse:
		sendWorld(ctx, a.world, a.metrics, simulationTick{})
	case actor.Stopped:
		a.ticker.Stop()
	}
}

func newWorldActor(ready, stopped chan<- struct{}, config InterestConfig, worldConfig WorldConfig, explorationTileSize float64, metrics *serverMetrics, content *gamecontent.Activator, persistenceActor, recoveryActor *actor.PID) actor.Producer {
	readyOnce, stoppedOnce := &sync.Once{}, &sync.Once{}
	return func() actor.Receiver {
		cells := worldcells.New(worldcells.Config{Seed: worldConfig.Seed, CellSize: worldConfig.CellSize, InterestRadius: config.FarRadius, PrefetchMargin: worldConfig.PrefetchMargin, UnloadCooldown: worldConfig.UnloadCooldown}, worldTemplates(content.Active().Public()))
		world, biomes := worldRules(content.Active().Public())
		cells.SetWorldRules(world, biomes)
		return &worldActor{
			ready: ready, stopped: stopped, ships: make(map[string]movement.State), shipDefinitions: make(map[string]string), sessions: make(map[string]worldSession),
			accounts: make(map[string]string), authoritySequences: make(map[string]uint64), disconnected: make(map[string]time.Time), versions: make(map[string]uint64),
			grid: interest.NewGrid(config.CellSize), config: config, metrics: metrics,
			content: content, cells: cells, persistence: persistenceActor, progression: make(map[string]persistence.Account), explorationTileSize: explorationTileSize,
			miners: make(map[string]*mining.Player), expeditions: make(map[string]*expedition), cargoOrigins: make(map[string]map[string]map[string]uint32), asteroids: cells.Asteroids(), asteroidEntities: make(map[string]ecs.Entity), random: rand.New(rand.NewPCG(0x53504143, 0x454d494e)), autopilot: make(map[string]string),
			recovery: recoveryActor, readyOnce: readyOnce, stoppedOnce: stoppedOnce, insurancePending: make(map[insurancePendingKey]string),
		}
	}
}

func (w *worldActor) Receive(ctx *actor.Context) {
	message := ctx.Message()
	if tracked, ok := message.(trackedWorldMessage); ok {
		w.metrics.worldMessageHandled(tracked.queuedAt)
		message = tracked.payload
	}
	if w.recovering {
		switch message.(type) {
		case actor.Started, actor.Stopped, loadedWorldRecoverySnapshot:
		case simulationTick:
			if !w.recoveryTickPending {
				w.recoveryPending = append(w.recoveryPending, message)
				w.recoveryTickPending = true
			}
			return
		default:
			w.recoveryPending = append(w.recoveryPending, message)
			return
		}
	}
	switch message.(type) {
	case actor.Started:
		// The Ark world is created and remains reachable only inside WorldActor.
		w.world = ecs.NewWorld()
		w.asteroidMap = ecs.NewMap1[asteroidComponent](w.world)
		w.lastTickAt = time.Now()
		w.lastRadiationAt = w.lastTickAt
		w.lastRepairAt = w.lastTickAt
		w.recovering = true
		ctx.Send(w.recovery, loadWorldRecoverySnapshot{replyTo: ctx.PID(), worldMetrics: w.metrics})
	case loadedWorldRecoverySnapshot:
		loaded := message.(loadedWorldRecoverySnapshot)
		if loaded.found {
			w.restoreRecoverySnapshot(loaded.snapshot)
		}
		w.recovering = false
		w.readyOnce.Do(func() { close(w.ready) })
		w.resynchronizeSessions(ctx)
		pending := w.recoveryPending
		w.recoveryPending = nil
		w.recoveryTickPending = false
		for _, message := range pending {
			sendWorld(ctx, ctx.PID(), w.metrics, message)
		}
	case actor.Stopped:
		w.world = nil
		w.stoppedOnce.Do(func() { close(w.stopped) })
	case enterUniverse:
		request := message.(enterUniverse)
		w.nextSession++
		if request.identity.AccountID == "" {
			identity, err := session.AuthenticateDevelopment(request.localIdentity, w.nextSession)
			if err != nil {
				ctx.Send(request.session, universeEntryRejected{reason: err.Error()})
				return
			}
			request.identity = identity
		} else {
			request.identity.SessionID = fmt.Sprintf("%s:%d", request.identity.AccountID, w.nextSession)
		}
		pending := pendingUniverseEntry{identity: request.identity, session: request.session, sequence: request.authSequence}
		if account, exists := w.progression[request.identity.AccountID]; exists {
			w.finishUniverseEntry(ctx, pending, account)
			return
		}
		ctx.Send(w.persistence, loadAccount{accountID: request.identity.AccountID, replyTo: ctx.PID(), request: pending, worldMetrics: w.metrics})
	case accountLoaded:
		loaded := message.(accountLoaded)
		if loaded.err != nil {
			ctx.Send(loaded.request.session, universeEntryRejected{reason: "could not load account progression"})
			return
		}
		if loaded.account.PersonalMap.Tiles == nil {
			loaded.account.PersonalMap = exploration.NewMap()
		}
		w.ensureUsableSelectedShip(&loaded.account)
		w.progression[loaded.account.AccountID] = loaded.account
		w.finishUniverseEntry(ctx, loaded.request, loaded.account)
	case purchaseShip:
		r := message.(purchaseShip)
		w.beginPurchase(ctx, r)
	case purchaseReserved:
		w.finishPurchase(ctx, message.(purchaseReserved))
	case buyInsurance:
		w.beginInsurance(ctx, message.(buyInsurance))
	case insuranceApplied:
		w.finishInsurance(ctx, message.(insuranceApplied))
	case selectHangarShip:
		r := message.(selectHangarShip)
		connected, live := w.sessions[r.sessionID]
		if !live {
			break
		}
		a, ok := w.progression[connected.accountID]
		if !ok {
			ctx.Send(connected.actor, ShipSelectionResult{Reason: "account is not loaded", ShipID: r.shipID})
			break
		}
		if !w.accountDocked(connected.accountID) {
			ctx.Send(connected.actor, ShipSelectionResult{Reason: "ship is not docked at the station", ShipID: r.shipID})
			break
		}
		definition, authored := w.content.Active().Ship(r.shipID)
		if !authored {
			ctx.Send(connected.actor, ShipSelectionResult{Reason: "ship definition is unavailable", ShipID: r.shipID})
			break
		}
		player := w.miners[connected.shipID]
		if player != nil && player.CargoUsed > definition.CargoCapacity {
			ctx.Send(connected.actor, ShipSelectionResult{Reason: "sell cargo before selecting a smaller hold", ShipID: r.shipID})
			break
		}
		if err := progression.SelectShip(&a, r.shipID); err != nil {
			ctx.Send(connected.actor, ShipSelectionResult{Reason: err.Error(), ShipID: r.shipID})
			break
		}
		w.progression[connected.accountID] = a
		w.shipDefinitions[connected.shipID] = r.shipID
		if player != nil {
			w.applyMinerBalance(connected.shipID, player)
			ctx.Send(connected.actor, playerMiningUpdate(player))
			ctx.Send(connected.actor, cargoUpdate(player))
		}
		ctx.Send(w.persistence, persistAccountFacts{account: a.Clone()})
		ctx.Send(connected.actor, ShipSelectionResult{Accepted: true, ShipID: r.shipID})
		w.publishStationState(ctx, connected)
	case selectTitle:
		r := message.(selectTitle)
		connected, live := w.sessions[r.sessionID]
		if !live {
			break
		}
		a, ok := w.progression[connected.accountID]
		if !ok {
			ctx.Send(connected.actor, TitleSelectionResult{Reason: "account is not loaded", Title: r.title})
			break
		}
		if !w.accountDocked(connected.accountID) {
			ctx.Send(connected.actor, TitleSelectionResult{Reason: "title changes require docking at the station", Title: r.title})
			break
		}
		if err := progression.SelectTitle(&a, r.title); err != nil {
			ctx.Send(connected.actor, TitleSelectionResult{Reason: err.Error(), Title: r.title})
			break
		}
		w.progression[connected.accountID] = a
		ctx.Send(w.persistence, persistAccountFacts{account: a.Clone()})
		ctx.Send(connected.actor, TitleSelectionResult{Accepted: true, Title: r.title})
		w.publishStationState(ctx, connected)
		w.publishMovementImmediate(ctx, r.sessionID, connected.shipID, w.ships[connected.shipID].At(time.Now()))
	case socialQuery:
		q := message.(socialQuery)
		ctx.Send(w.persistence, loadSocialProgression{replyTo: ctx.PID(), request: q, worldMetrics: w.metrics})
	case socialProgressionLoaded:
		w.publishSocial(ctx, message.(socialProgressionLoaded))
	case requestStationState:
		request := message.(requestStationState)
		if connected, ok := w.sessions[request.sessionID]; ok {
			w.publishStationState(ctx, connected)
		}
	case moveTo:
		request := message.(moveTo)
		connected, exists := w.sessions[request.sessionID]
		if !exists {
			return
		}
		if !validDestination(request.destination) {
			return
		}
		w.startTravel(ctx, request.sessionID, connected, request.destination, request.at, "")
	case startAutopilot:
		request := message.(startAutopilot)
		connected, exists := w.sessions[request.sessionID]
		if !exists || request.savedDestinationID == "" {
			return
		}
		account := w.progression[connected.accountID]
		saved, exists := account.PersonalMap.SavedCoordinates()[request.savedDestinationID]
		if !exists || !account.PersonalMap.Knows(saved.Point, w.explorationTileSize) || !validDestination(saved.Point) {
			return
		}
		w.startTravel(ctx, request.sessionID, connected, saved.Point, request.at, request.savedDestinationID)
	case stopAutopilot:
		request := message.(stopAutopilot)
		if connected, exists := w.sessions[request.sessionID]; exists {
			w.interruptAutopilot(ctx, request.sessionID, connected.shipID, time.Now())
		}
	case selectTarget:
		request := message.(selectTarget)
		connected, exists := w.sessions[request.sessionID]
		if !exists {
			return
		}
		w.interruptAutopilot(ctx, request.sessionID, connected.shipID, time.Now())
		w.selectTarget(ctx, request.sessionID, request.asteroidID)
	case startMining:
		request := message.(startMining)
		w.setMiningIntent(ctx, request.sessionID, true)
	case stopMining:
		request := message.(stopMining)
		w.setMiningIntent(ctx, request.sessionID, false)
	case sellCargo:
		request := message.(sellCargo)
		w.sellCargo(ctx, request.sessionID, time.Now())
	case saveCoordinate:
		request := message.(saveCoordinate)
		connected, ok := w.sessions[request.sessionID]
		if !ok {
			return
		}
		account := w.progression[connected.accountID]
		if exploration.ValidateSaved(request.value, account.PersonalMap.Knows(request.value.Point, w.explorationTileSize)) != nil {
			return
		}
		if request.kind == persistence.Destination {
			account.PersonalMap.Destinations[request.value.ID] = request.value
		} else if request.kind == persistence.Marker {
			account.PersonalMap.Markers[request.value.ID] = request.value
		} else {
			return
		}
		w.progression[connected.accountID] = account
		ctx.Send(w.persistence, persistCoordinate{accountID: connected.accountID, kind: request.kind, value: request.value})
		ctx.Send(connected.actor, PersonalMapUpdate{Map: account.PersonalMap.Clone()})
	case deleteCoordinate:
		request := message.(deleteCoordinate)
		connected, ok := w.sessions[request.sessionID]
		if !ok || request.id == "" {
			return
		}
		account := w.progression[connected.accountID]
		deleted := false
		resolvedBeforeDelete, hadResolvedCoordinate := account.PersonalMap.SavedCoordinates()[request.id]
		var deletedCoordinate exploration.SavedCoordinate
		switch request.kind {
		case persistence.Destination:
			if value, exists := account.PersonalMap.Destinations[request.id]; exists {
				deletedCoordinate = value
				delete(account.PersonalMap.Destinations, request.id)
				deleted = true
			}
		case persistence.Marker:
			if value, exists := account.PersonalMap.Markers[request.id]; exists {
				deletedCoordinate = value
				delete(account.PersonalMap.Markers, request.id)
				deleted = true
			}
		}
		if !deleted {
			return
		}
		w.progression[connected.accountID] = account
		ctx.Send(w.persistence, persistCoordinate{accountID: connected.accountID, kind: request.kind, value: exploration.SavedCoordinate{ID: request.id}, remove: true})
		if activeID, active := w.autopilot[connected.shipID]; active && activeID == request.id {
			// Legacy data may contain the same ID in both typed collections.
			// SavedCoordinates resolves destinations first, so deleting only a
			// shadowed marker must not interrupt travel to the destination.
			if hadResolvedCoordinate && deletedCoordinate == resolvedBeforeDelete {
				w.interruptAutopilot(ctx, request.sessionID, connected.shipID, time.Now())
			}
		}
		ctx.Send(connected.actor, PersonalMapUpdate{Map: account.PersonalMap.Clone()})
	case leaveUniverse:
		request := message.(leaveUniverse)
		connected, exists := w.sessions[request.sessionID]
		if !exists {
			return
		}
		if player := w.miners[connected.shipID]; player != nil && (player.MiningActive || player.MiningIntent) {
			wasActive := player.MiningActive
			player.StopMining()
			if wasActive {
				w.publishMining(ctx, MiningStateUpdate{ShipID: connected.shipID, AsteroidID: player.TargetID})
			}
		}
		delete(w.sessions, request.sessionID)
		if w.accounts[connected.accountID] == request.sessionID {
			delete(w.accounts, connected.accountID)
			w.disconnected[connected.shipID] = time.Now().Add(w.config.DisconnectGrace)
		}
	case requestSafeLogout:
		request := message.(requestSafeLogout)
		w.safeLogout(ctx, request)
	case simulationTick:
		startedAt := time.Now()
		if delay := startedAt.Sub(w.lastTickAt) - worldTickInterval; delay > 0 {
			updateMaxUint64(&w.metrics.worldTickMaxSchedulingDelayNanos, uint64(delay))
		}
		w.lastTickAt = startedAt
		now := time.Now()
		w.tick++
		if w.tick%uint64((10*time.Second)/worldTickInterval) == 0 {
			ctx.Send(w.recovery, storeWorldRecoverySnapshot{snapshot: w.recoverySnapshot(time.Now())})
		}
		previousPublicVersion := w.content.Active().PublicVersion()
		if snapshot, activated := w.content.ActivatePending(); activated {
			public := snapshot.Public()
			if public.Version != previousPublicVersion {
				update := publicContentUpdated{content: sessionContent(public)}
				for _, connected := range w.sessions {
					ctx.Send(connected.actor, update)
				}
			}
			w.applyActiveShipBalance(now)
			w.applyMiningBalance(ctx, now)
			for _, connected := range w.sessions {
				ctx.Send(connected.actor, playerMiningUpdate(w.miners[connected.shipID]))
				ctx.Send(connected.actor, cargoUpdate(w.miners[connected.shipID]))
			}
			for _, asteroid := range w.asteroids {
				w.publishAsteroid(ctx, asteroid)
			}
		}
		for shipID, state := range w.ships {
			wasMoving := state.Speed > 0
			state = state.At(now)
			if journey := w.expeditions[shipID]; journey != nil {
				journey.Distance += pointDistance(journey.LastPosition, state.Position)
				journey.LastPosition = state.Position
				journey.FurthestPoint = max(journey.FurthestPoint, pointDistance(w.cells.World().Station, state.Position))
				if state.Speed == 0 && state.Position == w.cells.World().Station {
					// Make the authoritative arrival visible before completing
					// the expedition. Completion publishes docked state and
					// captures recovery from w.ships.
					w.ships[shipID] = state
					w.finishExpedition(ctx, shipID, now, true)
				}
			}
			w.ships[shipID] = state
			if wasMoving && state.Speed == 0 {
				delete(w.autopilot, shipID)
				// Arrival uses the same movement state as travel: start and
				// destination coincide and speed is zero.
				w.versions[shipID]++
			}
			w.grid.Upsert(shipID, state.Position)
			if sessionID, ok := w.accounts[strings.TrimPrefix(shipID, "ship:")]; ok {
				if connected, live := w.sessions[sessionID]; live {
					w.reveal(ctx, connected.accountID, state.Position, true)
				}
			}
			if miner := w.miners[shipID]; miner != nil {
				miner.Position = state.Position
			}
		}
		radiationElapsed := boundedSimulationElapsed(w.lastRadiationAt, now)
		w.lastRadiationAt = now
		w.stepRadiation(ctx, now, radiationElapsed)
		repairElapsed := boundedSimulationElapsed(w.lastRepairAt, now)
		w.lastRepairAt = now
		w.stepRepair(ctx, repairElapsed)
		w.syncWorldCells(ctx, now)
		w.updateAsteroidPositions(now)
		w.stepMining(ctx, now)
		w.expireDisconnected(ctx, now)
		for sessionID, connected := range w.sessions {
			w.recalculateInterest(ctx, &connected, now)
			w.recalculateAsteroidInterest(ctx, &connected, now)
			w.publishDueMovement(ctx, &connected, now)
			w.sessions[sessionID] = connected
		}
		w.metrics.authoritativeShips.Store(int64(len(w.ships)))
		w.metrics.authoritativeAsteroids.Store(int64(len(w.asteroids)))
		w.metrics.materializedWorldCells.Store(int64(w.cells.ActiveCellCount()))
		w.metrics.observeWorldTick(time.Since(startedAt))
	case forceRecoverySnapshot:
		request := message.(forceRecoverySnapshot)
		ctx.Send(w.recovery, storeWorldRecoverySnapshot{snapshot: w.recoverySnapshot(time.Now()), replyTo: ctx.PID(), done: request.done, worldMetrics: w.metrics})
	case recoverySnapshotStored:
		close(message.(recoverySnapshotStored).done)
	case panicWorldActor:
		panic("injected world actor panic")
	case proposeContent:
		_ = w.content.Propose(message.(proposeContent).snapshot)
	case setShipCondition:
		request := message.(setShipCondition)
		if player := w.miners[request.shipID]; player != nil {
			player.Hull = max(0, min(request.hull, player.MaxHull))
			player.Energy = max(0, min(request.energy, player.BatteryCapacity))
		}
	case setShipCargo:
		request := message.(setShipCargo)
		if player := w.miners[request.shipID]; player != nil {
			player.Cargo = maps.Clone(request.items)
			player.CargoUsed = 0
			for _, quantity := range request.items {
				player.CargoUsed += quantity
			}
		}
	case inspectExpedition:
		request := message.(inspectExpedition)
		shipID := "ship:" + request.accountID
		player := w.miners[shipID]
		value := expeditionSnapshot{Docked: w.expeditions[shipID] == nil, ShipID: w.shipDefinitions[shipID], Account: w.progression[request.accountID]}
		if player != nil {
			value.CargoUsed = player.CargoUsed
			value.Hull, value.MaxHull, value.Energy, value.MaxEnergy = player.Hull, player.MaxHull, player.Energy, player.BatteryCapacity
		}
		request.reply <- value
	case inspectShipMovement:
		request := message.(inspectShipMovement)
		request.reply <- w.ships[request.shipID]
	}
}

func (w *worldActor) recoverySnapshot(now time.Time) worldRecoverySnapshot {
	return cloneRecoverySnapshot(worldRecoverySnapshot{
		TakenAt: now, NextSession: w.nextSession, Ships: w.ships, ShipDefinitions: w.shipDefinitions,
		LastRadiationAt: w.lastRadiationAt,
		LastRepairAt:    w.lastRepairAt,
		Sessions:        w.sessions, Accounts: w.accounts, AuthoritySequences: w.authoritySequences,
		Disconnected: w.disconnected, Versions: w.versions, Progression: w.progression,
		Miners: w.miners, Expeditions: w.expeditions, CargoOrigins: w.cargoOrigins,
		Autopilot: w.autopilot, Cells: w.cells.Snapshot(),
	})
}

func (w *worldActor) restoreRecoverySnapshot(snapshot worldRecoverySnapshot) {
	w.nextSession, w.ships, w.shipDefinitions = snapshot.NextSession, snapshot.Ships, snapshot.ShipDefinitions
	w.lastRadiationAt = snapshot.LastRadiationAt
	if w.lastRadiationAt.IsZero() {
		w.lastRadiationAt = time.Now()
	}
	w.lastRepairAt = snapshot.LastRepairAt
	if w.lastRepairAt.IsZero() {
		w.lastRepairAt = time.Now()
	}
	w.sessions, w.accounts, w.authoritySequences = snapshot.Sessions, snapshot.Accounts, snapshot.AuthoritySequences
	w.disconnected, w.versions, w.progression = snapshot.Disconnected, snapshot.Versions, snapshot.Progression
	w.miners, w.expeditions, w.cargoOrigins, w.autopilot = snapshot.Miners, snapshot.Expeditions, snapshot.CargoOrigins, snapshot.Autopilot
	w.cells.Restore(snapshot.Cells)
	w.asteroids = w.cells.Asteroids()
	w.grid = interest.NewGrid(w.config.CellSize)
	for shipID, state := range w.ships {
		w.grid.Upsert(shipID, state.At(time.Now()).Position)
	}
}

func (w *worldActor) resynchronizeSessions(ctx *actor.Context) {
	now := time.Now()
	for sessionID, connected := range w.sessions {
		connected.interest, connected.lastPublished, connected.asteroids = make(map[string]relevanceTier), make(map[string]uint64), make(map[string]bool)
		movementState := w.initialInterest(&connected, now)
		asteroids, activeMining := w.initialAsteroidInterest(&connected, now)
		w.sessions[sessionID] = connected
		account := w.progression[connected.accountID]
		ctx.Send(connected.actor, worldRecoveryStarted{})
		ctx.Send(connected.actor, worldResynchronized{movement: movementState, asteroids: asteroids, mining: playerMiningUpdate(w.miners[connected.shipID]), cargo: cargoUpdate(w.miners[connected.shipID]), progression: ProgressionUpdate{Credits: account.Credits, LifetimeScore: account.LifetimeScore}, activeMining: activeMining, personalMap: account.PersonalMap.Clone()})
		// Refresh the complete player-facing station state after the flight
		// snapshot so recovery cannot leave hangar, journal, title, or statistic
		// data stale in the connected client.
		w.publishStationState(ctx, connected)
	}
}

func (w *worldActor) safeLogout(ctx *actor.Context, request requestSafeLogout) {
	connected, ok := w.sessions[request.sessionID]
	if !ok {
		return
	}
	state := w.ships[connected.shipID].At(time.Now())
	player := w.miners[connected.shipID]
	biome, _ := w.cells.BiomeAt(state.Position)
	resistance := 0.0
	definitionID := w.shipDefinitions[connected.shipID]
	for _, definition := range w.content.Active().Public().Ships {
		if definition.ID == definitionID {
			resistance = definition.RadiationResistance
			break
		}
	}
	if reason := safeLogoutReason(state, player, biome.Radiation, resistance); reason != "" {
		ctx.Send(connected.actor, SafeLogoutResult{Reason: reason})
		return
	}
	delete(w.sessions, request.sessionID)
	delete(w.accounts, connected.accountID)
	w.disconnected[connected.shipID] = time.Now().Add(w.config.DisconnectGrace)
	delete(w.autopilot, connected.shipID)
	w.grid.Remove(connected.shipID)
	for sessionID, observer := range w.sessions {
		if _, visible := observer.interest[connected.shipID]; visible {
			w.leaveInterest(ctx, &observer, connected.shipID)
		}
		w.sessions[sessionID] = observer
	}
	ctx.Send(connected.actor, SafeLogoutResult{Accepted: true})
}

func safeLogoutReason(state movement.State, player *mining.Player, radiation, resistance float64) string {
	if state.Speed != 0 {
		return "ship must be stationary"
	}
	if player != nil && (player.MiningIntent || player.MiningActive) {
		return "ship must not be mining"
	}
	if radiation > resistance {
		return "ship is taking radiation damage"
	}
	return ""
}

func (w *worldActor) startTravel(ctx *actor.Context, sessionID string, connected worldSession, destination movement.Point, at time.Time, autopilotID string) bool {
	state := w.ships[connected.shipID].At(at)
	if _, active := w.expeditions[connected.shipID]; !active && destination != w.cells.World().Station {
		if w.accountHasPendingInsurance(connected.accountID) {
			return false
		}
		if state.Position != w.cells.World().Station || state.Speed != 0 {
			return false
		}
		account := w.progression[connected.accountID]
		selected, usable := account.Ships[account.SelectedShipID]
		if !usable || !selected.Usable {
			return false
		}
		if _, exists := w.content.Active().Ship(account.SelectedShipID); !exists {
			return false
		}
		w.shipDefinitions[connected.shipID] = account.SelectedShipID
		w.applyMinerBalance(connected.shipID, w.miners[connected.shipID])
		w.expeditions[connected.shipID] = &expedition{StartedAt: at, LastPosition: state.Position, ShipDefinitionID: account.SelectedShipID, Extracted: make(map[string]uint32)}
		ctx.Send(connected.actor, StationStateUpdate{Docked: false, Account: account.Clone(), Achievements: w.content.Active().Public().Achievements})
	}
	state.Destination, state.Speed, state.UpdatedAt = destination, w.activeShipSpeed(connected.shipID), at
	if state.Position == state.Destination {
		state.Speed = 0
	}
	if autopilotID != "" && state.Speed > 0 {
		w.autopilot[connected.shipID] = autopilotID
	} else {
		delete(w.autopilot, connected.shipID)
	}
	w.ships[connected.shipID] = state
	w.versions[connected.shipID]++
	w.publishMovementImmediate(ctx, sessionID, connected.shipID, state)
	return true
}

func (w *worldActor) publishMovementImmediate(ctx *actor.Context, movingSessionID string, shipID string, state movement.State) {
	update := w.movementUpdate(shipID, state)
	for sessionID, connected := range w.sessions {
		if sessionID == movingSessionID {
			continue
		}
		if _, interested := connected.interest[shipID]; !interested {
			continue
		}
		ctx.Send(connected.actor, update)
		connected.lastPublished[shipID] = w.versions[shipID]
		w.sessions[sessionID] = connected
	}
}

func (w *worldActor) publishStationState(ctx *actor.Context, connected worldSession) {
	account, ok := w.progression[connected.accountID]
	if !ok {
		return
	}
	ctx.Send(connected.actor, StationStateUpdate{Docked: w.accountDocked(connected.accountID), Account: account.Clone(), Achievements: w.content.Active().Public().Achievements})
}

func (w *worldActor) interruptAutopilot(ctx *actor.Context, sessionID string, shipID string, at time.Time) {
	if _, active := w.autopilot[shipID]; !active {
		return
	}
	state := w.ships[shipID].At(at)
	state.Destination, state.Speed, state.UpdatedAt = state.Position, 0, at
	w.ships[shipID] = state
	delete(w.autopilot, shipID)
	w.versions[shipID]++
	w.publishMovementImmediate(ctx, sessionID, shipID, state)
}

func (w *worldActor) movementUpdate(shipID string, state movement.State) MovementUpdate {
	title := ""
	if accountID := strings.TrimPrefix(shipID, "ship:"); accountID != shipID {
		title = strings.TrimSpace(w.progression[accountID].SelectedTitle)
	}
	if id, active := w.autopilot[shipID]; active && state.Speed > 0 {
		return MovementUpdate{ShipID: shipID, ShipDefinitionID: w.shipDefinitions[shipID], Title: title, State: state, Mode: protocol.AutopilotTravel, SavedDestinationID: id}
	}
	return MovementUpdate{ShipID: shipID, ShipDefinitionID: w.shipDefinitions[shipID], Title: title, State: state, Mode: protocol.OrdinaryTravel}
}

func (w *worldActor) beginPurchase(ctx *actor.Context, request purchaseShip) {
	connected, ok := w.sessions[request.sessionID]
	if !ok {
		return
	}
	accountID, shipID := connected.accountID, request.shipID
	reject := func(reason string) { ctx.Send(connected.actor, PurchaseResult{Reason: reason, ShipID: shipID}) }
	if w.accountHasPendingInsurance(accountID) {
		reject("insurance purchase is pending")
		return
	}
	if !w.accountDocked(accountID) {
		reject("ship is not docked at the station")
		return
	}
	a, ok := w.progression[accountID]
	if !ok {
		reject("account is not loaded")
		return
	}
	definition, ok := w.content.Active().Ship(shipID)
	if !ok {
		reject("unknown ship")
		return
	}
	if !progression.Unlocked(a, definition) {
		reject("ship is locked")
		return
	}
	if owned, ok := a.Ships[shipID]; ok && owned.Usable {
		reject("ship is already owned")
		return
	}
	if a.Credits < definition.CreditCost {
		reject("insufficient credits")
		return
	}
	b := [16]byte{}
	if _, err := cryptorand.Read(b[:]); err != nil {
		reject("could not create purchase operation")
		return
	}
	operationID := fmt.Sprintf("%x", b)
	p := persistence.Purchase{OperationID: operationID, AccountID: accountID, ShipID: shipID, Cost: definition.CreditCost, InsuranceIncluded: definition.InsuranceMode == "unlimited" || definition.InsuranceMode == "one_time_included"}
	ctx.Send(w.persistence, reservePurchase{purchase: p, replyTo: ctx.PID(), request: request, worldMetrics: w.metrics})
}

func (w *worldActor) finishPurchase(ctx *actor.Context, reserved purchaseReserved) {
	connected, ok := w.sessions[reserved.request.sessionID]
	if !ok {
		if reserved.accepted {
			ctx.Send(w.persistence, cancelPurchaseReservation{})
		}
		return
	}
	if !reserved.accepted {
		ctx.Send(connected.actor, PurchaseResult{Reason: "purchase persistence is busy; retry", ShipID: reserved.purchase.ShipID})
		return
	}
	a := w.progression[reserved.purchase.AccountID]
	beforeProgress := a.Clone()
	if a.Credits < reserved.purchase.Cost {
		ctx.Send(connected.actor, PurchaseResult{Reason: "insufficient credits", ShipID: reserved.purchase.ShipID})
		ctx.Send(w.persistence, cancelPurchaseReservation{})
		return
	}
	operationID, shipID, definitionCost := reserved.purchase.OperationID, reserved.purchase.ShipID, reserved.purchase.Cost
	a.Credits -= definitionCost
	s := a.Ships[shipID]
	s.Usable = true
	definition, _ := w.content.Active().Ship(shipID)
	s.Insured = definition.InsuranceMode == "unlimited" || definition.InsuranceMode == "one_time_included"
	if s.Discoveries == nil {
		s.Discoveries = map[string]struct{}{}
	}
	a.Ships[shipID] = s
	newlyEarned := progression.Evaluate(&a, w.content.Active().Public().Achievements)
	w.progression[reserved.purchase.AccountID] = a
	ctx.Send(w.persistence, persistPurchase{purchase: reserved.purchase})
	ctx.Send(w.persistence, persistAccountFacts{account: a.Clone()})
	ctx.Send(connected.actor, PurchaseResult{Accepted: true, OperationID: operationID, ShipID: shipID, Cost: definitionCost, Credits: a.Credits})
	ctx.Send(connected.actor, ProgressionUpdate{Credits: a.Credits, LifetimeScore: a.LifetimeScore})
	w.publishStationState(ctx, connected)
	for _, event := range progressionNotificationUpdates(beforeProgress, a, newlyEarned, w.content.Active().Public()) {
		ctx.Send(connected.actor, event)
	}
}

func (w *worldActor) beginInsurance(ctx *actor.Context, request buyInsurance) {
	connected, ok := w.sessions[request.sessionID]
	if !ok {
		return
	}
	reject := func(reason string) {
		ctx.Send(connected.actor, InsuranceResult{Reason: reason, ShipID: request.shipID})
	}
	if !w.accountDocked(connected.accountID) {
		reject("ship is not docked at the station")
		return
	}
	if w.accountHasPendingInsurance(connected.accountID) {
		reject("insurance purchase is already pending")
		return
	}
	account, ok := w.progression[connected.accountID]
	if !ok {
		reject("account is not loaded")
		return
	}
	definition, ok := w.content.Active().Ship(request.shipID)
	if !ok {
		reject("unknown ship")
		return
	}
	if definition.InsuranceMode == "never" {
		reject("this ship cannot be insured")
		return
	}
	if definition.InsuranceMode == "unlimited" {
		reject("this ship has unlimited insurance")
		return
	}
	ship, ok := account.Ships[request.shipID]
	if !ok || !ship.Usable {
		reject("ship is not owned")
		return
	}
	if ship.Insured {
		reject("ship is already insured")
		return
	}
	cost := gamecontent.InsuranceCost(definition)
	if cost == 0 {
		reject("insurance is unavailable for this ship")
		return
	}
	if account.Credits < cost {
		reject("insufficient credits")
		return
	}
	operationBytes := [16]byte{}
	if _, err := cryptorand.Read(operationBytes[:]); err != nil {
		reject("could not create insurance operation")
		return
	}
	if err := applyInsuranceToAccount(&account, request.shipID, cost); err != nil {
		reject(err.Error())
		return
	}
	operationID := fmt.Sprintf("%x", operationBytes)
	purchase := persistence.InsurancePurchase{OperationID: operationID, AccountID: connected.accountID, ShipID: request.shipID, Cost: cost, WorldApplied: true, CreditsAfter: account.Credits}
	if w.insurancePending == nil {
		w.insurancePending = make(map[insurancePendingKey]string)
	}
	w.progression[connected.accountID] = account
	w.insurancePending[insurancePendingKey{accountID: connected.accountID, shipID: request.shipID}] = purchase.OperationID
	// The world actor is authoritative: apply and report the insurance
	// transition before persistence. The persistence actor reconciles the
	// already-applied operation atomically and retries without charging twice.
	ctx.Send(w.persistence, applyInsurance{purchase: purchase, request: request, replyTo: ctx.PID(), worldMetrics: w.metrics})
	if w.recovery != nil {
		ctx.Send(w.recovery, storeWorldRecoverySnapshot{snapshot: w.recoverySnapshot(time.Now()), preserveProgression: map[string]struct{}{connected.accountID: {}}})
	}
	ctx.Send(connected.actor, InsuranceResult{Accepted: true, OperationID: operationID, ShipID: request.shipID, Cost: cost, Credits: account.Credits, Insured: true})
	ctx.Send(connected.actor, ProgressionUpdate{Credits: account.Credits, LifetimeScore: account.LifetimeScore})
	w.publishStationState(ctx, connected)
}

func (w *worldActor) accountHasPendingInsurance(accountID string) bool {
	for key := range w.insurancePending {
		if key.accountID == accountID {
			return true
		}
	}
	return false
}

func applyInsuranceToAccount(account *persistence.Account, shipID string, cost uint64) error {
	ship, ok := account.Ships[shipID]
	if !ok || !ship.Usable {
		return errors.New("ship is not owned")
	}
	if ship.Insured {
		return errors.New("ship is already insured")
	}
	if account.Credits < cost {
		return persistence.ErrInsufficientCredits
	}
	account.Credits -= cost
	ship.Insured = true
	account.Ships[shipID] = ship
	return nil
}

func (w *worldActor) finishInsurance(ctx *actor.Context, applied insuranceApplied) {
	delete(w.insurancePending, insurancePendingKey{accountID: applied.purchase.AccountID, shipID: applied.purchase.ShipID})
	if applied.purchase.WorldApplied {
		// The authoritative transition and client result were sent from
		// beginInsurance. This message only closes the in-memory persistence
		// barrier after the idempotent durable record is accepted.
		return
	}
	connected, connectedExists := w.sessions[applied.request.sessionID]
	if applied.err != nil {
		if connectedExists {
			ctx.Send(connected.actor, InsuranceResult{Reason: applied.err.Error(), ShipID: applied.purchase.ShipID, Cost: applied.purchase.Cost})
		}
		return
	}
	accountID := applied.purchase.AccountID
	account, ok := w.progression[accountID]
	if !ok {
		if connectedExists {
			ctx.Send(connected.actor, InsuranceResult{Reason: "account is not loaded", ShipID: applied.purchase.ShipID})
		}
		return
	}
	if err := applyInsuranceToAccount(&account, applied.purchase.ShipID, applied.purchase.Cost); err != nil {
		if connectedExists {
			ctx.Send(connected.actor, InsuranceResult{Reason: err.Error(), ShipID: applied.purchase.ShipID})
		}
		return
	}
	w.progression[accountID] = account
	ctx.Send(w.persistence, persistAccountFacts{account: account.Clone()})
	if w.recovery != nil {
		wSnapshot := w.recoverySnapshot(time.Now())
		ctx.Send(w.recovery, storeWorldRecoverySnapshot{snapshot: wSnapshot, preserveProgression: map[string]struct{}{accountID: {}}})
	}
	if connectedExists {
		ctx.Send(connected.actor, InsuranceResult{Accepted: true, OperationID: applied.result.OperationID, ShipID: applied.result.ShipID, Cost: applied.result.Cost, Credits: applied.result.Credits, Insured: true})
		ctx.Send(connected.actor, ProgressionUpdate{Credits: account.Credits, LifetimeScore: account.LifetimeScore})
		w.publishStationState(ctx, connected)
	}
}

func (w *worldActor) accountDocked(accountID string) bool {
	sessionID, ok := w.accounts[accountID]
	if !ok {
		return false
	}
	connected, ok := w.sessions[sessionID]
	if !ok {
		return false
	}
	state, ok := w.ships[connected.shipID]
	return ok && state.Speed == 0 && state.Position == w.cells.World().Station && w.expeditions[connected.shipID] == nil
}

func (w *worldActor) publishSocial(ctx *actor.Context, loaded socialProgressionLoaded) {
	connected, ok := w.sessions[loaded.request.sessionID]
	if !ok || loaded.err != nil {
		return
	}
	byID := map[string]persistence.Account{}
	for _, a := range loaded.accounts {
		byID[a.AccountID] = a
	}
	for id, a := range w.progression {
		byID[id] = a
	}
	if loaded.request.profileAccountID != "" {
		if a, ok := byID[loaded.request.profileAccountID]; ok {
			ctx.Send(connected.actor, ProfileResult{Profile: progression.PublicProfile(a, a.DisplayName, ""), RequestID: loaded.request.profileRequestID})
		}
		return
	}
	q := loaded.request.leaderboard
	if q == nil {
		return
	}
	category := progression.Category(q.Category)
	switch category {
	case progression.LifetimeScore, progression.ShipsCollected, progression.DiscoveriesCollected, progression.FurthestExpedition, progression.LargestCargoHaul:
	default:
		return
	}
	entries := make([]progression.LeaderboardEntry, 0, len(byID))
	for id, a := range byID {
		entries = append(entries, progression.LeaderboardEntry{AccountID: id, Profile: progression.PublicProfile(a, a.DisplayName, "")})
	}
	ranks := progression.Leaderboard(category, entries)
	nearby := q.NearbyAccountID
	if nearby == "" {
		nearby = connected.accountID
	}
	radius := min(int(q.Radius), 10)
	if radius == 0 {
		radius = 2
	}
	ranks = progression.Nearby(ranks, nearby, radius)
	ctx.Send(connected.actor, LeaderboardResult{Category: q.Category, Ranks: ranks, RequesterAccountID: connected.accountID})
}

func (w *worldActor) finishUniverseEntry(ctx *actor.Context, request pendingUniverseEntry, account persistence.Account) {
	identity := request.identity
	if previous := w.authoritySequences[identity.AccountID]; request.sequence != 0 && previous >= request.sequence {
		ctx.Send(request.session, universeEntryRejected{reason: "a newer session is already active"})
		return
	}
	if strings.HasPrefix(identity.DisplayName, "Steam player ") && account.DisplayName != "" {
		identity.DisplayName = account.DisplayName
	}
	account.DisplayName = identity.DisplayName
	w.ensureUsableSelectedShip(&account)
	w.progression[identity.AccountID] = account
	ctx.Send(w.persistence, persistAccountFacts{account: account.Clone()})
	shipID := "ship:" + identity.AccountID
	now := time.Now()
	if _, exists := w.ships[shipID]; !exists {
		w.ships[shipID] = movement.State{Position: w.cells.World().Station, Destination: w.cells.World().Station, UpdatedAt: now}
		w.shipDefinitions[shipID] = account.SelectedShipID
		w.versions[shipID] = 1
	}
	w.grid.Upsert(shipID, w.ships[shipID].At(now).Position)
	delete(w.disconnected, shipID)
	if previousID, exists := w.accounts[identity.AccountID]; exists {
		if previous, live := w.sessions[previousID]; live {
			ctx.Send(previous.actor, sessionReplaced{})
			delete(w.sessions, previousID)
		}
	}
	w.ensureMiner(shipID)
	connected := worldSession{accountID: identity.AccountID, shipID: shipID, actor: request.session, interest: make(map[string]relevanceTier), lastPublished: make(map[string]uint64), asteroids: make(map[string]bool)}
	w.accounts[identity.AccountID] = identity.SessionID
	if request.sequence != 0 {
		w.authoritySequences[identity.AccountID] = request.sequence
	}
	w.sessions[identity.SessionID] = connected
	w.syncWorldCells(ctx, now)
	w.updateAsteroidPositions(now)
	connected = w.sessions[identity.SessionID]
	movementState := w.initialInterest(&connected, now)
	asteroids, activeMining := w.initialAsteroidInterest(&connected, now)
	w.sessions[identity.SessionID] = connected
	position := w.ships[shipID].At(now).Position
	wireX, wireY := movement.Quantize(position)
	w.reveal(ctx, identity.AccountID, position, false)
	account = w.progression[identity.AccountID]
	biome, _ := w.cells.BiomeAt(position)
	world := w.cells.World()
	ctx.Send(request.session, universeEntered{state: session.InitialState{
		Identity: identity,
		Content:  sessionContent(w.content.Active().Public()),
		World: session.WorldSnapshot{UniverseID: world.ID, PlayerShipID: shipID, X: int64(wireX), Y: int64(wireY), CurrentBiomeID: biome.ID, InSafeZone: w.cells.IsSafe(position), World: session.WorldDefinition{
			ID: world.ID, StationID: world.StationID, StationName: world.StationName, StationVisual: world.StationVisual, StationX: world.Station.X, StationY: world.Station.Y, SafeZoneRadius: world.SafeZoneRadius,
		}},
		Progression: session.AccountProgression{Credits: account.Credits, LifetimeScore: account.LifetimeScore},
	}, movement: movementState, asteroids: asteroids, mining: playerMiningUpdate(w.miners[shipID]), cargo: cargoUpdate(w.miners[shipID]), progression: ProgressionUpdate{Credits: account.Credits, LifetimeScore: account.LifetimeScore}, activeMining: activeMining, personalMap: account.PersonalMap.Clone()})
	w.publishStationState(ctx, connected)
}

func (w *worldActor) ensureUsableSelectedShip(account *persistence.Account) {
	if account.Ships == nil {
		account.Ships = make(map[string]persistence.Ship)
	}
	if account.Discoveries == nil {
		account.Discoveries = make(map[string]struct{})
	}
	for id, ship := range account.Ships {
		if definition, ok := w.content.Active().Ship(id); ok && definition.InsuranceMode == "unlimited" {
			ship.Insured = true
			account.Ships[id] = ship
		}
	}
	selected, ok := account.Ships[account.SelectedShipID]
	if account.SelectedShipID == "" || !ok || !selected.Usable {
		selectedID := ""
		for id, ship := range account.Ships {
			if ship.Usable && (selectedID == "" || id < selectedID) {
				selectedID = id
			}
		}
		if selectedID != "" {
			account.SelectedShipID = selectedID
			return
		}
		starter := account.Ships["starter"]
		starter.Usable = true
		starter.Insured = true
		if starter.Discoveries == nil {
			starter.Discoveries = make(map[string]struct{})
		}
		account.Ships["starter"] = starter
		account.SelectedShipID = "starter"
	}
}

func (w *worldActor) stepRepair(ctx *actor.Context, elapsed time.Duration) {
	if elapsed <= 0 {
		return
	}
	seconds := elapsed.Seconds()
	for shipID, player := range w.miners {
		if w.expeditions[shipID] != nil || player.Hull >= player.MaxHull || player.HullRepairPerSecond <= 0 {
			continue
		}
		state := w.ships[shipID]
		// Exact position equality is intentional: it matches the arrival
		// condition in the world tick and in finishExpedition. A radius check
		// would silently change docking semantics and could repair ships that
		// are merely near the station without having docked.
		if state.Position != w.cells.World().Station {
			continue
		}
		previous := player.Hull
		player.Hull = min(player.MaxHull, player.Hull+player.HullRepairPerSecond*seconds)
		if player.Hull == previous {
			continue
		}
		if sessionID, live := w.accounts[strings.TrimPrefix(shipID, "ship:")]; live {
			if connected, exists := w.sessions[sessionID]; exists {
				ctx.Send(connected.actor, playerMiningUpdate(player))
			}
		}
	}
}

func (w *worldActor) stepRadiation(ctx *actor.Context, now time.Time, elapsed time.Duration) {
	for shipID, journey := range w.expeditions {
		if journey == nil {
			continue
		}
		player := w.miners[shipID]
		state, exists := w.ships[shipID]
		if player == nil || !exists {
			continue
		}
		biome, known := w.cells.BiomeAt(state.Position)
		definition, authored := w.content.Active().Ship(journey.ShipDefinitionID)
		if !known || !authored {
			continue
		}
		oldHull, oldRadiation := player.Hull, player.RadiationExposure
		player.RadiationExposure = biome.Radiation
		player.Hull = radiationHull(player.Hull, biome.Radiation, definition.RadiationResistance, biome.RadiationDamagePerSecond, w.cells.IsSafe(state.Position), elapsed.Seconds())
		if oldHull != player.Hull || oldRadiation != player.RadiationExposure {
			for _, connected := range w.sessions {
				if connected.shipID == shipID {
					ctx.Send(connected.actor, playerMiningUpdate(player))
					break
				}
			}
		}
		if player.Hull == 0 {
			w.destroyShip(ctx, shipID, now, definition)
		}
	}
}

func boundedSimulationElapsed(previous, now time.Time) time.Duration {
	if previous.IsZero() || !now.After(previous) {
		return 0
	}
	return min(now.Sub(previous), maxSimulationStep)
}

func radiationHull(hull, radiation, resistance, damagePerSecond float64, safeZone bool, seconds float64) float64 {
	return SimulationRadiationHull(hull, radiation, resistance, damagePerSecond, safeZone, seconds)
}

// SimulationRadiationHull is the authoritative pure radiation rule shared with
// the maintained accelerated gameplay simulator.
func SimulationRadiationHull(hull, radiation, resistance, damagePerSecond float64, safeZone bool, seconds float64) float64 {
	if safeZone || radiation <= resistance || seconds <= 0 {
		return hull
	}
	return max(0, hull-damagePerSecond*seconds)
}

func (w *worldActor) destroyShip(ctx *actor.Context, shipID string, now time.Time, definition gamecontent.Ship) {
	journey := w.expeditions[shipID]
	if journey == nil {
		return
	}
	deathPosition := w.ships[shipID].At(now).Position
	accountID := strings.TrimPrefix(shipID, "ship:")
	w.finishExpedition(ctx, shipID, now, false)
	account := w.progression[accountID]
	ship := account.Ships[journey.ShipDefinitionID]
	insured, remainsInsured := insuranceOutcome(definition.InsuranceMode, ship.Insured)
	if insured {
		ship.Usable = true
		ship.Insured = remainsInsured
	} else {
		ship.Usable = false
		ship.Insured = false
	}
	account.Ships[journey.ShipDefinitionID] = ship
	account.Statistics.Deaths++
	deathMarker := automaticDeathMarker(account.Statistics.Deaths, deathPosition)
	if account.PersonalMap.Markers == nil {
		account.PersonalMap.Markers = make(map[string]exploration.SavedCoordinate)
	}
	account.PersonalMap.Markers[deathMarker.ID] = deathMarker
	w.ensureUsableSelectedShip(&account)
	w.progression[accountID] = account
	player := w.miners[shipID]
	player.Cargo, player.CargoUsed = make(map[string]uint32), 0
	delete(w.cargoOrigins, shipID)
	w.shipDefinitions[shipID] = account.SelectedShipID
	w.applyMinerBalance(shipID, player)
	if insured {
		player.Hull = player.MaxHull * definition.RecoveryHullPercent
		player.Energy = player.BatteryCapacity * definition.RecoveryEnergyPercent
	} else {
		player.Hull = player.MaxHull
		player.Energy = player.BatteryCapacity
	}
	state := w.ships[shipID]
	state.Position, state.Destination, state.Speed, state.UpdatedAt = w.cells.World().Station, w.cells.World().Station, 0, now
	w.ships[shipID] = state
	delete(w.autopilot, shipID)
	w.versions[shipID]++
	// The recovery actor receives this complete post-transition snapshot before
	// persistence and session completion messages. Its mailbox ordering ensures
	// a restarted WorldActor cannot load the older periodic expedition state.
	ctx.Send(w.recovery, storeWorldRecoverySnapshot{snapshot: w.recoverySnapshot(now), preserveProgression: map[string]struct{}{accountID: {}}})
	ctx.Send(w.persistence, persistAccountFacts{account: account.Clone()})
	ctx.Send(w.persistence, persistCoordinate{accountID: accountID, kind: persistence.Marker, value: deathMarker})
	if sessionID, live := w.accounts[accountID]; live {
		if connected, exists := w.sessions[sessionID]; exists {
			ctx.Send(connected.actor, DeathNotice{ShipID: journey.ShipDefinitionID, ReplacementShipID: account.SelectedShipID, Recovered: insured, CargoLost: true, RecoveryHull: player.Hull, RecoveryEnergy: player.Energy, Reason: "radiation exposure", ShipStatistics: persistence.Statistics{Expeditions: ship.Expeditions, Distance: ship.Distance, CargoUnits: ship.CargoUnits, LargestCargoHaul: ship.LargestCargoHaul}})
			ctx.Send(connected.actor, PersonalMapUpdate{Map: account.PersonalMap.Clone()})
			ctx.Send(connected.actor, playerMiningUpdate(player))
			ctx.Send(connected.actor, cargoUpdate(player))
			w.publishStationState(ctx, connected)
		}
	}
}

func automaticDeathMarker(deaths uint64, position movement.Point) exploration.SavedCoordinate {
	return exploration.SavedCoordinate{
		ID:    fmt.Sprintf("death-%d", deaths),
		Label: fmt.Sprintf("Wreck #%d", deaths),
		Point: position,
	}
}

func insuranceOutcome(mode string, currentlyInsured bool) (recovered, remainsInsured bool) {
	return SimulationInsuranceOutcome(mode, currentlyInsured)
}

// SimulationInsuranceOutcome is the authoritative pure insurance transition
// shared with the maintained accelerated gameplay simulator.
func SimulationInsuranceOutcome(mode string, currentlyInsured bool) (recovered, remainsInsured bool) {
	switch mode {
	case "unlimited":
		return true, true
	case "one_time_included":
		return currentlyInsured, false
	default:
		return false, false
	}
}

func (w *worldActor) finishExpedition(ctx *actor.Context, shipID string, now time.Time, publishSummary bool) {
	journey := w.expeditions[shipID]
	if journey == nil {
		return
	}
	delete(w.expeditions, shipID)
	accountID, ok := strings.CutPrefix(shipID, "ship:")
	if !ok {
		return
	}
	account := w.progression[accountID]
	beforeProgress := account.Clone()
	duration := uint64(max(int64(0), now.Sub(journey.StartedAt).Milliseconds()))
	player := w.miners[shipID]
	account.Statistics.Expeditions++
	account.Statistics.DurationMillis += duration
	account.Statistics.Distance += journey.Distance
	account.Statistics.FurthestPoint = max(account.Statistics.FurthestPoint, journey.FurthestPoint)
	var extracted uint64
	for resourceID, quantity := range journey.Extracted {
		extracted += uint64(quantity)
		account.Discoveries[resourceID] = struct{}{}
	}
	account.Statistics.CargoUnits += extracted
	account.Statistics.LargestCargoHaul = max(account.Statistics.LargestCargoHaul, extracted)
	ship := account.Ships[journey.ShipDefinitionID]
	if ship.Discoveries == nil {
		ship.Discoveries = make(map[string]struct{})
	}
	for resourceID := range journey.Extracted {
		ship.Discoveries[resourceID] = struct{}{}
	}
	ship.Expeditions++
	ship.DurationMillis += duration
	ship.Distance += journey.Distance
	ship.CargoUnits += extracted
	ship.LargestCargoHaul = max(ship.LargestCargoHaul, extracted)
	account.Ships[journey.ShipDefinitionID] = ship
	newlyEarned := progression.Evaluate(&account, w.content.Active().Public().Achievements)
	w.progression[accountID] = account
	player.StopMining()
	player.SelectTarget("")
	player.Energy = player.BatteryCapacity
	player.RadiationExposure = 0
	// Hull repair is over time while docked, not instant.
	if publishSummary {
		if sessionID, live := w.accounts[accountID]; live {
			if connected, exists := w.sessions[sessionID]; exists {
				ctx.Send(connected.actor, playerMiningUpdate(player))
				ctx.Send(connected.actor, cargoUpdate(player))
				newDiscoveries := make([]string, 0)
				for resourceID := range account.Discoveries {
					if _, known := beforeProgress.Discoveries[resourceID]; !known {
						newDiscoveries = append(newDiscoveries, resourceID)
					}
				}
				var cargoValue uint64
				prices := make(map[string]uint32)
				for _, resource := range w.content.Active().Public().Resources {
					prices[resource.ID] = resource.CreditValue
				}
				for resourceID, quantity := range player.Cargo {
					cargoValue += uint64(quantity) * uint64(prices[resourceID])
				}
				discoveries := make([]string, 0, len(account.Discoveries))
				for id := range account.Discoveries {
					discoveries = append(discoveries, id)
				}
				shipFacts := account.Ships[journey.ShipDefinitionID]
				shipStats := persistence.Statistics{Expeditions: shipFacts.Expeditions, DurationMillis: shipFacts.DurationMillis, CargoUnits: shipFacts.CargoUnits, CreditsEarned: shipFacts.CreditsEarned, Distance: shipFacts.Distance, LargestCargoHaul: shipFacts.LargestCargoHaul}
				ctx.Send(connected.actor, ExpeditionSummaryUpdate{Summary: protocol.ExpeditionSummary{ID: fmt.Sprintf("%s:%d", accountID, account.Statistics.Expeditions), ShipID: journey.ShipDefinitionID, CompletedAt: now, DurationMillis: duration, Distance: journey.Distance, FurthestPoint: journey.FurthestPoint, Cargo: maps.Clone(player.Cargo), NewDiscoveryIDs: newDiscoveries, AchievementIDs: append([]string(nil), newlyEarned...), ExpeditionNumber: account.Statistics.Expeditions, Credits: account.Credits, LifetimeScore: account.LifetimeScore, CargoCreditValue: cargoValue, AccountStatistics: account.Statistics, ShipStatistics: shipStats, AchievementProgress: authoritativeAchievementProgress(account, w.content.Active().Public().Achievements), DiscoveryIDs: discoveries}})
				if w.ships[shipID].At(now).Position == w.cells.World().Station {
					w.publishStationState(ctx, connected)
				}
				for _, event := range progressionNotificationUpdates(beforeProgress, account, newlyEarned, w.content.Active().Public()) {
					ctx.Send(connected.actor, event)
				}
			}
		}
	}
	if publishSummary && w.recovery != nil {
		ctx.Send(w.recovery, storeWorldRecoverySnapshot{snapshot: w.recoverySnapshot(now), preserveProgression: map[string]struct{}{accountID: {}}})
	}
	ctx.Send(w.persistence, persistAccountFacts{account: account.Clone()})
}

func authoritativeAchievementProgress(account persistence.Account, definitions []gamecontent.Achievement) []protocol.AchievementProgress {
	result := make([]protocol.AchievementProgress, 0, len(definitions))
	for _, definition := range definitions {
		current := progression.AchievementValue(account, definition.Condition)
		_, earned := account.Achievements[definition.ID]
		result = append(result, protocol.AchievementProgress{ID: definition.ID, Current: current, Threshold: definition.Threshold, Earned: earned})
	}
	return result
}

func (w *worldActor) reveal(ctx *actor.Context, accountID string, position movement.Point, notify bool) {
	account := w.progression[accountID]
	tile := exploration.TileAt(position, w.explorationTileSize)
	_, tileKnown := account.PersonalMap.Tiles[tile]
	biome, biomeKnown := w.cells.BiomeAt(position)
	_, hasBiome := account.PersonalMap.Biomes[biome.ID]
	if tileKnown && (!biomeKnown || hasBiome) {
		return
	}
	account.PersonalMap.Tiles[tile] = struct{}{}
	biomeID := ""
	if biomeKnown {
		account.PersonalMap.Biomes[biome.ID] = struct{}{}
		biomeID = biome.ID
	}
	w.progression[accountID] = account
	ctx.Send(w.persistence, persistExploration{update: persistence.ExplorationUpdate{AccountID: accountID, Tile: tile, BiomeID: biomeID}})
	if notify {
		if sessionID, ok := w.accounts[accountID]; ok {
			if connected, live := w.sessions[sessionID]; live {
				ctx.Send(connected.actor, PersonalMapUpdate{Map: account.PersonalMap.Clone()})
			}
		}
	}
}

type PersonalMapUpdate struct{ Map exploration.Map }

func (w *worldActor) sellCargo(ctx *actor.Context, sessionID string, now time.Time) {
	connected, exists := w.sessions[sessionID]
	if !exists {
		return
	}
	reject := func(reason string) { ctx.Send(connected.actor, SaleResult{Reason: reason}) }
	if w.accountHasPendingInsurance(connected.accountID) {
		reject("insurance purchase is pending")
		return
	}
	state := w.ships[connected.shipID].At(now)
	player := w.miners[connected.shipID]
	if state.Speed != 0 || state.Position != w.cells.World().Station || player.MiningActive {
		reject("ship is not docked at the station")
		return
	}
	if player.CargoUsed == 0 || len(player.Cargo) == 0 {
		reject("cargo is empty")
		return
	}
	prices := make(map[string]uint32)
	for _, resource := range w.content.Active().Public().Resources {
		prices[resource.ID] = resource.CreditValue
	}
	var earned uint64
	var units uint64
	for resourceID, quantity := range player.Cargo {
		price, exists := prices[resourceID]
		if !exists || price == 0 {
			reject("cargo contains an unknown resource")
			return
		}
		line := uint64(quantity) * uint64(price)
		if math.MaxUint64-earned < line {
			reject("cargo value exceeds supported range")
			return
		}
		earned += line
		units += uint64(quantity)
	}
	if earned > math.MaxInt64 {
		reject("cargo value exceeds persistent range")
		return
	}
	if units != uint64(player.CargoUsed) {
		reject("cargo state is inconsistent")
		return
	}
	operationBytes := [16]byte{}
	if _, err := cryptorand.Read(operationBytes[:]); err != nil {
		reject("could not create sale operation")
		return
	}
	operationID := fmt.Sprintf("%x", operationBytes)
	account := w.progression[connected.accountID]
	beforeProgress := account.Clone()
	account.AccountID = connected.accountID
	if account.Credits > math.MaxInt64-earned || account.LifetimeScore > math.MaxInt64-earned {
		reject("account progression exceeds supported range")
		return
	}
	account.Credits += earned
	account.LifetimeScore += earned
	account.Statistics.CreditsEarned += earned
	newlyEarned := progression.Evaluate(&account, w.content.Active().Public().Achievements)
	for definitionID, resources := range w.cargoOrigins[connected.shipID] {
		ship := account.Ships[definitionID]
		for resourceID, quantity := range resources {
			ship.CreditsEarned += uint64(quantity) * uint64(prices[resourceID])
		}
		account.Ships[definitionID] = ship
	}
	delete(w.cargoOrigins, connected.shipID)
	w.progression[connected.accountID] = account
	player.Cargo = make(map[string]uint32)
	player.CargoUsed = 0
	result := SaleResult{Accepted: true, OperationID: operationID, CreditsEarned: earned, Credits: account.Credits, LifetimeScore: account.LifetimeScore}
	ctx.Send(connected.actor, cargoUpdate(player))
	ctx.Send(connected.actor, ProgressionUpdate{Credits: account.Credits, LifetimeScore: account.LifetimeScore})
	ctx.Send(connected.actor, result)
	w.publishStationState(ctx, connected)
	for _, event := range progressionNotificationUpdates(beforeProgress, account, newlyEarned, w.content.Active().Public()) {
		ctx.Send(connected.actor, event)
	}
	ctx.Send(w.persistence, persistSale{sale: persistence.Sale{OperationID: operationID, AccountID: connected.accountID, CreditsEarned: earned}, account: account.Clone()})
	ctx.Send(w.persistence, persistAccountFacts{account: account.Clone()})
	if w.recovery != nil {
		ctx.Send(w.recovery, storeWorldRecoverySnapshot{snapshot: w.recoverySnapshot(now), preserveProgression: map[string]struct{}{connected.accountID: {}}})
	}
}

func progressionNotificationUpdates(before, after persistence.Account, earned []string, content gamecontent.Public) []ProgressNotificationUpdate {
	var result []ProgressNotificationUpdate
	resourceNames := map[string]string{}
	for _, resource := range content.Resources {
		resourceNames[resource.ID] = resource.Name
	}
	for id := range after.Discoveries {
		if _, known := before.Discoveries[id]; !known {
			label := resourceNames[id]
			if label == "" {
				label = id
			}
			result = append(result, ProgressNotificationUpdate{ID: "discovery:" + id, Label: label, Kind: spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY})
		}
	}
	achievementByID := map[string]gamecontent.Achievement{}
	for _, definition := range content.Achievements {
		achievementByID[definition.ID] = definition
	}
	for _, id := range earned {
		definition := achievementByID[id]
		label := definition.Name
		if label == "" {
			label = id
		}
		result = append(result, ProgressNotificationUpdate{ID: "achievement:" + id, Label: label, Kind: spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_ACHIEVEMENT})
		if definition.Title != "" {
			result = append(result, ProgressNotificationUpdate{ID: "title:" + definition.Title, Label: definition.Title, Kind: spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_TITLE})
		}
		if definition.Condition == "discoveries" {
			result = append(result, ProgressNotificationUpdate{ID: "collection:" + id, Label: label, Kind: spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_COLLECTION_MILESTONE})
		}
		for _, ship := range content.Ships {
			if ship.RequiredAchievementID == id {
				result = append(result, ProgressNotificationUpdate{ID: "ship:" + ship.ID, Label: ship.Name, Kind: spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_SHIP_UNLOCK})
			}
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (w *worldActor) activeShipSpeed(shipID string) float64 {
	definitionID, exists := w.shipDefinitions[shipID]
	if !exists {
		return 0
	}
	ship, exists := w.content.Active().Ship(definitionID)
	if !exists {
		return 0
	}
	return ship.Speed
}

func (w *worldActor) applyActiveShipBalance(now time.Time) {
	for id, state := range w.ships {
		speed := w.activeShipSpeed(id)
		if state.Speed <= 0 || state.Speed == speed {
			continue
		}
		state = state.At(now)
		state.Speed = speed
		state.UpdatedAt = now
		w.ships[id] = state
		w.versions[id]++
	}
}

func sessionContent(value gamecontent.Public) session.PublicContent {
	return value.SessionContent()
}

func (w *worldActor) initialInterest(connected *worldSession, now time.Time) []MovementUpdate {
	observer := w.ships[connected.shipID].At(now).Position
	updates := make([]MovementUpdate, 0)
	for _, shipID := range w.grid.Candidates(observer, w.config.FarRadius) {
		state := w.ships[shipID].At(now)
		distance := math.Hypot(state.Position.X-observer.X, state.Position.Y-observer.Y)
		if distance > w.config.FarRadius {
			continue
		}
		connected.interest[shipID] = w.tier(distance)
		connected.lastPublished[shipID] = w.versions[shipID]
		updates = append(updates, w.movementUpdate(shipID, state))
	}
	return updates
}

func (w *worldActor) recalculateInterest(ctx *actor.Context, connected *worldSession, now time.Time) {
	observer := w.ships[connected.shipID].At(now).Position
	leaveRadius := w.config.FarRadius * (1 + w.config.LeaveHysteresis)
	candidates := make(map[string]struct{})
	for _, shipID := range w.grid.Candidates(observer, leaveRadius) {
		candidates[shipID] = struct{}{}
	}
	for shipID := range connected.interest {
		candidates[shipID] = struct{}{}
	}
	for shipID := range candidates {
		state, exists := w.ships[shipID]
		if !exists {
			w.leaveInterest(ctx, connected, shipID)
			continue
		}
		state = state.At(now)
		distance := math.Hypot(state.Position.X-observer.X, state.Position.Y-observer.Y)
		_, wasInterested := connected.interest[shipID]
		if !relevantAtDistance(distance, wasInterested, w.config) {
			if wasInterested {
				w.leaveInterest(ctx, connected, shipID)
			}
			continue
		}
		connected.interest[shipID] = w.tier(distance)
		if !wasInterested {
			ctx.Send(connected.actor, w.movementUpdate(shipID, state))
			connected.lastPublished[shipID] = w.versions[shipID]
		}
	}
}

func relevantAtDistance(distance float64, wasInterested bool, config InterestConfig) bool {
	limit := config.FarRadius
	if wasInterested {
		limit *= 1 + config.LeaveHysteresis
	}
	return distance <= limit
}

func (w *worldActor) leaveInterest(ctx *actor.Context, connected *worldSession, shipID string) {
	delete(connected.interest, shipID)
	delete(connected.lastPublished, shipID)
	ctx.Send(connected.actor, EntityLeft{EntityID: shipID})
}

func (w *worldActor) publishDueMovement(ctx *actor.Context, connected *worldSession, now time.Time) {
	for shipID, tier := range connected.interest {
		if connected.lastPublished[shipID] >= w.versions[shipID] {
			continue
		}
		if !updateDue(tier, w.tick, w.config) {
			continue
		}
		ctx.Send(connected.actor, w.movementUpdate(shipID, w.ships[shipID].At(now)))
		connected.lastPublished[shipID] = w.versions[shipID]
	}
}

func updateDue(tier relevanceTier, tick uint64, config InterestConfig) bool {
	interval := config.FarUpdateEveryTicks
	if tier == relevanceNear {
		interval = config.NearUpdateEveryTicks
	}
	return tick%interval == 0
}

func (w *worldActor) expireDisconnected(ctx *actor.Context, now time.Time) {
	for shipID, deadline := range w.disconnected {
		if now.Before(deadline) {
			continue
		}
		delete(w.disconnected, shipID)
		delete(w.ships, shipID)
		delete(w.shipDefinitions, shipID)
		delete(w.miners, shipID)
		delete(w.expeditions, shipID)
		delete(w.cargoOrigins, shipID)
		delete(w.versions, shipID)
		delete(w.autopilot, shipID)
		if accountID, ok := strings.CutPrefix(shipID, "ship:"); ok {
			delete(w.progression, accountID)
		}
		w.grid.Remove(shipID)
		for sessionID, connected := range w.sessions {
			if _, exists := connected.interest[shipID]; exists {
				w.leaveInterest(ctx, &connected, shipID)
			}
			w.sessions[sessionID] = connected
		}
	}
}

func (w *worldActor) tier(distance float64) relevanceTier {
	if distance <= w.config.NearRadius {
		return relevanceNear
	}
	return relevanceFar
}

func validDestination(destination movement.Point) bool {
	return !math.IsNaN(destination.X) && !math.IsNaN(destination.Y) && !math.IsInf(destination.X, 0) && !math.IsInf(destination.Y, 0) &&
		math.Abs(destination.X) <= maxDestinationCoordinate && math.Abs(destination.Y) <= maxDestinationCoordinate
}
