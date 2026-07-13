package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/persistence"
)

func Run(ctx context.Context, config Config, logger *slog.Logger) error {
	snapshot, repository, err := prepare(ctx, config, logger)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	defer repository.Close()
	return runPrepared(ctx, config, logger, snapshot, repository)
}

// Preflight executes every fail-closed startup check through content loading,
// compatibility validation, migrations, and SQLite integrity without opening
// player ingress.
func Preflight(ctx context.Context, config Config, logger *slog.Logger) error {
	_, repository, err := prepare(ctx, config, logger)
	if err != nil {
		return err
	}
	return repository.Close()
}

func prepare(ctx context.Context, config Config, logger *slog.Logger) (*gamecontent.Snapshot, *persistence.SQLiteRepository, error) {
	if err := config.Validate(); err != nil {
		return nil, nil, err
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	sourceRoot, assetRoot := config.ContentDirectory, config.ContentAssetDirectory
	snapshot, err := gamecontent.Load(sourceRoot, assetRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("load startup content: %w", err)
	}
	if snapshot.CompatibilityVersion() != config.CompatibilityVersion {
		return nil, nil, fmt.Errorf("load startup content: compatibility version %d does not match server version %d", snapshot.CompatibilityVersion(), config.CompatibilityVersion)
	}
	for _, warning := range snapshot.Warnings() {
		logger.Warn("content validation warning", "warning", warning)
	}
	repository, err := persistence.OpenSQLite(ctx, config.DatabasePath)
	if err != nil {
		return nil, nil, fmt.Errorf("prepare progression persistence before player ingress: %w", err)
	}
	return snapshot, repository, nil
}

func runPrepared(ctx context.Context, config Config, logger *slog.Logger, snapshot *gamecontent.Snapshot, repository *persistence.SQLiteRepository) error {
	sourceRoot, assetRoot := config.ContentDirectory, config.ContentAssetDirectory
	app, err := NewWithRepository(config, snapshot, repository, logger)
	if err != nil {
		return fmt.Errorf("configure content activation: %w", err)
	}
	watchCtx, cancelWatch := context.WithCancel(ctx)
	defer cancelWatch()
	var contentEvents <-chan gamecontent.WatchEvent
	if config.ContentReload {
		events, watchErr := gamecontent.Watch(watchCtx, sourceRoot, assetRoot, config.ContentDebounce)
		if watchErr != nil {
			return fmt.Errorf("start content reload: %w", watchErr)
		}
		contentEvents = events
	}
	if err := app.Start(); err != nil {
		return err
	}
	if contentEvents != nil {
		go func() {
			for event := range contentEvents {
				if event.Err != nil {
					logger.Error("content reload rejected; previous snapshot remains active", "err", event.Err)
					continue
				}
				for _, warning := range event.Snapshot.Warnings() {
					logger.Warn("content validation warning", "warning", warning)
				}
				if proposeErr := app.ProposeContent(event.Snapshot); proposeErr != nil {
					logger.Error("content reload rejected; previous snapshot remains active", "err", proposeErr)
				}
			}
		}()
	}
	if config.ContentUpdates != nil {
		go func() {
			for range config.ContentUpdates {
				candidate, loadErr := gamecontent.Load(sourceRoot, assetRoot)
				if loadErr != nil {
					logger.Error("production content update rejected; previous snapshot remains active", "err", loadErr)
					continue
				}
				if proposeErr := app.ProposeContent(candidate); proposeErr != nil {
					logger.Error("production content update rejected; previous snapshot remains active", "err", proposeErr)
					continue
				}
				logger.Info("validated production content update queued for the next world-tick boundary", "version", candidate.Version(), "public_version", candidate.PublicVersion())
			}
		}()
	}
	if err := waitForApplicationReady(ctx, app.Ready()); err != nil {
		logger.Info("server foundation stopping before WorldActor became ready")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), config.ShutdownTimeout)
		defer cancel()
		if closeErr := app.Close(shutdownCtx); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return nil
	}
	logger.Info("server foundation ready", "actor_system", "hollywood", "world_actor", "world/root")
	gameServer := &http.Server{Addr: config.ListenAddress, Handler: NewHTTPHandler(app, logger, config.CompatibilityVersion)}
	var metricsServer *http.Server
	serveErrors := make(chan error, 2)
	go func() { serveErrors <- gameServer.ListenAndServe() }()
	if config.MetricsListenAddress != "" {
		metricsServer = &http.Server{Addr: config.MetricsListenAddress, Handler: NewMetricsHTTPHandler(app, logger)}
		go func() { serveErrors <- metricsServer.ListenAndServe() }()
	}

	var runErr error
	if ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case err := <-serveErrors:
			if !errors.Is(err, http.ErrServerClosed) {
				runErr = err
			}
		}
	}

	serverShutdownCtx, cancelServer := context.WithTimeout(context.Background(), config.ShutdownTimeout)
	gameServerShutdownErr := gameServer.Shutdown(serverShutdownCtx)
	var metricsServerShutdownErr error
	if metricsServer != nil {
		metricsServerShutdownErr = metricsServer.Shutdown(serverShutdownCtx)
	}
	cancelServer()
	actorShutdownCtx, cancelActor := context.WithTimeout(context.Background(), config.ShutdownTimeout)
	actorShutdownErr := app.Close(actorShutdownCtx)
	cancelActor()
	if err := errors.Join(runErr, gameServerShutdownErr, metricsServerShutdownErr, actorShutdownErr); err != nil {
		return err
	}
	logger.Info("server foundation stopped cleanly")
	return nil
}

func waitForApplicationReady(ctx context.Context, ready <-chan struct{}) error {
	select {
	case <-ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// NewHTTPHandler exposes the canonical game connection.
func NewHTTPHandler(app *Application, logger *slog.Logger, compatibilityVersion uint64) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", sessionHandler{app: app, logger: logger, compatibilityVersion: compatibilityVersion})
	return mux
}

// NewMetricsHTTPHandler exposes read-only load telemetry on the separately
// configured metrics listener, which defaults to loopback-only.
func NewMetricsHTTPHandler(app *Application, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/load-metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(app.Metrics()); err != nil {
			logger.Debug("write load metrics", "err", err)
		}
	})
	return mux
}
