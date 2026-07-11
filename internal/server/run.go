package server

import (
	"context"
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
	server := &http.Server{Addr: config.ListenAddress, Handler: sessionHandler{app: app, logger: logger, compatibilityVersion: config.CompatibilityVersion}}
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- server.ListenAndServe() }()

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
	serverShutdownErr := server.Shutdown(serverShutdownCtx)
	cancelServer()
	actorShutdownCtx, cancelActor := context.WithTimeout(context.Background(), config.ShutdownTimeout)
	actorShutdownErr := app.Close(actorShutdownCtx)
	cancelActor()
	if err := errors.Join(runErr, serverShutdownErr, actorShutdownErr); err != nil {
		return err
	}
	logger.Info("server foundation stopped cleanly")
	return nil
}
