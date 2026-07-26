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

func TestSpaceBackgroundShaderCompiles(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", filepath.FromSlash(SpaceBackgroundShaderPath)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ebiten.NewShader(source); err != nil {
		t.Fatalf("compile space background shader: %v", err)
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

func TestMVPBiomesHaveDistinctStableBackgroundPalettes(t *testing.T) {
	ids := []string{"safe_belt", "crystal_reach", "ember_expanse", "iron_frontier"}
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

func TestMVPBiomesHaveDistinctProceduralFlair(t *testing.T) {
	ids := []string{"safe_belt", "crystal_reach", "ember_expanse", "iron_frontier"}
	seenStyles := make(map[[4]float32]string)
	for index, id := range ids {
		palette := backgroundPaletteFor(session.BiomeDefinition{ID: id})
		if other := seenStyles[palette.style]; other != "" {
			t.Fatalf("%s and %s share procedural style %+v", id, other, palette.style)
		}
		seenStyles[palette.style] = id
		for flairIndex, weight := range palette.flair {
			want := float32(0)
			if flairIndex == index {
				want = 1
			}
			if weight != want {
				t.Fatalf("%s flair = %+v", id, palette.flair)
			}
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
		depth.stars[2] < depth.stars[3]) {
		t.Fatalf("depth layers are not ordered far-to-near: %+v", depth)
	}
	const starterShipSpeed = float32(105)
	if pixelsPerSecond := starterShipSpeed * depth.stars[2]; pixelsPerSecond < 12 {
		t.Fatalf("medium-detail foreground stars move only %.1f px/s at starter speed", pixelsPerSecond)
	}
	const referenceHeight = float32(720)
	const nearCloudUVScale = float32(4.10)
	if pixelsPerSecond := starterShipSpeed * depth.cloud[1] * referenceHeight / nearCloudUVScale; pixelsPerSecond < 5 {
		t.Fatalf("near cloud bank moves only %.1f px/s at starter speed", pixelsPerSecond)
	}
}

func TestBackgroundPaletteTransitionsSymmetricallyAcrossRadialBiomeBorder(t *testing.T) {
	world := session.WorldDefinition{SafeZoneRadius: 6000}
	safe := session.BiomeDefinition{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360}
	crystal := session.BiomeDefinition{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 0, ArcDegrees: 120}
	biomes := []session.BiomeDefinition{safe, crystal}

	if got := backgroundPaletteAt(movement.Point{X: 5250}, world, biomes); !reflect.DeepEqual(got.a, backgroundPaletteFor(safe).a) {
		t.Fatalf("transition changed safe palette at its start: %+v", got)
	}
	if got := backgroundPaletteAt(movement.Point{X: 6750}, world, biomes); !reflect.DeepEqual(got.a, backgroundPaletteFor(crystal).a) {
		t.Fatalf("transition changed crystal palette at its end: %+v", got)
	}

	before := backgroundPaletteAt(movement.Point{X: 5625}, world, biomes)
	border := backgroundPaletteAt(movement.Point{X: 6000}, world, biomes)
	after := backgroundPaletteAt(movement.Point{X: 6375}, world, biomes)
	safePalette, crystalPalette := backgroundPaletteFor(safe), backgroundPaletteFor(crystal)
	for i := range before.a {
		assertClose(t, border.a[i], (safePalette.a[i]+crystalPalette.a[i])/2, .0001)
		assertClose(t, before.a[i]+after.a[i], safePalette.a[i]+crystalPalette.a[i], .0001)
	}
	for i := range before.style {
		assertClose(t, border.style[i], (safePalette.style[i]+crystalPalette.style[i])/2, .0001)
		assertClose(t, before.style[i]+after.style[i], safePalette.style[i]+crystalPalette.style[i], .0001)
		assertClose(t, border.flair[i], (safePalette.flair[i]+crystalPalette.flair[i])/2, .0001)
		assertClose(t, before.flair[i]+after.flair[i], safePalette.flair[i]+crystalPalette.flair[i], .0001)
	}
}

func TestBackgroundPaletteIsContinuousAtAngularAndThreeBiomeBorders(t *testing.T) {
	world := session.WorldDefinition{}
	safe := session.BiomeDefinition{ID: "safe_belt", MinDistance: 0, MaxDistance: 6000, ArcDegrees: 360}
	crystal := session.BiomeDefinition{ID: "crystal_reach", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 0, ArcDegrees: 120}
	ember := session.BiomeDefinition{ID: "ember_expanse", MinDistance: 6000, MaxDistance: 1e9, DirectionDegrees: 120, ArcDegrees: 120}
	biomes := []session.BiomeDefinition{safe, crystal, ember}

	at := func(radius, degrees float64) movement.Point {
		radians := degrees * math.Pi / 180
		return movement.Point{X: radius * math.Cos(radians), Y: radius * math.Sin(radians)}
	}
	left := backgroundPaletteAt(at(10000, 59.999), world, biomes)
	right := backgroundPaletteAt(at(10000, 60.001), world, biomes)
	for i := range left.a {
		assertClose(t, left.a[i], right.a[i], .0001)
	}

	triple := backgroundPaletteAt(at(6000, 60), world, biomes)
	safePalette, crystalPalette, emberPalette := backgroundPaletteFor(safe), backgroundPaletteFor(crystal), backgroundPaletteFor(ember)
	for i := range triple.a {
		want := (safePalette.a[i] + crystalPalette.a[i] + emberPalette.a[i]) / 3
		assertClose(t, triple.a[i], want, .0001)
	}
	for i := range triple.style {
		wantStyle := (safePalette.style[i] + crystalPalette.style[i] + emberPalette.style[i]) / 3
		wantFlair := (safePalette.flair[i] + crystalPalette.flair[i] + emberPalette.flair[i]) / 3
		assertClose(t, triple.style[i], wantStyle, .0001)
		assertClose(t, triple.flair[i], wantFlair, .0001)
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
