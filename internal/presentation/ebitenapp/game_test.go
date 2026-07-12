package ebitenapp

import (
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestAsteroidHitTestingUsesWorldCoordinates(t *testing.T) {
	now := time.Unix(10, 0)
	asteroids := map[string]asteroidView{
		"authoritative": {
			state: &spaceminerpb.AsteroidState{
				AsteroidId: "authoritative",
				Position:   &spaceminerpb.QuantizedPoint{X: 10000, Y: -4000},
			},
			receivedAt: now,
		},
	}
	if id, hit := asteroidAt(movement.Point{X: 1002, Y: -399}, asteroids, now, 28); !hit || id != "authoritative" {
		t.Fatalf("hit = %q, %v", id, hit)
	}
	if _, hit := asteroidAt(movement.Point{X: 0, Y: 0}, asteroids, now, 28); hit {
		t.Fatal("hit asteroid outside world-space radius")
	}
}

func TestUIOwnsPanelAndModalInput(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	layout := layoutFor(2560, 1440, 1)
	if !g.uiAt(layout.Status.x+1, layout.Status.y+1, layout) {
		t.Fatal("status click leaked to world")
	}
	if g.uiAt(1200, 700, layout) {
		t.Fatal("uncovered world point treated as UI")
	}
	g.worldMapOpen = true
	if !g.uiAt(10, 10, layout) {
		t.Fatal("world-map modal allowed world movement")
	}
}

func TestWorldMapSavedRowsSelectAuthoritativePersonalDestination(t *testing.T) {
	g := &game{personalMap: exploration.NewMap()}
	g.personalMap.Destinations["alpha"] = exploration.SavedCoordinate{ID: "alpha", Label: "Alpha", Point: movement.Point{X: 10}}
	layout := layoutFor(2560, 1440, 1)
	id, ok := g.worldMapDestinationAt(layout.Map.x+layout.Map.width*.75, layout.Map.y+125, layout)
	if !ok || id != "alpha" {
		t.Fatalf("destination = %q, %v", id, ok)
	}
}

func TestFrameStatsUseElapsedTimeAtHighRefresh(t *testing.T) {
	stats := frameStats{Last: time.Unix(10, 0)}
	stats.finish(stats.Last.Add(time.Second / 144))
	if stats.FPS < 143 || stats.FPS > 145 {
		t.Fatalf("FPS = %v", stats.FPS)
	}
}

func TestBiomeAtUsesStableDirectionalBoundaries(t *testing.T) {
	world := session.WorldDefinition{SafeZoneRadius: 100}
	biomes := []session.BiomeDefinition{
		{ID: "safe", Name: "Safe", MinDistance: 0, MaxDistance: 100, ArcDegrees: 360},
		{ID: "east", Name: "East", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 0, ArcDegrees: 180},
		{ID: "west", Name: "West", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 180, ArcDegrees: 180},
	}
	if got := biomeAt(movement.Point{X: 99}, world, biomes).ID; got != "safe" {
		t.Fatalf("safe biome = %q", got)
	}
	if got := biomeAt(movement.Point{X: -100}, world, biomes).ID; got != "west" {
		t.Fatalf("west biome = %q", got)
	}
}
