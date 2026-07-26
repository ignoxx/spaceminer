package ebitenapp

import (
	"math"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
)

func TestChatWindowIsStableForDuplicateLabelsAndScrollOffsets(t *testing.T) {
	tests := []struct {
		total, capacity, offset int
		start, end, clamped     int
	}{
		{10, 4, 0, 6, 10, 0},
		{10, 4, 2, 4, 8, 2},
		{10, 4, 99, 0, 4, 6},
		{2, 4, 1, 0, 2, 0},
		{0, 4, 1, 0, 0, 0},
	}
	for _, test := range tests {
		start, end, offset := chatWindow(test.total, test.capacity, test.offset)
		if start != test.start || end != test.end || offset != test.clamped {
			t.Fatalf("chatWindow(%d,%d,%d) = %d,%d,%d", test.total, test.capacity, test.offset, start, end, offset)
		}
	}
}

func TestHullWarningStagesEscalateAtAuthoredFractions(t *testing.T) {
	for _, test := range []struct {
		hull float64
		want int
	}{{100, 0}, {40, 1}, {20, 2}, {8, 3}, {0, 4}} {
		if got := hullWarningStage(test.hull, 100); got != test.want {
			t.Fatalf("hull %.0f stage = %d, want %d", test.hull, got, test.want)
		}
	}
}

func TestBiomeIntroductionReplacesAndRateLimitsInsteadOfStacking(t *testing.T) {
	now := time.Unix(100, 0)
	g := &game{}
	g.observeBiome("safe_belt", now)
	if g.biomeIntro.ID != "" {
		t.Fatal("initial spawn displayed a biome transition")
	}
	g.observeBiome("crystal_reach", now.Add(time.Second))
	if g.biomeIntro.ID != "crystal_reach" {
		t.Fatalf("intro = %+v", g.biomeIntro)
	}
	g.observeBiome("ember_expanse", now.Add(2*time.Second))
	if g.biomeIntro.ID != "ember_expanse" {
		t.Fatalf("new biome did not replace active intro: %+v", g.biomeIntro)
	}
	g.observeBiome("crystal_reach", now.Add(3*time.Second))
	if g.biomeIntro.ID != "ember_expanse" {
		t.Fatalf("cooldown stacked/replayed an old intro: %+v", g.biomeIntro)
	}
}

func TestFTLControllerLocksToRadialAxisAndFadesTangentialDiversion(t *testing.T) {
	world := session.WorldDefinition{}
	biomes := []session.BiomeDefinition{
		{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360},
		{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, ArcDegrees: 360},
	}
	g := &game{content: sessionContent{world: world, biomes: biomes}}
	now := time.Unix(100, 0)
	outward := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{X: 100}, now)
	if outward.ftlIntensity <= 0 || outward.travelDirection != ([2]float32{1, 0}) {
		t.Fatalf("outward transition = %+v", outward)
	}
	tangential := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{Y: 100}, now.Add(time.Second))
	if tangential.ftlIntensity >= outward.ftlIntensity || tangential.environmentAlpha <= outward.environmentAlpha {
		t.Fatalf("tangential diversion did not restore biome: outward=%+v tangent=%+v", outward, tangential)
	}
	if tangential.travelDirection != ([2]float32{1, 0}) {
		t.Fatalf("tangential steering rotated FTL axis: %+v", tangential.travelDirection)
	}
	reverse := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{X: -100}, now.Add(2*time.Second))
	if reverse.travelDirection != ([2]float32{1, 0}) || math.IsNaN(float64(reverse.flow)) {
		t.Fatalf("reverse transition rotated or became invalid: %+v", reverse)
	}
}

func TestHeadingLockDestinationPreservesDirection(t *testing.T) {
	got, ok := headingLockDestination(movement.Point{X: 10, Y: 20}, movement.Point{X: 13, Y: 24}, 100)
	if !ok || math.Abs(got.X-70) > 1e-9 || math.Abs(got.Y-100) > 1e-9 {
		t.Fatalf("heading destination = %+v, %v", got, ok)
	}
	if _, ok := headingLockDestination(movement.Point{X: 4, Y: 4}, movement.Point{X: 4, Y: 4}, 100); ok {
		t.Fatal("zero direction produced a heading destination")
	}
}
