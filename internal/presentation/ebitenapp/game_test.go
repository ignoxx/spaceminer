package ebitenapp

import (
	"testing"
	"time"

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
