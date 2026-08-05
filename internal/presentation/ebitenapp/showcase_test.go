package ebitenapp

import (
	"math"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/assets"
	"github.com/ignoxx/spaceminer/internal/presentation"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestShowcaseMotionUsesElapsedSeconds(t *testing.T) {
	object := presentation.FixtureObject{At: presentation.Point{X: 100, Y: 200}, Orbital: true, OrbitX: 20, OrbitY: 10, PeriodSec: 4}
	start := fixturePosition(object, 0)
	quarter := fixturePosition(object, 1)
	if math.Abs(float64(start.X-120)) > .01 || math.Abs(float64(quarter.X-100)) > .01 || math.Abs(float64(quarter.Y-210)) > .01 {
		t.Fatalf("positions start=%+v quarter=%+v", start, quarter)
	}
}

func TestShowcaseBiomeRingsGrowProgressivelyOutward(t *testing.T) {
	biomes := showcaseBackgroundBiomes()
	if len(biomes) < 3 {
		t.Fatalf("showcase biome count = %d", len(biomes))
	}
	previousWidth := biomes[0].MaxDistance - biomes[0].MinDistance
	for index := 1; index < len(biomes)-1; index++ {
		biome := biomes[index]
		width := biome.MaxDistance - biome.MinDistance
		if biome.MinDistance != biomes[index-1].MaxDistance {
			t.Fatalf("ring %q leaves a radial gap after %q", biome.ID, biomes[index-1].ID)
		}
		if width <= previousWidth {
			t.Fatalf("ring %q width %.0f is not larger than previous width %.0f", biome.ID, width, previousWidth)
		}
		previousWidth = width
	}
	if biomes[len(biomes)-1].MinDistance != biomes[len(biomes)-2].MaxDistance {
		t.Fatalf("outer ring leaves a radial gap: %+v", biomes[len(biomes)-1])
	}
}

func TestShowcaseFamilySelectorCoversEveryAuthoredFamily(t *testing.T) {
	content := sessionContent{asteroidVisuals: map[string]string{
		"umbra": "images/asteroids/asteroid_050.png", "cobalt": "images/asteroids/asteroid_021.png", "crystal": "images/asteroids/asteroid_2.png",
	}}
	got := showcaseFamilyIDs(content)
	want := []string{"cobalt", "crystal", "umbra"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("showcase family IDs = %v, want %v", got, want)
	}
	if sorted := append([]string(nil), got...); !sort.StringsAreSorted(sorted) {
		t.Fatalf("showcase family IDs are not stable: %v", got)
	}
}

func TestViewportCullingKeepsEveryVisiblePlayer(t *testing.T) {
	players := []presentation.Point{{X: 0, Y: 0}, {X: 1280, Y: 720}, {X: 2560, Y: 1440}, {X: -101, Y: 200}, {X: 2700, Y: 200}}
	visible := 0
	for _, player := range players {
		if visibleInViewport(player, 100, 2560, 1440) {
			visible++
		}
	}
	if visible != 3 {
		t.Fatalf("visible players = %d, want 3", visible)
	}
}

func TestBenchmarkDistributionReportsTailLatency(t *testing.T) {
	value := benchmarkDistribution([]float64{1, 2, 3, 4, 10})
	if value.P50 != 3 || value.P95 != 10 || value.P99 != 10 || value.Max != 10 {
		t.Fatalf("distribution = %+v", value)
	}
}

func TestBenchmarkMinimumCannotBeHiddenByOneGoodFrame(t *testing.T) {
	minimum := sampledMinimum(101, 99)
	if minimum != 99 {
		t.Fatalf("sampled minimum = %d, want 99", minimum)
	}
}

func TestConnectedSceneCannotAcquireShowcaseFixtures(t *testing.T) {
	if presentation.NewConnectedScene().IsShowcase() {
		t.Fatal("connected scene contains deterministic fixture state")
	}
	if !presentation.NewPlaceholderScene(presentation.ShowcaseMode).IsShowcase() {
		t.Fatal("offline scene missing showcase fixture state")
	}
}

func TestConnectedRuntimeUsesConfiguredAssetRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "selected-assets")
	if runtime := newConnectedAssetRuntime(root); runtime.root != root {
		t.Fatalf("connected asset root = %q, want %q", runtime.root, root)
	}
}

func TestSelectableShowcaseUIStatesHaveDistinctTruthfulRendererInput(t *testing.T) {
	expedition := showcaseHUDFor("EXPEDITION HUD")
	full := showcaseHUDFor("CARGO FULL")
	discovery := showcaseHUDFor("DISCOVERY")
	achievement := showcaseHUDFor("ACHIEVEMENT")
	if full.Cargo != full.CargoCapacity || full.Notice == "" {
		t.Fatalf("cargo-full renderer input = %+v", full)
	}
	if discovery.NoticeKind != notificationDiscovery || discovery.Notice == "" {
		t.Fatalf("discovery renderer input = %+v", discovery)
	}
	if achievement.NoticeKind != notificationAchievement || achievement.Notice == "" {
		t.Fatalf("achievement renderer input = %+v", achievement)
	}
	if reflect.DeepEqual(expedition, full) || reflect.DeepEqual(discovery, achievement) {
		t.Fatal("selectable UI states resolve to identical renderer input")
	}
}

func TestProductionFactsTriggerEveryRepresentativeCueOnce(t *testing.T) {
	var triggered []assets.Cue
	g := &game{settings: DefaultSettings(), cueSink: func(cue assets.Cue) { triggered = append(triggered, cue) }}
	g.applyMiningState(&spaceminerpb.PlayerMiningState{MiningActive: true}, testTime)
	g.applyMiningState(&spaceminerpb.PlayerMiningState{MiningActive: true}, testTime)
	g.applyCargoUpdate(&spaceminerpb.CargoUpdate{Used: 24, Capacity: 24}, testTime)
	g.applyCargoUpdate(&spaceminerpb.CargoUpdate{Used: 24, Capacity: 24}, testTime)
	g.applyProgressNotification(&spaceminerpb.ProgressNotification{Id: "discovery", Kind: spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY, Label: "Ferrite"}, testTime)
	g.applyProgressNotification(&spaceminerpb.ProgressNotification{Id: "achievement", Kind: spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_ACHIEVEMENT, Label: "First Haul"}, testTime)
	g.applySaleResult(&spaceminerpb.SaleResult{Accepted: true})
	g.applyShipSelectionResult(&spaceminerpb.ShipSelectionResult{Accepted: true, ShipId: "starter"})
	want := []assets.Cue{assets.CueMining, assets.CueCargoFull, assets.CueDiscovery, assets.CueAchievement, assets.CueSelling, assets.CueShipSelection}
	if !reflect.DeepEqual(triggered, want) {
		t.Fatalf("triggered cues = %v, want %v", triggered, want)
	}
}

func TestEffectTimeMatchesWallTimeAcrossFramePartitions(t *testing.T) {
	oneFrame := advanceEffectTime(0, 1)
	manyFrames := 0.0
	for range 20 {
		manyFrames = advanceEffectTime(manyFrames, .05)
	}
	if math.Abs(oneFrame-manyFrames) > 1e-9 {
		t.Fatalf("effect time one=%v partitioned=%v", oneFrame, manyFrames)
	}
	object := presentation.FixtureObject{At: presentation.Point{X: 10, Y: 10}, Orbital: true, OrbitX: 4, OrbitY: 2, PeriodSec: 5}
	if a, b := fixturePosition(object, oneFrame), fixturePosition(object, manyFrames); math.Abs(float64(a.X-b.X)) > 1e-6 || math.Abs(float64(a.Y-b.Y)) > 1e-6 {
		t.Fatalf("partitioned orbit positions = %+v and %+v", a, b)
	}
}

var testTime = time.Unix(100, 0)
