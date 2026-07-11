package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

func Run(ctx context.Context, config Config, logger *slog.Logger) error {
	if err := config.Validate(); err != nil {
		return err
	}
	app := NewWithConfig(config)
	if err := app.Start(); err != nil {
		return err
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
