package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/presentation/ebitenapp"
)

func main() {
	defaultAssetRoot, err := foundation.ExecutableAssetRoot()
	if err != nil {
		slog.Error("resolve assets", "err", err)
		os.Exit(1)
	}
	serverAddress := flag.String("server", foundation.DefaultServerAddress, "game server WebSocket address already carrying the bot load")
	assetRoot := flag.String("assets", defaultAssetRoot, "loose client asset directory")
	identity := flag.String("identity", "performance-observer", "dedicated benchmark account identity")
	warmup := flag.Int("warmup-frames", 120, "frames excluded from measurements")
	frames := flag.Int("frames", 600, "measured frames")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	connected, err := gameclient.Connect(ctx, *serverAddress, *identity)
	cancel()
	if err != nil {
		slog.Error("connect benchmark client", "err", err)
		os.Exit(1)
	}
	defer connected.Close()
	result, err := ebitenapp.RunConnectedBenchmark(presentation.NewConnectedScene(), connected, *assetRoot, ebitenapp.BenchmarkConfig{WarmupFrames: *warmup, SampleFrames: *frames}, os.Stdout)
	if err != nil {
		slog.Error("run benchmark", "err", err)
		os.Exit(1)
	}
	if !result.Passed {
		os.Exit(1)
	}
}
