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

func TestHullCrisisCopyExplainsRadiationActionWithoutAFullScreenAlarm(t *testing.T) {
	headline, detail := hullCrisisCopy(3, true)
	if headline != "RADIATION CRITICAL" || detail != "Hull draining · turn toward SAFE BELT" {
		t.Fatalf("radiation critical copy = %q / %q", headline, detail)
	}
	headline, detail = hullCrisisCopy(2, false)
	if headline != "HULL WARNING" || detail != "Integrity falling · return to station" {
		t.Fatalf("generic hull warning copy = %q / %q", headline, detail)
	}
}

func TestRadiationVignetteOnlyActivatesWhenExposureExceedsResistance(t *testing.T) {
	if damage, severity := radiationVignetteState(2, 2, 90, 90); damage != 0 || severity != 0 {
		t.Fatalf("shielded vignette = %.2f / %.2f, want inactive", damage, severity)
	}
	damage, warningSeverity := radiationVignetteState(2.5, 2, 90, 90)
	if damage != 1 || warningSeverity <= 0 {
		t.Fatalf("radiation warning vignette = %.2f / %.2f, want active", damage, warningSeverity)
	}
	_, criticalSeverity := radiationVignetteState(2.5, 2, 5, 90)
	if criticalSeverity <= warningSeverity {
		t.Fatalf("low-hull radiation did not intensify vignette: warning=%.2f critical=%.2f", warningSeverity, criticalSeverity)
	}
}

func TestBackgroundContinuityHidesUnexpectedBiomeGrammarChanges(t *testing.T) {
	from := backgroundTransition{
		palette:          backgroundPalette{mode: 0, seed: .11},
		environmentAlpha: 1,
		travelDirection:  [2]float32{1, 0},
	}
	to := backgroundTransition{
		palette:          backgroundPalette{mode: 1, seed: .37},
		environmentAlpha: 1,
	}
	if !backgroundTransitionIdentityChanged(from, to) {
		t.Fatal("different biome grammars were not detected")
	}
	middle := blendBackgroundContinuity(from, to, .5)
	if middle.environmentAlpha != 0 {
		t.Fatalf("mid-transition environment alpha = %.3f, want hidden", middle.environmentAlpha)
	}
	if middle.palette.mode != from.palette.mode {
		t.Fatalf("mid-transition switched biome grammar while hidden: %.1f", middle.palette.mode)
	}
	end := blendBackgroundContinuity(from, to, .9)
	if end.environmentAlpha <= 0 || end.palette.mode != to.palette.mode {
		t.Fatalf("fade-in did not reveal the target grammar: %+v", end)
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

func TestFTLControllerLocksToRadialAxisAndCoastsOnTangentialDiversion(t *testing.T) {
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
	if tangential.ftlIntensity >= outward.ftlIntensity || tangential.environmentAlpha != outward.environmentAlpha {
		t.Fatalf("tangential diversion changed the seam veil: outward=%+v tangent=%+v", outward, tangential)
	}
	if tangential.travelDirection != ([2]float32{1, 0}) {
		t.Fatalf("tangential steering rotated FTL axis: %+v", tangential.travelDirection)
	}
	reverse := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{X: -100}, now.Add(2*time.Second))
	if reverse.travelDirection != ([2]float32{1, 0}) || math.IsNaN(float64(reverse.flow)) {
		t.Fatalf("reverse transition rotated or became invalid: %+v", reverse)
	}
}

func TestFTLControllerKeepsIdleCorridorDarkAndCoastsStreaksDown(t *testing.T) {
	world := session.WorldDefinition{}
	biomes := []session.BiomeDefinition{
		{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360},
		{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, ArcDegrees: 360},
	}
	g := &game{content: sessionContent{world: world, biomes: biomes}}
	now := time.Unix(200, 0)
	moving := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{X: 180}, now)
	if moving.environmentAlpha != 0 || moving.ftlIntensity <= 0 || moving.ftlIntensity >= .7 {
		t.Fatalf("moving corridor transition = %+v", moving)
	}
	stopped := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{}, now.Add(100*time.Millisecond))
	if stopped.environmentAlpha != 0 {
		t.Fatalf("stopping exposed a biome in the corridor: %+v", stopped)
	}
	if stopped.ftlIntensity <= 0 || stopped.ftlIntensity >= moving.ftlIntensity {
		t.Fatalf("streaks did not begin a smooth coast: moving=%+v stopped=%+v", moving, stopped)
	}
	for step := 2; step <= 20; step++ {
		stopped = g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{}, now.Add(time.Duration(step)*100*time.Millisecond))
	}
	if stopped.environmentAlpha != 0 || stopped.ftlIntensity >= moving.ftlIntensity*.08 {
		t.Fatalf("idle corridor did not settle into restrained dark space: moving=%+v stopped=%+v", moving, stopped)
	}
}

func TestFTLControllerKeepsTheSeamDarkWhenHeadingChangesAtTheBorder(t *testing.T) {
	world := session.WorldDefinition{}
	biomes := []session.BiomeDefinition{
		{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360},
		{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, ArcDegrees: 360},
	}
	g := &game{content: sessionContent{world: world, biomes: biomes}}
	now := time.Unix(250, 0)

	for _, test := range []struct {
		name     string
		velocity movement.Point
	}{
		{name: "outward", velocity: movement.Point{X: 180}},
		{name: "diagonal", velocity: movement.Point{X: 180, Y: 180}},
		{name: "tangential", velocity: movement.Point{Y: 180}},
		{name: "stopped", velocity: movement.Point{}},
		{name: "reverse", velocity: movement.Point{X: -180}},
	} {
		transition := g.backgroundTransitionFor(movement.Point{X: 6000}, test.velocity, now.Add(100*time.Millisecond))
		if transition.environmentAlpha != 0 {
			t.Fatalf("%s heading revealed a biome at the seam: %+v", test.name, transition)
		}
	}
}

func TestFTLControllerReversalPassesSmoothlyThroughZero(t *testing.T) {
	world := session.WorldDefinition{}
	biomes := []session.BiomeDefinition{
		{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360},
		{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, ArcDegrees: 360},
	}
	g := &game{content: sessionContent{world: world, biomes: biomes}}
	now := time.Unix(300, 0)
	outward := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{X: 180}, now)
	reversing := g.backgroundTransitionFor(movement.Point{X: 6000}, movement.Point{X: -180}, now.Add(100*time.Millisecond))
	if outward.flow <= 0 || reversing.flow <= -1 || reversing.flow >= outward.flow {
		t.Fatalf("reversal snapped instead of decelerating: outward=%+v reversing=%+v", outward, reversing)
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
