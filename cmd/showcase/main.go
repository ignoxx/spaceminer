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
		slog.Error("could not resolve showcase assets", "err", err)
		os.Exit(1)
	}
	assetRoot := flag.String("assets", defaultAssetRoot, "loose client asset directory")
	flag.Parse()

	scene := presentation.NewPlaceholderScene(presentation.ShowcaseMode)
	references := append(scene.RequiredAssets(), ebitenapp.UIFontAssetPath, ebitenapp.SpaceBackgroundShaderPath, ebitenapp.WorldVignetteShaderPath)
	references = append(references, ebitenapp.AsteroidAssetReferences()...)
	for _, path := range assets.Validate(*assetRoot, references).Missing {
		slog.Warn(ebitenapp.MissingAssetMessage(path))
	}
	slog.Info("starting serverless showcase", "networking", false, "authentication", false)
	if err := ebitenapp.Run(scene, foundation.ShowcaseWindow(), *assetRoot); err != nil {
		slog.Error("showcase stopped with an error", "err", err)
		os.Exit(1)
	}
}
