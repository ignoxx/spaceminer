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
	if err := config.Validate(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	sourceRoot, assetRoot := config.ContentDirectory, config.ContentAssetDirectory
	snapshot, err := gamecontent.Load(sourceRoot, assetRoot)
	if err != nil {
		return fmt.Errorf("load startup content: %w", err)
	}
	if snapshot.CompatibilityVersion() != config.CompatibilityVersion {
		return fmt.Errorf("load startup content: compatibility version %d does not match server version %d", snapshot.CompatibilityVersion(), config.CompatibilityVersion)
	}
	for _, warning := range snapshot.Warnings() {
		logger.Warn("content validation warning", "warning", warning)
	}
	repository, err := persistence.OpenSQLite(ctx, config.DatabasePath)
	if err != nil {
		return fmt.Errorf("prepare progression persistence before player ingress: %w", err)
	}
	defer repository.Close()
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
	gameServer := &http.Server{Addr: config.ListenAddress, Handler: NewHTTPHandler(app, logger, config.CompatibilityVersion)}
	metricsServer := &http.Server{Addr: config.MetricsListenAddress, Handler: NewMetricsHTTPHandler(app, logger)}
	serveErrors := make(chan error, 2)
	go func() { serveErrors <- gameServer.ListenAndServe() }()
	go func() { serveErrors <- metricsServer.ListenAndServe() }()

	select {
	case <-app.Ready():
		logger.Info("server foundation ready", "actor_system", "hollywood", "world_actor", "world/root")
	case <-ctx.Done():
		logger.Info("server foundation stopping before WorldActor became ready")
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
	metricsServerShutdownErr := metricsServer.Shutdown(serverShutdownCtx)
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
