package server

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestRunHonorsCancellationDuringStartup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	go func() {
		done <- Run(ctx, DefaultConfig(), logger)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not honor startup cancellation")
	}
}
