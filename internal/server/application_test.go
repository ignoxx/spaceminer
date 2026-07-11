package server

import (
	"context"
	"errors"
	"testing"
	"time"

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

	if err := app.Close(ctx); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestMoveToAdvancesAnalyticallyAndBroadcastsToBothSessions(t *testing.T) {
	app := startedTestApplication(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	first, err := app.OpenSession(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	defer app.Leave(first.sessionID)
	second, err := app.OpenSession(ctx, "second")
	if err != nil {
		t.Fatal(err)
	}
	defer app.Leave(second.sessionID)
	drain := func(ch <-chan MovementUpdate) {
		for {
			select {
			case <-ch:
			default:
				return
			}
		}
	}
	drain(first.Updates)
	drain(second.Updates)
	if err := app.MoveTo(ctx, first.sessionID, movement.Point{X: 100}); err != nil {
		t.Fatal(err)
	}
	for name, updates := range map[string]<-chan MovementUpdate{"first": first.Updates, "second": second.Updates} {
		select {
		case update := <-updates:
			if update.ShipID != first.Initial.World.PlayerShipID || update.State.Destination.X != 100 {
				t.Fatalf("%s update = %+v", name, update)
			}
		case <-ctx.Done():
			t.Fatalf("%s did not receive broadcast", name)
		}
	}
	time.Sleep(10 * time.Millisecond)
	if err := app.MoveTo(ctx, first.sessionID, movement.Point{Y: 100}); err != nil {
		t.Fatal(err)
	}
	update := <-first.Updates
	if update.State.Position.X <= 0 {
		t.Fatalf("replacement did not analytically advance: %+v", update.State)
	}
}

func TestArrivalBroadcastUsesUnifiedIdleMovementState(t *testing.T) {
	app := startedTestApplication(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	live, err := app.OpenSession(ctx, "arrival")
	if err != nil {
		t.Fatal(err)
	}
	defer app.Leave(live.sessionID)
	<-live.Updates
	if err := app.MoveTo(ctx, live.sessionID, movement.Point{X: .1}); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case update := <-live.Updates:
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
	app := startedTestApplication(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	live, err := app.OpenSession(ctx, "bounds")
	if err != nil {
		t.Fatal(err)
	}
	defer app.Leave(live.sessionID)
	if err := app.MoveTo(ctx, live.sessionID, movement.Point{X: maxDestinationCoordinate + 1}); err == nil {
		t.Fatal("out-of-range destination was accepted")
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
