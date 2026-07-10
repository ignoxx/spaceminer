package server

import (
	"context"
	"errors"
	"testing"
	"time"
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

func TestConfigValidation(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatalf("default config is invalid: %v", err)
	}
	if err := (Config{}).Validate(); err == nil {
		t.Fatal("zero shutdown timeout unexpectedly passed validation")
	}
}
