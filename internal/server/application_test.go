package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/movement"

	"github.com/anthdm/hollywood/actor"
)

func TestApplicationLifecycle(t *testing.T) {
	app := New()
	if err := app.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	select {
	case <-app.Ready():
	case <-time.After(time.Second):
		t.Fatal("WorldActor did not become ready")
	}
	app.mu.Lock()
	engine := app.engine
	app.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := app.Close(ctx); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	select {
	case <-app.Stopped():
	case <-time.After(time.Second):
		t.Fatal("WorldActor did not report a clean stop")
	}
	if pid := engine.Registry.GetPID("world", "root"); pid != nil {
		t.Fatalf("WorldActor remained registered after shutdown: %v", pid)
	}
	if pid := engine.Registry.GetPID("sessions", "root"); pid != nil {
		t.Fatalf("session supervisor remained registered after shutdown: %v", pid)
	}

	if err := app.Close(ctx); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestWorldActorAppliesBalanceByShipDefinition(t *testing.T) {
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	starterPath := filepath.Join(source, "public/ships/starter.toml")
	data, err := os.ReadFile(starterPath)
	if err != nil {
		t.Fatal(err)
	}
	scout := strings.Replace(string(data), `id = "starter"`, `id = "scout"`, 1)
	scout = strings.Replace(scout, `name = "Starter Ship"`, `name = "Scout"`, 1)
	scout = strings.Replace(scout, "\nspeed = 120\n", "\nspeed = 240\n", 1)
	if err := os.WriteFile(filepath.Join(source, "public/ships/scout.toml"), []byte(scout), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := gamecontent.Load(source, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content, err := gamecontent.NewActivator(snapshot, snapshot.CompatibilityVersion())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	world := worldActor{
		content:         content,
		shipDefinitions: map[string]string{"ship:starter": "starter", "ship:scout": "scout"},
		ships: map[string]movement.State{
			"ship:starter": {Speed: 1, Destination: movement.Point{X: 1000}, UpdatedAt: now},
			"ship:scout":   {Speed: 1, Destination: movement.Point{X: 1000}, UpdatedAt: now},
		},
		versions: map[string]uint64{"ship:starter": 1, "ship:scout": 1},
	}
	world.applyActiveShipBalance(now)
	if got := world.ships["ship:starter"].Speed; got != 120 {
		t.Fatalf("starter speed = %v, want 120", got)
	}
	if got := world.ships["ship:scout"].Speed; got != 240 {
		t.Fatalf("scout speed = %v, want 240", got)
	}
}

func TestMoveToAdvancesAnalyticallyAndBroadcastsToBothSessions(t *testing.T) {
	app := startedTestApplication(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	first := connectWorldProbe(t, app, "first", "first")
	second := connectWorldProbe(t, app, "second", "second")
	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{X: 100}, at: time.Now()})
	for name, updates := range map[string]<-chan MovementUpdate{"first": first.updates, "second": second.updates} {
		for {
			select {
			case update := <-updates:
				if update.ShipID != first.entered.state.World.PlayerShipID {
					continue
				}
				if update.ShipID != first.entered.state.World.PlayerShipID || update.State.Destination.X != 100 {
					t.Fatalf("%s update = %+v", name, update)
				}
			case <-ctx.Done():
				t.Fatalf("%s did not receive broadcast", name)
			}
			break
		}
	}
	time.Sleep(10 * time.Millisecond)
	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{Y: 100}, at: time.Now()})
	update := <-first.updates
	if update.State.Position.X <= 0 {
		t.Fatalf("replacement did not analytically advance: %+v", update.State)
	}
}

func TestArrivalBroadcastUsesUnifiedIdleMovementState(t *testing.T) {
	app := startedTestApplication(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	live := connectWorldProbe(t, app, "arrival", "arrival")
	app.engine.Send(app.world, moveTo{sessionID: live.entered.state.Identity.SessionID, destination: movement.Point{X: .1}, at: time.Now()})
	for {
		select {
		case update := <-live.updates:
			if update.State.Speed == 0 {
				if update.State.Position != update.State.Destination {
					t.Fatalf("idle state = %+v", update.State)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("arrival was not broadcast")
		}
	}
}

func TestMoveToRejectsDestinationOutsideWireRange(t *testing.T) {
	if validDestination(movement.Point{X: maxDestinationCoordinate + 1}) {
		t.Fatal("out-of-range destination passed validation")
	}
}

func TestExactDistanceAndLeaveHysteresis(t *testing.T) {
	config := DefaultConfig().Interest
	config.FarRadius = 100
	config.LeaveHysteresis = .10
	for _, test := range []struct {
		name       string
		distance   float64
		interested bool
		want       bool
	}{
		{"entry boundary", 100, false, true},
		{"candidate outside circle", 100.01, false, false},
		{"retained in hysteresis", 110, true, true},
		{"leave beyond hysteresis", 110.01, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := relevantAtDistance(test.distance, test.interested, config); got != test.want {
				t.Fatalf("relevantAtDistance() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestNearAndFarTierCadencesAreIndependent(t *testing.T) {
	config := DefaultConfig().Interest
	config.NearUpdateEveryTicks = 2
	config.FarUpdateEveryTicks = 3
	if !updateDue(relevanceNear, 2, config) || updateDue(relevanceFar, 2, config) {
		t.Fatal("tick 2 did not select only the configured near tier")
	}
	if updateDue(relevanceNear, 3, config) || !updateDue(relevanceFar, 3, config) {
		t.Fatal("tick 3 did not select only the configured far tier")
	}
}

func TestInterestEnterUnchangedAndLeaveMembership(t *testing.T) {
	config := DefaultConfig()
	config.Interest.NearRadius = 1000
	config.Interest.FarRadius = 2000
	app := startedTestApplicationWithConfig(t, config)
	first := connectWorldProbe(t, app, "membership-first", "membership-first")
	second := connectWorldProbe(t, app, "membership-second", "membership-second")
	secondShip := second.entered.state.World.PlayerShipID

	select {
	case update := <-first.updates:
		if update.ShipID != secondShip {
			t.Fatalf("entered ship = %q", update.ShipID)
		}
	case <-time.After(time.Second):
		t.Fatal("interest entry did not send complete current state")
	}
	select {
	case update := <-first.updates:
		t.Fatalf("unchanged membership emitted update: %+v", update)
	case <-time.After(150 * time.Millisecond):
	}

	app.engine.Send(app.world, moveTo{sessionID: second.entered.state.Identity.SessionID, destination: movement.Point{X: 2100}, at: time.Now().Add(-time.Minute)})
	select {
	case left := <-first.leaves:
		t.Fatalf("ship left inside hysteresis: %+v", left)
	case <-time.After(150 * time.Millisecond):
	}
	app.engine.Send(app.world, moveTo{sessionID: second.entered.state.Identity.SessionID, destination: movement.Point{X: 2201}, at: time.Now().Add(-time.Minute)})
	select {
	case left := <-first.leaves:
		if left.EntityID != secondShip {
			t.Fatalf("left entity = %q", left.EntityID)
		}
	case <-time.After(time.Second):
		t.Fatal("interest leave was not emitted beyond hysteresis")
	}
}

func TestReconnectTransfersAuthorityAndSendsCurrentState(t *testing.T) {
	app := startedTestApplication(t)
	old := connectWorldProbe(t, app, "reconnect-old", "same-account")
	shipID := old.entered.state.World.PlayerShipID
	app.engine.Send(app.world, moveTo{sessionID: old.entered.state.Identity.SessionID, destination: movement.Point{X: 500}, at: time.Now()})
	reconnected := connectWorldProbe(t, app, "reconnect-new", "same-account")

	select {
	case <-old.replaced:
	case <-time.After(time.Second):
		t.Fatal("old session was not replaced")
	}
	var matches []MovementUpdate
	for _, update := range reconnected.entered.movement {
		if update.ShipID == shipID {
			matches = append(matches, update)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("reconnect ship snapshots = %d, want 1", len(matches))
	}
	if matches[0].State.Destination.X != 500 || matches[0].State.Speed != old.entered.state.Content.Ships[0].Speed {
		t.Fatalf("reconnect state = %+v", matches[0].State)
	}
}

func TestManyColocatedPlayersHaveNoVisibilityCap(t *testing.T) {
	app := startedTestApplication(t)
	sink := app.engine.Spawn(func() actor.Receiver { return &discardWorldMessages{} }, "probe", actor.WithID("many-sink"))
	t.Cleanup(func() { app.engine.Stop(sink) })
	const existing = 300
	for i := 0; i < existing; i++ {
		app.engine.Send(app.world, enterUniverse{localIdentity: fmt.Sprintf("colocated-%d", i), session: sink})
	}
	observer := connectWorldProbe(t, app, "many-observer", "many-observer")
	if got := len(observer.entered.movement); got != existing+1 {
		t.Fatalf("colocated relevant snapshots = %d, want %d", got, existing+1)
	}
}

type discardWorldMessages struct{}

func (*discardWorldMessages) Receive(*actor.Context) {}

func startedTestApplicationWithConfig(t *testing.T, config Config) *Application {
	t.Helper()
	app := NewWithConfig(config)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-app.Ready():
	case <-time.After(time.Second):
		t.Fatal("world did not start")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return app
}

type probeConnection struct {
	entered  universeEntered
	updates  <-chan MovementUpdate
	leaves   <-chan EntityLeft
	replaced <-chan struct{}
}

type worldProbe struct {
	entered  chan<- universeEntered
	updates  chan<- MovementUpdate
	leaves   chan<- EntityLeft
	replaced chan<- struct{}
}

func (p *worldProbe) Receive(ctx *actor.Context) {
	switch message := ctx.Message().(type) {
	case universeEntered:
		p.entered <- message
	case MovementUpdate:
		p.updates <- message
	case EntityLeft:
		p.leaves <- message
	case sessionReplaced:
		p.replaced <- struct{}{}
	}
}

func connectWorldProbe(t *testing.T, app *Application, id, identity string) probeConnection {
	t.Helper()
	entered := make(chan universeEntered, 1)
	updates := make(chan MovementUpdate, 8)
	leaves := make(chan EntityLeft, 8)
	replaced := make(chan struct{}, 1)
	pid := app.engine.Spawn(func() actor.Receiver {
		return &worldProbe{entered: entered, updates: updates, leaves: leaves, replaced: replaced}
	}, "probe", actor.WithID(id))
	t.Cleanup(func() { app.engine.Stop(pid) })
	app.engine.Send(app.world, enterUniverse{localIdentity: identity, session: pid})
	select {
	case state := <-entered:
		return probeConnection{entered: state, updates: updates, leaves: leaves, replaced: replaced}
	case <-time.After(time.Second):
		t.Fatal("probe did not enter universe")
		return probeConnection{}
	}
}

func TestApplicationCannotStartTwice(t *testing.T) {
	app := New()
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			t.Errorf("cleanup Close() error = %v", err)
		}
	})

	if err := app.Start(); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("second Start() error = %v, want %v", err, ErrAlreadyStarted)
	}
}

func TestApplicationCloseTimeoutRetainsSingleShutdownUntilActorStops(t *testing.T) {
	app := New()
	entered := make(chan struct{})
	release := make(chan struct{})
	app.producer = func() actor.Receiver {
		return &blockingActor{
			ready:   app.ready,
			stopped: app.stopped,
			entered: entered,
			release: release,
		}
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}

	app.mu.Lock()
	engine := app.engine
	world := app.world
	app.mu.Unlock()
	engine.Send(world, block{})
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("blocking actor did not start processing")
	}

	timeoutCtx, cancelTimeout := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancelTimeout()
	if err := app.Close(timeoutCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed Close() error = %v, want %v", err, context.DeadlineExceeded)
	}
	app.mu.Lock()
	shutdown := app.shutdown
	if app.engine == nil || app.world == nil {
		app.mu.Unlock()
		t.Fatal("live actor references were cleared before shutdown completed")
	}
	app.mu.Unlock()

	close(release)
	select {
	case <-app.closed:
	case <-time.After(time.Second):
		t.Fatal("application did not release references after the actor stopped")
	}
	retryCtx, cancelRetry := context.WithTimeout(context.Background(), time.Second)
	defer cancelRetry()
	if err := app.Close(retryCtx); err != nil {
		t.Fatalf("retry Close() error = %v", err)
	}
	app.mu.Lock()
	defer app.mu.Unlock()
	if app.shutdown != shutdown {
		t.Fatal("Close started more than one shutdown operation")
	}
	if app.engine != nil || app.world != nil {
		t.Fatal("actor references remained after shutdown completed")
	}
	if pid := engine.Registry.GetPID("world", "root"); pid != nil {
		t.Fatalf("WorldActor remained registered after shutdown: %v", pid)
	}
}

func TestConfigValidation(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatalf("default config is invalid: %v", err)
	}
	if err := (Config{}).Validate(); err == nil {
		t.Fatal("zero shutdown timeout unexpectedly passed validation")
	}
	config := DefaultConfig()
	config.CompatibilityVersion = 0
	if err := config.Validate(); err == nil {
		t.Fatal("zero compatibility version unexpectedly passed validation")
	}
}

type block struct{}

type blockingActor struct {
	ready   chan<- struct{}
	stopped chan<- struct{}
	entered chan<- struct{}
	release <-chan struct{}
}

func (a *blockingActor) Receive(ctx *actor.Context) {
	switch ctx.Message().(type) {
	case actor.Started:
		close(a.ready)
	case block:
		close(a.entered)
		<-a.release
	case actor.Stopped:
		close(a.stopped)
	}
}
