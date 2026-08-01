package ebitenapp

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
)

func TestSpaceBackgroundShadersCompile(t *testing.T) {
	for _, logicalPath := range []string{SpaceBackgroundShaderPath, SpaceForegroundShaderPath} {
		source, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", filepath.FromSlash(logicalPath)))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ebiten.NewShader(source); err != nil {
			t.Fatalf("compile %s: %v", logicalPath, err)
		}
	}
}

func TestShipShaderCompiles(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", filepath.FromSlash(ShipShaderPath)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ebiten.NewShader(source); err != nil {
		t.Fatalf("compile ship shader: %v", err)
	}
}

func TestForegroundSpaceVeilIsCloserThanWorldObjects(t *testing.T) {
	depth := spaceBackgroundDepthRatios()
	if got := spaceForegroundParallax(); got <= depth.foreground || got >= 1 {
		t.Fatalf("foreground veil parallax %.2f is not between foreground motes %.2f and the camera", got, depth.foreground)
	}
}

func TestAsteroidAndWorldVignetteShadersCompile(t *testing.T) {
	for _, logicalPath := range []string{AsteroidShaderPath, WorldVignetteShaderPath, HullCrisisShaderPath} {
		source, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", filepath.FromSlash(logicalPath)))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ebiten.NewShader(source); err != nil {
			t.Fatalf("compile %s: %v", logicalPath, err)
		}
	}
}

func TestMVPBiomesHaveDistinctStableBackgroundPalettes(t *testing.T) {
	ids := []string{"safe_belt", "crystal_reach", "ember_expanse", "iron_frontier", "ion_bloom", "ashfall_verge", "verdigris_shoals", "eventide_halo"}
	seen := make(map[backgroundPalette]string)
	for _, id := range ids {
		first := backgroundPaletteFor(session.BiomeDefinition{ID: id})
		second := backgroundPaletteFor(session.BiomeDefinition{ID: id})
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("%s palette is not stable: %+v != %+v", id, first, second)
		}
		if other := seen[first]; other != "" {
			t.Fatalf("%s and %s share a palette", id, other)
		}
		seen[first] = id
	}
}

func TestMVPBiomesHaveDistinctProceduralModes(t *testing.T) {
	ids := []string{"safe_belt", "crystal_reach", "ember_expanse", "iron_frontier", "ion_bloom", "ashfall_verge", "verdigris_shoals", "eventide_halo"}
	seenStyles := make(map[[4]float32]string)
	seenModes := make(map[float32]string)
	for index, id := range ids {
		palette := backgroundPaletteFor(session.BiomeDefinition{ID: id})
		if other := seenStyles[palette.style]; other != "" {
			t.Fatalf("%s and %s share procedural style %+v", id, other, palette.style)
		}
		seenStyles[palette.style] = id
		if other := seenModes[palette.mode]; other != "" {
			t.Fatalf("%s and %s share procedural mode %.0f", id, other, palette.mode)
		}
		seenModes[palette.mode] = id
		if palette.mode != float32(index) {
			t.Fatalf("%s mode = %.0f, want %d", id, palette.mode, index)
		}
	}
}

func TestBackgroundQualityCyclesAllDetailLevels(t *testing.T) {
	value := backgroundQualityLow
	value = nextBackgroundQuality(value)
	if value != backgroundQualityMedium || backgroundQualityLevel(value) != 1 {
		t.Fatalf("low next = %q level %.0f", value, backgroundQualityLevel(value))
	}
	value = nextBackgroundQuality(value)
	if value != backgroundQualityHigh || backgroundQualityLevel(value) != 2 {
		t.Fatalf("medium next = %q level %.0f", value, backgroundQualityLevel(value))
	}
	if value = nextBackgroundQuality(value); value != backgroundQualityLow || backgroundQualityLevel(value) != 0 {
		t.Fatalf("high next = %q level %.0f", value, backgroundQualityLevel(value))
	}
}

func TestUnknownBiomePaletteUsesBackgroundReferenceAsStableSeed(t *testing.T) {
	a := backgroundPaletteFor(session.BiomeDefinition{ID: "future", Background: "images/a.png"})
	b := backgroundPaletteFor(session.BiomeDefinition{ID: "future", Background: "images/b.png"})
	if reflect.DeepEqual(a, b) {
		t.Fatalf("different authored background references produced the same palette: %+v", a)
	}
}

func TestSpaceBackgroundDepthRatiosCreateVisibleTravelParallax(t *testing.T) {
	depth := spaceBackgroundDepthRatios()
	if !(depth.cloud[0] > 0 && depth.cloud[0] < depth.cloud[1] &&
		depth.cloud[1] < depth.stars[0] &&
		depth.stars[0] < depth.stars[1] &&
		depth.stars[1] < depth.stars[2] &&
		depth.stars[2] < depth.stars[3] &&
		depth.stars[3] < depth.foreground) {
		t.Fatalf("depth layers are not ordered far-to-near: %+v", depth)
	}
	const starterShipSpeed = float32(105)
	if pixelsPerSecond := starterShipSpeed * depth.stars[2]; pixelsPerSecond < 12 {
		t.Fatalf("medium-detail foreground stars move only %.1f px/s at starter speed", pixelsPerSecond)
	}
	if pixelsPerSecond := starterShipSpeed * depth.foreground; pixelsPerSecond < 50 {
		t.Fatalf("near ion motes move only %.1f px/s at starter speed", pixelsPerSecond)
	}
	const referenceHeight = float32(720)
	const nearCloudUVScale = float32(4.10)
	if pixelsPerSecond := starterShipSpeed * depth.cloud[1] * referenceHeight / nearCloudUVScale; pixelsPerSecond < 5 {
		t.Fatalf("near cloud bank moves only %.1f px/s at starter speed", pixelsPerSecond)
	}
}

func TestCelestialLandmarksAreFiniteDistinctAndDistant(t *testing.T) {
	landmarks := spaceBackgroundLandmarks()
	seenAnchors := map[[2]float32]struct{}{}
	for i, landmark := range landmarks {
		anchor := [2]float32{landmark[0], landmark[1]}
		if _, exists := seenAnchors[anchor]; exists {
			t.Fatalf("landmark %d reuses anchor %+v", i, anchor)
		}
		seenAnchors[anchor] = struct{}{}
		if landmark[2] <= 0 || landmark[2] >= spaceBackgroundDepthRatios().cloud[0] {
			t.Fatalf("landmark %d parallax %.6f is not deep background", i, landmark[2])
		}
		if landmark[3] <= 0 {
			t.Fatalf("landmark %d scale %.3f is invalid", i, landmark[3])
		}
		// With no wrapping, 100k GU of travel must carry the anchor beyond a
		// 16:9 viewport's normalized horizontal half-width.
		if displacement := landmark[2] * 100000; displacement < 1.0 {
			t.Fatalf("landmark %d remains effectively fixed after long travel: %.2f", i, displacement)
		}
	}
}

func TestBackgroundPaletteTransitionsSymmetricallyAcrossRadialBiomeBorder(t *testing.T) {
	world := session.WorldDefinition{SafeZoneRadius: 6000}
	safe := session.BiomeDefinition{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360}
	crystal := session.BiomeDefinition{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 0, ArcDegrees: 360}
	biomes := []session.BiomeDefinition{safe, crystal}

	if got := backgroundPaletteAt(movement.Point{X: 5250}, world, biomes); !reflect.DeepEqual(got.a, backgroundPaletteFor(safe).a) {
		t.Fatalf("transition changed safe palette at its start: %+v", got)
	}
	if got := backgroundPaletteAt(movement.Point{X: 6750}, world, biomes); !reflect.DeepEqual(got.a, backgroundPaletteFor(crystal).a) {
		t.Fatalf("transition changed crystal palette at its end: %+v", got)
	}

	before := backgroundTransitionAt(movement.Point{X: 5625}, movement.Point{X: 1}, world, biomes)
	border := backgroundTransitionAt(movement.Point{X: 6000}, movement.Point{X: 1}, world, biomes)
	after := backgroundTransitionAt(movement.Point{X: 6375}, movement.Point{X: 1}, world, biomes)
	assertClose(t, before.environmentAlpha, after.environmentAlpha, .0001)
	assertClose(t, before.ftlIntensity, after.ftlIntensity, .0001)
	assertClose(t, border.environmentAlpha, 0, .0001)
	assertClose(t, border.ftlIntensity, 1, .0001)
	if reflect.DeepEqual(before.palette, backgroundPaletteFor(safe)) || reflect.DeepEqual(before.palette, backgroundPaletteFor(crystal)) {
		t.Fatal("safe-side cloud palette did not begin blending")
	}
	if reflect.DeepEqual(after.palette, backgroundPaletteFor(safe)) || reflect.DeepEqual(after.palette, backgroundPaletteFor(crystal)) {
		t.Fatal("crystal-side cloud palette did not finish blending")
	}
	if !(before.palette.a[0] < after.palette.a[0] && before.palette.style[0] < after.palette.style[0]) {
		t.Fatalf("cloud palette did not move smoothly from safe to crystal: before=%+v after=%+v", before.palette, after.palette)
	}
}

func TestBackgroundPaletteCloudInputsBlendAcrossTheBiomeCorridor(t *testing.T) {
	world := session.WorldDefinition{SafeZoneRadius: 6000}
	safe := session.BiomeDefinition{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360}
	crystal := session.BiomeDefinition{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 0, ArcDegrees: 360}
	biomes := []session.BiomeDefinition{safe, crystal}
	safePalette := backgroundPaletteFor(safe)
	crystalPalette := backgroundPaletteFor(crystal)
	positions := []movement.Point{{X: 5400}, {X: 5700}, {X: 6000}, {X: 6300}, {X: 6600}, {X: 6750}}
	previous := safePalette
	for _, position := range positions {
		got := backgroundTransitionAt(position, movement.Point{X: 1}, world, biomes).palette
		if got.a[0] < safePalette.a[0] || got.a[0] > crystalPalette.a[0] {
			t.Fatalf("position %.0f produced out-of-range nebula color: %+v", position.X, got)
		}
		if got.style[0] < safePalette.style[0] || got.style[0] > crystalPalette.style[0] {
			t.Fatalf("position %.0f produced out-of-range cloud scale: %+v", position.X, got)
		}
		if got.a[0] < previous.a[0] || got.style[0] < previous.style[0] {
			t.Fatalf("palette regressed while crossing outward at %.0f: previous=%+v got=%+v", position.X, previous, got)
		}
		previous = got
	}
	if !reflect.DeepEqual(previous, crystalPalette) {
		t.Fatalf("outer corridor endpoint did not settle on crystal palette: %+v", previous)
	}
}

func TestBackgroundPaletteTransitionDoesNotAllocatePerFrame(t *testing.T) {
	world := session.WorldDefinition{}
	biomes := showcaseBackgroundBiomes()
	position := movement.Point{X: 6000}
	var result backgroundPalette
	allocations := testing.AllocsPerRun(1000, func() {
		result = backgroundPaletteAt(position, world, biomes)
	})
	if allocations != 0 {
		t.Fatalf("background palette transition allocates %.1f times per frame: %+v", allocations, result)
	}
}

func TestSpaceBackgroundHasVisibleIndependentAmbientMotion(t *testing.T) {
	motion := spaceBackgroundAmbientMotion()
	const referenceHeight = float32(720)
	const nearCloudUVScale = float32(4.10)
	nearCloudPixelsPerSecond := float32(math.Hypot(float64(motion.cloud[2]), float64(motion.cloud[3]))) * referenceHeight / nearCloudUVScale
	if nearCloudPixelsPerSecond < 2 {
		t.Fatalf("idle near-cloud motion is only %.1f px/s", nearCloudPixelsPerSecond)
	}
	if motion.stars[2] < 2 || motion.stars[3] <= motion.stars[2] {
		t.Fatalf("idle star layers lack ordered visible drift: %+v", motion.stars)
	}
	if motion.shootingStar[0] < 35 || motion.shootingStar[1]/motion.shootingStar[0] >= 0.05 {
		t.Fatalf("shooting star is not rare and brief: every %.1fs for %.1fs", motion.shootingStar[0], motion.shootingStar[1])
	}
}

func assertClose(t *testing.T, got, want, tolerance float32) {
	t.Helper()
	if float32(math.Abs(float64(got-want))) > tolerance {
		t.Fatalf("got %.6f, want %.6f ± %.6f", got, want, tolerance)
	}
}
