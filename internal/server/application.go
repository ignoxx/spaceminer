// Package server owns the bootable Hollywood actor system.
package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/mlange-42/ark/ecs"
)

var ErrAlreadyStarted = errors.New("server application already started")

type Config struct {
	ShutdownTimeout time.Duration
}

func DefaultConfig() Config {
	return Config{ShutdownTimeout: 5 * time.Second}
}

func (c Config) Validate() error {
	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("shutdown timeout must be positive")
	}
	return nil
}

// Application owns the local Hollywood engine and its root WorldActor.
type Application struct {
	mu      sync.Mutex
	started bool
	engine  *actor.Engine
	world   *actor.PID
	ready   chan struct{}
	stopped chan struct{}
}

func New() *Application {
	return &Application{
		ready:   make(chan struct{}),
		stopped: make(chan struct{}),
	}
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
	a.world = engine.Spawn(newWorldActor(a.ready, a.stopped), "world", actor.WithID("root"))
	a.started = true
	return nil
}

func (a *Application) Ready() <-chan struct{} { return a.ready }

func (a *Application) Stopped() <-chan struct{} { return a.stopped }

// Close gracefully drains and stops the root actor and all of its future children.
func (a *Application) Close(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.engine == nil || a.world == nil {
		return nil
	}

	shutdown := a.engine.PoisonCtx(ctx, a.world)
	select {
	case <-shutdown.Done():
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("stop WorldActor: %w", err)
		}
		a.world = nil
		a.engine = nil
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop WorldActor: %w", ctx.Err())
	}
}

type worldActor struct {
	world   *ecs.World
	ready   chan<- struct{}
	stopped chan<- struct{}
}

func newWorldActor(ready, stopped chan<- struct{}) actor.Producer {
	return func() actor.Receiver {
		return &worldActor{ready: ready, stopped: stopped}
	}
}

func (w *worldActor) Receive(ctx *actor.Context) {
	switch ctx.Message().(type) {
	case actor.Started:
		// The Ark world is created and remains reachable only inside WorldActor.
		w.world = ecs.NewWorld()
		close(w.ready)
	case actor.Stopped:
		w.world = nil
		close(w.stopped)
	}
}
