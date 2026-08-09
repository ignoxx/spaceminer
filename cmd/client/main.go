package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/ignoxx/spaceminer/internal/assets"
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
	windowTitle := flag.String("window-title", foundation.ClientWindow().Title, "client window title")
	windowWidth := flag.Int("window-width", foundation.DefaultWindowWidth, "client window width")
	windowHeight := flag.Int("window-height", foundation.DefaultWindowHeight, "client window height")
	windowX := flag.Int("window-x", -1, "client window horizontal position; requires -window-y")
	windowY := flag.Int("window-y", -1, "client window vertical position; requires -window-x")
	developmentPIDFile := flag.String("development-pid-file", "", "development tooling path that receives the client process ID")
	flag.Parse()

	if err := (foundation.Endpoint{ServerAddress: *serverAddress}).Validate(); err != nil {
		slog.Error("invalid client configuration", "err", err)
		os.Exit(1)
	}
	window := foundation.Window{
		Title:      foundation.DebugClientWindowTitle(*windowTitle),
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
	cleanupPIDFile, err := writeDevelopmentPIDFile(*developmentPIDFile)
	if err != nil {
		slog.Error("could not publish development client process ID", "err", err)
		os.Exit(1)
	}
	defer cleanupPIDFile()
	connectCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	connected, closeAuth, err := connectConfiguredClient(connectCtx, *serverAddress)
	cancel()
	if err != nil {
		slog.Error("could not enter universe", "err", err)
		os.Exit(1)
	}
	defer closeAuth()
	defer connected.Close()
	state := connected.Initial

	scene := presentation.NewConnectedScene()
	reportMissingAssets(*assetRoot, state.Content)
	slog.Info("client entered universe", "address", *serverAddress, "account_id", state.Identity.AccountID, "content_version", state.Content.Version, "universe_id", state.World.UniverseID)
	if err := ebitenapp.RunConnected(scene, window, connected, *assetRoot); err != nil {
		slog.Error("client stopped with an error", "err", err)
		os.Exit(1)
	}
}

func writeDevelopmentPIDFile(path string) (func(), error) {
	if path == "" {
		return func() {}, nil
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(path) }, nil
}

func reportMissingAssets(root string, content session.PublicContent) {
	references := append(presentation.ContentAssetReferences(content), ebitenapp.UIFontAssetPath, ebitenapp.SpaceBackgroundShaderPath, ebitenapp.SpaceForegroundShaderPath, ebitenapp.WorldVignetteShaderPath)
	references = append(references, ebitenapp.AsteroidAssetReferences()...)
	references = append(references, ebitenapp.ShipAssetReferences(content.Ships)...)
	for _, cue := range assets.Cues() {
		if path, ok := assets.CuePath(cue); ok {
			references = append(references, path)
		}
	}
	for _, ambient := range assets.Ambients() {
		if path, ok := assets.AmbientPath(ambient); ok {
			references = append(references, path)
		}
	}
	for _, path := range assets.Validate(root, references).Missing {
		slog.Warn(ebitenapp.MissingAssetMessage(path))
	}
}
