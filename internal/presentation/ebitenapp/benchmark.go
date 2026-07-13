package ebitenapp

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"runtime"
	"sort"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type BenchmarkConfig struct {
	WarmupFrames int `json:"warmup_frames"`
	SampleFrames int `json:"sample_frames"`
}

func DefaultBenchmarkConfig() BenchmarkConfig {
	return BenchmarkConfig{WarmupFrames: 120, SampleFrames: 600}
}

type BenchmarkDistribution struct {
	Samples int     `json:"samples"`
	P50     float64 `json:"p50_millis"`
	P95     float64 `json:"p95_millis"`
	P99     float64 `json:"p99_millis"`
	Max     float64 `json:"max_millis"`
}

type ReferenceScene struct {
	Width                 int    `json:"width"`
	Height                int    `json:"height"`
	TargetFPS             int    `json:"target_fps"`
	RequiredNearbyPlayers int    `json:"required_nearby_players"`
	Source                string `json:"source"`
}

type BenchmarkResult struct {
	SchemaVersion    int                   `json:"schema_version"`
	MeasuredAt       time.Time             `json:"measured_at"`
	GoVersion        string                `json:"go_version"`
	GOOS             string                `json:"goos"`
	GOARCH           string                `json:"goarch"`
	Reference        ReferenceScene        `json:"reference_scene"`
	Update           BenchmarkDistribution `json:"update"`
	Draw             BenchmarkDistribution `json:"draw"`
	Frame            BenchmarkDistribution `json:"frame"`
	FramePacing      BenchmarkDistribution `json:"frame_pacing"`
	WorldDraw        BenchmarkDistribution `json:"world_draw"`
	EffectsDraw      BenchmarkDistribution `json:"effects_draw"`
	UIDraw           BenchmarkDistribution `json:"ui_draw"`
	TotalObjects     int                   `json:"total_objects"`
	DrawnObjects     int                   `json:"drawn_objects"`
	TotalPlayerShips int                   `json:"total_player_ships"`
	DrawnPlayerShips int                   `json:"drawn_player_ships"`
	HeapAllocBytes   uint64                `json:"heap_alloc_bytes"`
	TotalAllocBytes  uint64                `json:"total_alloc_bytes_delta"`
	GCCount          uint32                `json:"gc_count_delta"`
	Passed           bool                  `json:"passed"`
	Failures         []string              `json:"failures,omitempty"`
}

type benchmarkRunner struct {
	game                                                     *game
	config                                                   BenchmarkConfig
	frames                                                   int
	lastDraw                                                 time.Time
	updates, draws, framesMillis, pacing, world, effects, ui []float64
	totalObjects, drawnObjects                               int
	totalPlayerShips, drawnPlayerShips                       int
}

func (b *benchmarkRunner) Update() error {
	if b.frames >= b.config.WarmupFrames+b.config.SampleFrames {
		return ebiten.Termination
	}
	return b.game.Update()
}

func (b *benchmarkRunner) Draw(screen *ebiten.Image) {
	b.game.Draw(screen)
	finished := time.Now()
	if b.frames >= b.config.WarmupFrames {
		update, draw := millis(b.game.frame.Update), millis(b.game.frame.Draw)
		b.updates = append(b.updates, update)
		b.draws = append(b.draws, draw)
		b.framesMillis = append(b.framesMillis, update+draw)
		b.world = append(b.world, millis(b.game.render.World))
		b.effects = append(b.effects, millis(b.game.render.Effects))
		b.ui = append(b.ui, millis(b.game.render.UI))
		b.totalObjects = max(b.totalObjects, b.game.render.TotalObjects)
		b.drawnObjects = max(b.drawnObjects, b.game.render.DrawnObjects)
		b.totalPlayerShips = max(b.totalPlayerShips, b.game.render.TotalPlayerShips)
		b.drawnPlayerShips = max(b.drawnPlayerShips, b.game.render.DrawnPlayerShips)
		if !b.lastDraw.IsZero() {
			b.pacing = append(b.pacing, millis(finished.Sub(b.lastDraw)))
		}
	}
	b.lastDraw = finished
	b.frames++
}

func (b *benchmarkRunner) Layout(_, _ int) (int, int) {
	return foundation.ReferenceWidth, foundation.ReferenceHeight
}

// RunConnectedBenchmark measures the production connected renderer against
// authoritative session entities. It never populates showcase fixture state.
func RunConnectedBenchmark(scene presentation.Scene, connected *gameclient.GameSession, assetRoot string, config BenchmarkConfig, output io.Writer) (BenchmarkResult, error) {
	if connected == nil {
		return BenchmarkResult{}, fmt.Errorf("connected session is required")
	}
	if scene.IsShowcase() {
		return BenchmarkResult{}, fmt.Errorf("connected benchmark refuses showcase fixture state")
	}
	if config.WarmupFrames < 0 || config.SampleFrames <= 0 {
		return BenchmarkResult{}, fmt.Errorf("warmup must not be negative and sample frames must be positive")
	}
	g := benchmarkConnectedGame(scene, connected, assetRoot)
	runner := &benchmarkRunner{game: g, config: config}
	ebiten.SetWindowSize(foundation.ReferenceWidth, foundation.ReferenceHeight)
	ebiten.SetWindowTitle("Spaceminer · authoritative performance benchmark")
	ebiten.SetVsyncEnabled(false)
	ebiten.SetTPS(120)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := ebiten.RunGame(runner)
	if err != nil && err != ebiten.Termination {
		return BenchmarkResult{}, err
	}
	runtime.ReadMemStats(&after)
	result := BenchmarkResult{
		SchemaVersion: 1, MeasuredAt: time.Now(), GoVersion: runtime.Version(), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		Reference: ReferenceScene{Width: foundation.ReferenceWidth, Height: foundation.ReferenceHeight, TargetFPS: 120, RequiredNearbyPlayers: 100, Source: "authoritative WebSocket/Protobuf entities rendered by the production connected client"},
		Update:    benchmarkDistribution(runner.updates), Draw: benchmarkDistribution(runner.draws), Frame: benchmarkDistribution(runner.framesMillis), FramePacing: benchmarkDistribution(runner.pacing),
		WorldDraw: benchmarkDistribution(runner.world), EffectsDraw: benchmarkDistribution(runner.effects), UIDraw: benchmarkDistribution(runner.ui),
		TotalObjects: runner.totalObjects, DrawnObjects: runner.drawnObjects, TotalPlayerShips: runner.totalPlayerShips, DrawnPlayerShips: runner.drawnPlayerShips, HeapAllocBytes: after.HeapAlloc, TotalAllocBytes: after.TotalAlloc - before.TotalAlloc, GCCount: after.NumGC - before.NumGC,
	}
	if result.DrawnPlayerShips < result.Reference.RequiredNearbyPlayers {
		result.Failures = append(result.Failures, fmt.Sprintf("only %d authoritative player ships were drawn; need at least %d", result.DrawnPlayerShips, result.Reference.RequiredNearbyPlayers))
	}
	if result.Frame.P95 > 1000/float64(result.Reference.TargetFPS) {
		result.Failures = append(result.Failures, fmt.Sprintf("p95 client frame work %.2f ms exceeds 120 FPS budget %.2f ms", result.Frame.P95, 1000/float64(result.Reference.TargetFPS)))
	}
	result.Passed = len(result.Failures) == 0
	if output != nil {
		encoder := json.NewEncoder(output)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(result); err != nil {
			return result, err
		}
	}
	return result, nil
}

func benchmarkConnectedGame(scene presentation.Scene, connected *gameclient.GameSession, assetRoot string) *game {
	initialPosition := movement.Point{X: float64(connected.Initial.World.X), Y: float64(connected.Initial.World.Y)}
	flights := map[string]*gameclient.Flight{connected.Initial.World.PlayerShipID: {State: movement.State{Position: initialPosition, Destination: initialPosition, UpdatedAt: time.Now()}}}
	families, visuals := make(map[string]string), make(map[string]string)
	for _, family := range connected.Initial.Content.AsteroidFamilies {
		families[family.ID], visuals[family.ID] = family.Name, family.Visual
	}
	chat := make([]*spaceminerpb.ChatMessage, len(connected.Initial.RecentChat))
	for i, value := range connected.Initial.RecentChat {
		chat[i] = &spaceminerpb.ChatMessage{Id: value.ID, TimestampMillis: value.Timestamp.UnixMilli(), DisplayName: value.DisplayName, AccountId: value.AccountID, Text: value.Text}
	}
	settings := DefaultSettings()
	settings.VSync = false
	settings.Diagnostics = true
	return &game{
		scene: scene, session: connected, input: gameclient.NewDestinationInput(), flights: flights, asteroids: make(map[string]asteroidView),
		content: sessionContent{asteroidFamilies: families, asteroidVisuals: visuals, biomes: connected.Initial.Content.Biomes, ships: connected.Initial.Content.Ships, resources: connected.Initial.Content.Resources, achievements: connected.Initial.Content.Achievements, world: connected.Initial.Content.World},
		credits: connected.Initial.Progression.Credits, personalMap: connected.Initial.PersonalMap.Clone(), chat: chat, leaderboardCategory: "lifetime_score",
		settings: settings, width: foundation.ReferenceWidth, height: foundation.ReferenceHeight, assets: newConnectedAssetRuntime(assetRoot),
	}
}

func benchmarkDistribution(values []float64) BenchmarkDistribution {
	value := BenchmarkDistribution{Samples: len(values)}
	if len(values) == 0 {
		return value
	}
	values = append([]float64(nil), values...)
	sort.Float64s(values)
	p := func(percent float64) float64 {
		index := int(math.Ceil(float64(len(values))*percent)) - 1
		return values[max(0, index)]
	}
	value.P50, value.P95, value.P99, value.Max = p(.50), p(.95), p(.99), values[len(values)-1]
	return value
}

func millis(value time.Duration) float64 { return float64(value) / float64(time.Millisecond) }
