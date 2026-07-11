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
	app := New()
	if err := app.Start(); err != nil {
		return err
	}
	server := &http.Server{Addr: config.ListenAddress, Handler: sessionHandler{app: app, logger: logger}}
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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), config.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := app.Close(shutdownCtx); err != nil {
		return err
	}
	if runErr != nil {
		return runErr
	}
	logger.Info("server foundation stopped cleanly")
	return nil
}
