package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/protocol"
)

func TestRunHonorsCancellationDuringStartup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	config := DefaultConfig()
	config.ContentDirectory = resolveDevelopmentPath(config.ContentDirectory)
	config.ContentAssetDirectory = resolveDevelopmentPath(config.ContentAssetDirectory)

	go func() {
		done <- Run(ctx, config, logger)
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

func TestPlayerIngressCannotStartBeforeApplicationReadiness(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- waitForApplicationReady(ctx, ready) }()
	select {
	case err := <-done:
		t.Fatalf("readiness wait returned before the world was ready: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	close(ready)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("readiness wait did not release")
	}
	cancel()
}

func TestPlayerIngressReadinessWaitHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitForApplicationReady(ctx, make(chan struct{})); !errors.Is(err, context.Canceled) {
		t.Fatalf("readiness cancellation error = %v", err)
	}
}

func TestRunRejectsInvalidStartupContentWithActionableError(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "public"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "public/content.toml"), []byte("compatibility_version = 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.ContentDirectory = root
	config.ContentAssetDirectory = t.TempDir()
	config.ContentReload = false
	err := Run(context.Background(), config, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil || !strings.Contains(err.Error(), "load startup content") || !strings.Contains(err.Error(), "compatibility_version must be positive") {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunPreventsPlayerIngressWhenMigrationStartupFails(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "corrupt.db")
	if err := os.WriteFile(databasePath, []byte("not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.ContentDirectory = resolveDevelopmentPath(config.ContentDirectory)
	config.ContentAssetDirectory = resolveDevelopmentPath(config.ContentAssetDirectory)
	config.ContentReload = false
	config.DatabasePath = databasePath
	err := Run(context.Background(), config, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil || !strings.Contains(err.Error(), "before player ingress") {
		t.Fatalf("Run() migration error = %v", err)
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
