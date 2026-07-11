package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/ignoxx/spaceminer/internal/assets"
	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/presentation/ebitenapp"
	"github.com/ignoxx/spaceminer/internal/session"
)

func main() {
	defaultAssetRoot, err := foundation.ExecutableAssetRoot()
	if err != nil {
		slog.Error("could not resolve client assets", "err", err)
		os.Exit(1)
	}
	serverAddress := flag.String("server", foundation.DefaultServerAddress, "selected game server WebSocket address")
	assetRoot := flag.String("assets", defaultAssetRoot, "loose client asset directory")
	flag.Parse()

	if err := (foundation.Endpoint{ServerAddress: *serverAddress}).Validate(); err != nil {
		slog.Error("invalid client configuration", "err", err)
		os.Exit(1)
	}
	connectCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	connected, err := gameclient.Connect(connectCtx, *serverAddress, session.DefaultLocalIdentity)
	cancel()
	if err != nil {
		slog.Error("could not enter universe", "err", err)
		os.Exit(1)
	}
	defer connected.Close()
	state := connected.Initial

	scene := presentation.NewPlaceholderScene(presentation.ClientMode)
	reportMissingAssets(*assetRoot, scene)
	slog.Info("client entered universe", "address", *serverAddress, "account_id", state.Identity.AccountID, "content_version", state.Content.Version, "universe_id", state.World.UniverseID)
	if err := ebitenapp.RunConnected(scene, foundation.ClientWindow(), connected); err != nil {
		slog.Error("client stopped with an error", "err", err)
		os.Exit(1)
	}
}

func reportMissingAssets(root string, scene presentation.Scene) {
	for _, path := range assets.Validate(root, scene.RequiredAssets()).Missing {
		slog.Warn(ebitenapp.MissingAssetMessage(path))
	}
}
