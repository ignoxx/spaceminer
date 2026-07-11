package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/ignoxx/spaceminer/internal/assets"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/presentation/ebitenapp"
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

	scene := presentation.NewPlaceholderScene(presentation.ClientMode)
	reportMissingAssets(*assetRoot, scene)
	slog.Info("client foundation selected server", "address", *serverAddress)
	if err := ebitenapp.Run(scene, foundation.ClientWindow()); err != nil {
		slog.Error("client stopped with an error", "err", err)
		os.Exit(1)
	}
}

func reportMissingAssets(root string, scene presentation.Scene) {
	for _, path := range assets.Validate(root, scene.RequiredAssets()).Missing {
		slog.Warn(ebitenapp.MissingAssetMessage(path))
	}
}
