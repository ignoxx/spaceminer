package server

import (
	"context"
	"log/slog"
)

func Run(ctx context.Context, config Config, logger *slog.Logger) error {
	if err := config.Validate(); err != nil {
		return err
	}
	app := New()
	if err := app.Start(); err != nil {
		return err
	}

	select {
	case <-app.Ready():
		logger.Info("server foundation ready", "actor_system", "hollywood", "world_actor", "world/root")
	case <-ctx.Done():
		logger.Info("server foundation stopping before WorldActor became ready")
	}

	if ctx.Err() == nil {
		<-ctx.Done()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), config.ShutdownTimeout)
	defer cancel()
	if err := app.Close(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server foundation stopped cleanly")
	return nil
}
