package ebitenapp

import (
	"context"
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
	SchemaVersion           int                   `json:"schema_version"`
	MeasuredAt              time.Time             `json:"measured_at"`
	GoVersion               string                `json:"go_version"`
	GOOS                    string                `json:"goos"`
	GOARCH                  string                `json:"goarch"`
	Reference               ReferenceScene        `json:"reference_scene"`
	Update                  BenchmarkDistribution `json:"update"`
	Draw                    BenchmarkDistribution `json:"draw"`
	Frame                   BenchmarkDistribution `json:"frame"`
	FramePacing             BenchmarkDistribution `json:"frame_pacing"`
	WorldDraw               BenchmarkDistribution `json:"world_draw"`
	EffectsDraw             BenchmarkDistribution `json:"effects_draw"`
	UIDraw                  BenchmarkDistribution `json:"ui_draw"`
	TotalObjects            int                   `json:"total_objects"`
	DrawnObjects            int                   `json:"drawn_objects"`
	TotalPlayerShips        int                   `json:"total_player_ships"`
	DrawnPlayerShips        int                   `json:"drawn_player_ships"`
	MinimumDrawnPlayerShips int                   `json:"minimum_drawn_player_ships"`
	MinimumActiveEffects    int                   `json:"minimum_active_effects"`
	EffectFrames            int                   `json:"effect_frames"`
	HeapAllocBytes          uint64                `json:"heap_alloc_bytes"`
	TotalAllocBytes         uint64                `json:"total_alloc_bytes_delta"`
	GCCount                 uint32                `json:"gc_count_delta"`
	Passed                  bool                  `json:"passed"`
	Failures                []string              `json:"failures,omitempty"`
}

type benchmarkRunner struct {
	game                                                     *game
	config                                                   BenchmarkConfig
	frames                                                   int
	lastDraw                                                 time.Time
	updates, draws, framesMillis, pacing, world, effects, ui []float64
	totalObjects, drawnObjects                               int
	totalPlayerShips, drawnPlayerShips                       int
	minimumDrawnPlayerShips, minimumActiveEffects            int
	ready, miningRequested, miningMoveRequested              bool
	miningTarget                                             string
	sampled                                                  int
	effectFrames                                             int
}

func (b *benchmarkRunner) Update() error {
	if b.sampled >= b.config.SampleFrames || b.frames >= b.config.WarmupFrames+b.config.SampleFrames+1200 {
		return ebiten.Termination
	}
	if err := b.game.Update(); err != nil {
		return err
	}
	if err := b.ensureMiningPath(); err != nil {
		return err
	}
	return nil
}

func (b *benchmarkRunner) ensureMiningPath() error {
	if b.game.mining == nil || len(b.game.asteroids) == 0 {
		return nil
	}
	flight := b.game.flights[b.game.session.Initial.World.PlayerShipID]
	if flight == nil {
		return nil
	}
	now := time.Now()
	playerPosition := flight.PresentedAt(now).Position
	if b.miningTarget == "" {
		closestDistance := math.Inf(1)
		for id, asteroid := range b.game.asteroids {
			if asteroid.state != nil && !asteroid.state.Depleted && asteroid.state.RemainingHp > 0 {
				position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
				distance := math.Hypot(playerPosition.X-position.X, playerPosition.Y-position.Y)
				if distance >= closestDistance {
					continue
				}
				b.miningTarget = id
				closestDistance = distance
			}
		}
	}
	target := b.game.asteroids[b.miningTarget]
	if target.state == nil || target.state.Depleted || target.state.RemainingHp == 0 {
		b.miningTarget = ""
		b.miningMoveRequested = false
		b.miningRequested = false
		return nil
	}
	asteroidPosition := gameclient.PredictedAsteroidPosition(target.state, target.receivedAt, now)
	shipID := b.game.currentShipID
	if shipID == "" && len(b.game.content.ships) > 0 {
		shipID = b.game.content.ships[0].ID
	}
	ship, _ := b.game.ship(shipID)
	if math.Hypot(playerPosition.X-asteroidPosition.X, playerPosition.Y-asteroidPosition.Y) > max(1, ship.MiningRange) {
		if !b.miningMoveRequested || flight.PresentedAt(now).Speed == 0 {
			if err := b.game.session.SendMoveTo(context.Background(), asteroidPosition); err != nil {
				return err
			}
			b.miningMoveRequested = true
		}
		return nil
	}
	if !b.miningRequested {
		if err := b.game.session.SelectTarget(context.Background(), b.miningTarget); err != nil {
			return err
		}
		if err := b.game.session.StartMining(context.Background()); err != nil {
			return err
		}
		b.miningRequested = true
	}
	return nil
}

func (b *benchmarkRunner) Draw(screen *ebiten.Image) {
	b.game.Draw(screen)
	finished := time.Now()
	if b.frames >= b.config.WarmupFrames && !b.ready && b.game.render.DrawnPlayerShips >= 100 {
		b.ready = true
		b.minimumDrawnPlayerShips = b.game.render.DrawnPlayerShips
		b.minimumActiveEffects = b.game.render.ActiveEffects
	}
	if b.ready {
		update, draw := millis(b.game.frame.Update), millis(b.game.frame.Draw)
		b.updates = append(b.updates, update)
		b.draws = append(b.draws, draw)
		b.framesMillis = append(b.framesMillis, update+draw)
		b.world = append(b.world, millis(b.game.render.World))
		if b.game.render.ActiveEffects > 0 {
			b.effects = append(b.effects, millis(b.game.render.Effects))
			b.effectFrames++
			if b.minimumActiveEffects == 0 {
				b.minimumActiveEffects = b.game.render.ActiveEffects
			} else {
				b.minimumActiveEffects = min(b.minimumActiveEffects, b.game.render.ActiveEffects)
			}
		}
		b.ui = append(b.ui, millis(b.game.render.UI))
		b.totalObjects = max(b.totalObjects, b.game.render.TotalObjects)
		b.drawnObjects = max(b.drawnObjects, b.game.render.DrawnObjects)
		b.totalPlayerShips = max(b.totalPlayerShips, b.game.render.TotalPlayerShips)
		b.drawnPlayerShips = max(b.drawnPlayerShips, b.game.render.DrawnPlayerShips)
		b.minimumDrawnPlayerShips = sampledMinimum(b.minimumDrawnPlayerShips, b.game.render.DrawnPlayerShips)
		if !b.lastDraw.IsZero() {
			b.pacing = append(b.pacing, millis(finished.Sub(b.lastDraw)))
		}
		b.sampled++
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
		TotalObjects: runner.totalObjects, DrawnObjects: runner.drawnObjects, TotalPlayerShips: runner.totalPlayerShips, DrawnPlayerShips: runner.drawnPlayerShips, MinimumDrawnPlayerShips: runner.minimumDrawnPlayerShips, MinimumActiveEffects: runner.minimumActiveEffects, EffectFrames: runner.effectFrames, HeapAllocBytes: after.HeapAlloc, TotalAllocBytes: after.TotalAlloc - before.TotalAlloc, GCCount: after.NumGC - before.NumGC,
	}
	if result.MinimumDrawnPlayerShips < result.Reference.RequiredNearbyPlayers {
		result.Failures = append(result.Failures, fmt.Sprintf("minimum sampled authoritative player ships was %d; need at least %d on every measured frame", result.MinimumDrawnPlayerShips, result.Reference.RequiredNearbyPlayers))
	}
	if result.MinimumActiveEffects < 1 || result.EffectFrames == 0 || result.EffectsDraw.Samples == 0 {
		result.Failures = append(result.Failures, "no representative authoritative production mining effect was measured")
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
	benchmarkCameraCenter := initialPosition
	return &game{
		scene: scene, session: connected, input: gameclient.NewDestinationInput(), flights: flights, asteroids: make(map[string]asteroidView), activeMining: make(map[string]string),
		content: sessionContent{asteroidFamilies: families, asteroidVisuals: visuals, biomes: connected.Initial.Content.Biomes, ships: connected.Initial.Content.Ships, resources: connected.Initial.Content.Resources, achievements: connected.Initial.Content.Achievements, world: connected.Initial.Content.World},
		credits: connected.Initial.Progression.Credits, personalMap: connected.Initial.PersonalMap.Clone(), chat: chat, leaderboardCategory: "lifetime_score",
		settings: settings, cameraCenterOverride: &benchmarkCameraCenter, width: foundation.ReferenceWidth, height: foundation.ReferenceHeight, assets: newConnectedAssetRuntime(assetRoot),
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

func sampledMinimum(current, candidate int) int {
	return min(current, candidate)
}
