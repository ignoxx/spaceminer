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
	localIdentity := flag.String("identity", session.DefaultLocalIdentity, "local development player identity")
	windowWidth := flag.Int("window-width", foundation.DefaultWindowWidth, "client window width")
	windowHeight := flag.Int("window-height", foundation.DefaultWindowHeight, "client window height")
	windowX := flag.Int("window-x", -1, "client window horizontal position; requires -window-y")
	windowY := flag.Int("window-y", -1, "client window vertical position; requires -window-x")
	flag.Parse()

	if err := (foundation.Endpoint{ServerAddress: *serverAddress}).Validate(); err != nil {
		slog.Error("invalid client configuration", "err", err)
		os.Exit(1)
	}
	window := foundation.Window{
		Title:      "debug",
		Width:      *windowWidth,
		Height:     *windowHeight,
		X:          *windowX,
		Y:          *windowY,
		Positioned: *windowX >= 0 && *windowY >= 0,
	}
	if (*windowX >= 0) != (*windowY >= 0) {
		slog.Error("invalid client configuration", "err", "window-x and window-y must be supplied together")
		os.Exit(1)
	}
	if err := window.Validate(); err != nil {
		slog.Error("invalid client configuration", "err", err)
		os.Exit(1)
	}
	connectCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	connected, err := gameclient.Connect(connectCtx, *serverAddress, *localIdentity)
	cancel()
	if err != nil {
		slog.Error("could not enter universe", "err", err)
		os.Exit(1)
	}
	defer connected.Close()
	state := connected.Initial

	scene := presentation.NewContentScene(presentation.ClientMode, state.Content)
	reportMissingAssets(*assetRoot, state.Content)
	slog.Info("client entered universe", "address", *serverAddress, "account_id", state.Identity.AccountID, "content_version", state.Content.Version, "universe_id", state.World.UniverseID)
	if err := ebitenapp.RunConnected(scene, window, connected); err != nil {
		slog.Error("client stopped with an error", "err", err)
		os.Exit(1)
	}
}

func reportMissingAssets(root string, content session.PublicContent) {
	for _, path := range assets.Validate(root, presentation.ContentAssetReferences(content)).Missing {
		slog.Warn(ebitenapp.MissingAssetMessage(path))
	}
}
