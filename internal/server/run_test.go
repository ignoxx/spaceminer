package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/protocol"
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

func TestLoadMetricsAreSeparatedFromGameHandler(t *testing.T) {
	app := startedTestApplication(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	gameResponse := httptest.NewRecorder()
	NewHTTPHandler(app, logger, protocol.CurrentCompatibilityVersion).ServeHTTP(gameResponse, httptest.NewRequest(http.MethodGet, "/debug/load-metrics", nil))
	if gameResponse.Code != http.StatusNotFound {
		t.Fatalf("game handler metrics status = %d, want 404", gameResponse.Code)
	}

	metricsResponse := httptest.NewRecorder()
	NewMetricsHTTPHandler(app, logger).ServeHTTP(metricsResponse, httptest.NewRequest(http.MethodGet, "/debug/load-metrics", nil))
	if metricsResponse.Code != http.StatusOK {
		t.Fatalf("metrics handler status = %d, want 200", metricsResponse.Code)
	}
	var snapshot MetricsSnapshot
	if err := json.NewDecoder(metricsResponse.Body).Decode(&snapshot); err != nil {
		t.Fatalf("decode metrics: %v", err)
	}
}
