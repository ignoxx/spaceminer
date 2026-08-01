package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/ignoxx/spaceminer/internal/assets"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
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
	contentRoot := flag.String("content", "content/src", "authored content directory")
	flag.Parse()

	snapshot, err := gamecontent.Load(*contentRoot, *assetRoot)
	if err != nil {
		slog.Error("could not load authored showcase content", "err", err)
		os.Exit(1)
	}
	public := snapshot.SessionContent()
	scene := presentation.NewContentScene(presentation.ShowcaseMode, public)
	for _, warning := range snapshot.Warnings() {
		slog.Warn("content validation warning", "warning", warning)
	}
	references := append(scene.RequiredAssets(), presentation.ContentAssetReferences(public)...)
	references = append(references, ebitenapp.UIFontAssetPath, ebitenapp.SpaceBackgroundShaderPath, ebitenapp.WorldVignetteShaderPath)
	references = append(references, ebitenapp.AsteroidAssetReferences()...)
	references = append(references, ebitenapp.ShipAssetReferences(public.Ships)...)
	for _, path := range assets.Validate(*assetRoot, references).Missing {
		slog.Warn(ebitenapp.MissingAssetMessage(path))
	}
	slog.Info("starting serverless showcase", "networking", false, "authentication", false)
	if err := ebitenapp.Run(scene, public, foundation.ShowcaseWindow(), *assetRoot); err != nil {
		slog.Error("showcase stopped with an error", "err", err)
		os.Exit(1)
	}
}
