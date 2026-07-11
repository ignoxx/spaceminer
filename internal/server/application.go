// Package server owns the bootable Hollywood actor system.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/coder/websocket"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"
	"github.com/mlange-42/ark/ecs"
)

var ErrAlreadyStarted = errors.New("server application already started")

type Config struct {
	ShutdownTimeout      time.Duration
	ListenAddress        string
	CompatibilityVersion uint64
}

func DefaultConfig() Config {
	return Config{
		ShutdownTimeout:      5 * time.Second,
		ListenAddress:        "127.0.0.1:8080",
		CompatibilityVersion: protocol.CurrentCompatibilityVersion,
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
	return nil
}

// Application owns the local Hollywood engine and its root WorldActor.
type Application struct {
	mu       sync.Mutex
	started  bool
	closing  bool
	engine   *actor.Engine
	world    *actor.PID
	sessions *actor.PID
	producer actor.Producer
	shutdown <-chan struct{}
	ready    chan struct{}
	stopped  chan struct{}
	closed   chan struct{}
	cleanup  sync.Once
}

const authoritativeShipSpeed = 120.0
const maxDestinationCoordinate = float64(math.MaxInt32) / movement.UnitsPerWireUnit

type MovementUpdate struct {
	ShipID string
	State  movement.State
}

func New() *Application {
	app := &Application{
		ready:   make(chan struct{}),
		stopped: make(chan struct{}),
		closed:  make(chan struct{}),
	}
	app.producer = newWorldActor(app.ready, app.stopped)
	return app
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
	a.world = engine.Spawn(a.producer, "world", actor.WithID("root"))
	a.sessions = engine.Spawn(newSessionSupervisor(a.world), "sessions", actor.WithID("root"))
	a.started = true
	return nil
}

func (a *Application) Ready() <-chan struct{} { return a.ready }

func (a *Application) Stopped() <-chan struct{} { return a.stopped }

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
		// Poison's context closes only when Hollywood has actually stopped the
		// actor. Keep caller cancellation separate so the outcome is unambiguous.
		worldShutdown := a.engine.Poison(a.world).Done()
		sessionShutdown := a.engine.Poison(a.sessions).Done()
		combined := make(chan struct{})
		go func() { <-sessionShutdown; <-worldShutdown; close(combined) }()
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
			a.engine = nil
		}
		a.mu.Unlock()
		close(a.closed)
	})
}

type worldActor struct {
	world       *ecs.World
	nextSession uint64
	ready       chan<- struct{}
	stopped     chan<- struct{}
	ships       map[string]movement.State
	sessions    map[string]worldSession
	ticker      actor.SendRepeater
}

type worldSession struct {
	shipID string
	actor  *actor.PID
}

type enterUniverse struct {
	localIdentity string
	session       *actor.PID
}
type universeEntered struct {
	state    session.InitialState
	movement []MovementUpdate
}
type universeEntryRejected struct{ reason string }
type moveTo struct {
	sessionID   string
	destination movement.Point
	at          time.Time
}
type leaveUniverse struct{ sessionID string }
type simulationTick struct{}

func newWorldActor(ready, stopped chan<- struct{}) actor.Producer {
	return func() actor.Receiver {
		return &worldActor{ready: ready, stopped: stopped, ships: make(map[string]movement.State), sessions: make(map[string]worldSession)}
	}
}

func (w *worldActor) Receive(ctx *actor.Context) {
	switch ctx.Message().(type) {
	case actor.Started:
		// The Ark world is created and remains reachable only inside WorldActor.
		w.world = ecs.NewWorld()
		w.ticker = ctx.SendRepeat(ctx.PID(), simulationTick{}, 100*time.Millisecond)
		close(w.ready)
	case actor.Stopped:
		w.ticker.Stop()
		w.world = nil
		close(w.stopped)
	case enterUniverse:
		request := ctx.Message().(enterUniverse)
		w.nextSession++
		identity, err := session.AuthenticateDevelopment(request.localIdentity, w.nextSession)
		if err != nil {
			ctx.Send(request.session, universeEntryRejected{reason: err.Error()})
			return
		}
		shipID := "ship:" + identity.AccountID
		now := time.Now()
		if _, exists := w.ships[shipID]; !exists {
			w.ships[shipID] = movement.State{UpdatedAt: now}
		}
		w.sessions[identity.SessionID] = worldSession{shipID: shipID, actor: request.session}
		movementState := make([]MovementUpdate, 0, len(w.ships))
		for id, ship := range w.ships {
			movementState = append(movementState, MovementUpdate{ShipID: id, State: ship.At(now)})
		}
		ctx.Send(request.session, universeEntered{state: session.InitialState{
			Identity: identity,
			Content:  session.PublicContent{Version: "development-1", Ships: []session.ShipDefinition{{ID: "starter", Name: "Starter Ship"}}},
			World:    session.WorldSnapshot{UniverseID: "shared-universe", PlayerShipID: shipID},
		}, movement: movementState})
	case moveTo:
		request := ctx.Message().(moveTo)
		connected, exists := w.sessions[request.sessionID]
		if !exists {
			return
		}
		if !validDestination(request.destination) {
			return
		}
		state := w.ships[connected.shipID].At(request.at)
		state.Destination, state.Speed, state.UpdatedAt = request.destination, authoritativeShipSpeed, request.at
		if state.Position == state.Destination {
			state.Speed = 0
		}
		w.ships[connected.shipID] = state
		update := MovementUpdate{ShipID: connected.shipID, State: state}
		w.publishMovement(ctx, update)
	case leaveUniverse:
		request := ctx.Message().(leaveUniverse)
		if _, exists := w.sessions[request.sessionID]; exists {
			delete(w.sessions, request.sessionID)
		}
	case simulationTick:
		now := time.Now()
		for shipID, state := range w.ships {
			wasMoving := state.Speed > 0
			state = state.At(now)
			w.ships[shipID] = state
			if wasMoving && state.Speed == 0 {
				// Arrival uses the same movement state as travel: start and
				// destination coincide and speed is zero.
				update := MovementUpdate{ShipID: shipID, State: state}
				w.publishMovement(ctx, update)
			}
		}
	}
}

func (w *worldActor) publishMovement(ctx *actor.Context, update MovementUpdate) {
	// Until spatial interest management materializes world cells, every session
	// in this single materialized universe is interested. Keeping the policy at
	// this boundary prevents movement producers from encoding that assumption.
	for _, subscriber := range w.sessions {
		ctx.Send(subscriber.actor, update)
	}
}

func validDestination(destination movement.Point) bool {
	return !math.IsNaN(destination.X) && !math.IsNaN(destination.Y) && !math.IsInf(destination.X, 0) && !math.IsInf(destination.Y, 0) &&
		math.Abs(destination.X) <= maxDestinationCoordinate && math.Abs(destination.Y) <= maxDestinationCoordinate
}
